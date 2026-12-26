package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/itchyny/gojq"
	"mvdan.cc/sh/v3/syntax"
)

type operation struct {
	Kind, Pattern string
	Delim         byte
	Field         int
}

// Recognize only simple keys and unescaped literal strings.
var selectField = regexp.MustCompile(`^\s*select\s*\(\s*\.([a-zA-Z_][a-zA-Z_0-9]*)\s*==\s*"([a-zA-Z0-9_ .-]*)"\s*\)\s*\|\s*\.([a-zA-Z_][a-zA-Z_0-9]*)\s*$`)

type pipeline struct {
	Stages                                []plan
	JSON, Fast, Frequency, External, Text bool
}

type plan struct {
	Args                            []string
	Labels                          []string
	MatchKey, MatchValue, OutputKey string
	JSON, Raw                       bool
	Query                           string
	Ops                             []operation
	Sink                            string
}

// Only accept literal arguments. Never expand or evaluate shell code.
func literal(parts []syntax.WordPart, quoted bool) (string, error) {
	var b strings.Builder
	for _, part := range parts {
		switch v := part.(type) {
		case *syntax.Lit:
			if strings.Contains(v.Value, "\\") || (!quoted && strings.ContainsAny(v.Value, "*?[]{}~")) {
				return "", fmt.Errorf("quote special characters using single quotes")
			}
			b.WriteString(v.Value)
		case *syntax.SglQuoted:
			if v.Dollar {
				return "", fmt.Errorf("unsupported dollar quoting")
			}
			b.WriteString(v.Value)
		case *syntax.DblQuoted:
			if v.Dollar {
				return "", fmt.Errorf("unsupported dollar quoting")
			}
			s, err := literal(v.Parts, true)
			if err != nil {
				return "", err
			}
			b.WriteString(s)
		default:
			return "", fmt.Errorf("expected literal argument")
		}
	}
	return b.String(), nil
}

func flatten(s *syntax.Stmt, cmds *[][]string) error {
	if s.Negated || s.Background || s.Coprocess || len(s.Redirs) > 0 {
		return fmt.Errorf("only plain pipelines are supported")
	}
	switch c := s.Cmd.(type) {
	case *syntax.BinaryCmd:
		if c.Op != syntax.Pipe {
			return fmt.Errorf("expected |")
		}
		if err := flatten(c.X, cmds); err != nil {
			return err
		}
		return flatten(c.Y, cmds)
	case *syntax.CallExpr:
		if len(c.Assigns) > 0 || len(c.Args) == 0 {
			return fmt.Errorf("expected simple command")
		}
		var args []string
		for _, w := range c.Args {
			a, err := literal(w.Parts, false)
			if err != nil {
				return err
			}
			args = append(args, a)
		}
		*cmds = append(*cmds, args)
		return nil
	default:
		return fmt.Errorf("unsupported shell construct")
	}
}

func parse(src string, external bool) (pipeline, error) {
	var result pipeline
	f, err := syntax.NewParser().Parse(strings.NewReader(src), "pipeline")
	if err != nil {
		return result, err
	}
	if len(f.Stmts) != 1 || strings.ContainsRune(src, 0) {
		return result, fmt.Errorf("expected one pipeline")
	}
	var cmds [][]string
	if err := flatten(f.Stmts[0], &cmds); err != nil {
		return result, err
	}
	if len(cmds) > 256 {
		return result, fmt.Errorf("maximum 256 commands per pipeline")
	}
	var p plan
	flush := func() {
		if len(p.Labels) == 0 {
			return
		}
		result.JSON = result.JSON || p.JSON
		result.Fast = result.Fast || p.MatchKey != ""
		result.Frequency = result.Frequency || p.Sink == "freq"
		result.Text = result.Text || (!p.JSON && len(p.Args) == 0)
		result.Stages = append(result.Stages, p)
		p = plan{}
	}
	for i := 0; i < len(cmds); i++ {
		a := cmds[i]
		if a[0] == "" {
			return result, fmt.Errorf("empty command at stage %d", i+1)
		}
		switch {
		case len(a) == 3 && a[0] == "jq" && (a[1] == "-r" || a[1] == "-c"):
			flush()
			q, err := gojq.Parse(a[2])
			if err == nil {
				_, err = gojq.Compile(q)
			}
			if err != nil {
				return result, fmt.Errorf("stage %d: %w", i+1, err)
			}
			p.JSON = true
			p.Raw = a[1] == "-r"
			p.Query = a[2]
			label := "jq (gojq)"
			if m := selectField.FindStringSubmatch(p.Query); p.Raw && m != nil {
				p.MatchKey, p.MatchValue, p.OutputKey = m[1], m[2], m[3]
				label = "jq (specialized selector)"
			}
			p.Labels = append(p.Labels, label)
		case len(a) == 3 && a[0] == "grep" && (a[1] == "-F" || a[1] == "-vF") && !strings.HasPrefix(a[2], "-") && !strings.Contains(a[2], "\n"):
			p.Ops = append(p.Ops, operation{Kind: a[1], Pattern: a[2]})
			p.Labels = append(p.Labels, "grep "+a[1])
		case len(a) == 5 && a[0] == "cut" && a[1] == "-d" && len(a[2]) == 1 && a[2] != "\n" && a[3] == "-f":
			n, err := strconv.Atoi(a[4])
			if err != nil || n < 1 || strconv.Itoa(n) != a[4] {
				return result, fmt.Errorf("stage %d: expected a positive field number", i+1)
			}
			p.Ops = append(p.Ops, operation{Kind: "cut", Delim: a[2][0], Field: n})
			p.Labels = append(p.Labels, "cut field "+a[4])
		case len(a) == 2 && a[0] == "wc" && a[1] == "-l":
			p.Sink = "count"
			p.Labels = append(p.Labels, "count lines")
			flush()
		case i+1 < len(cmds) && len(a) == 1 && a[0] == "sort" && len(cmds[i+1]) == 2 && cmds[i+1][0] == "uniq" && cmds[i+1][1] == "-c":
			p.Sink = "freq"
			p.Labels = append(p.Labels, "hash counts + sort keys")
			flush()
			i++
		default:
			if !external {
				return result, fmt.Errorf("stage %d (%q) needs --external for this command or its options", i+1, a[0])
			}
			flush()
			result.External = true
			p.Args = a
			p.Labels = []string{strconv.Quote(a[0])}
			flush()
		}
	}
	flush()
	return result, nil
}
