package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"mvdan.cc/sh/v3/syntax"
)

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
	if len(s.Redirs) > 0 {
		return fmt.Errorf("put the redirect outside the pipeline quotes, for example pipec 'sort -u' > out.txt")
	}

	if s.Negated || s.Background || s.Coprocess {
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
	cmds, err := parseSource(src, nil)
	if err != nil {
		return pipeline{}, err
	}

	return planCommands(cmds, external)
}

func parseSource(src string, params map[string]string) ([][]string, error) {
	var result [][]string
	if !utf8.ValidString(src) {
		return result, fmt.Errorf("expected a UTF-8 pipeline")
	}

	f, err := syntax.NewParser().Parse(strings.NewReader(src), "pipeline")
	if err != nil {
		return result, err
	}

	if len(f.Stmts) != 1 || strings.ContainsRune(src, 0) {
		return result, fmt.Errorf("expected one pipeline")
	}

	if params != nil {
		syntax.Walk(f, func(node syntax.Node) bool {
			w, ok := node.(*syntax.Word)
			if !ok || len(w.Parts) != 1 {
				return true
			}

			v, ok := w.Parts[0].(*syntax.ParamExp)
			if !ok {
				return true
			}

			if !v.Short || v.Index != nil || v.Exp != nil {
				return true
			}

			value, ok := params[v.Param.Value]
			if !ok {
				err = fmt.Errorf("missing --arg %s=VALUE", v.Param.Value)
				return false
			}

			w.Parts[0] = &syntax.SglQuoted{Value: value}

			return false
		})

		if err != nil {
			return nil, err
		}
	}

	var cmds [][]string
	if err := flatten(f.Stmts[0], &cmds); err != nil {
		return result, err
	}

	if len(cmds) > 256 {
		return result, fmt.Errorf("maximum 256 commands per pipeline")
	}

	return cmds, nil
}
