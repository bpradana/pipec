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

	var cmds [][]string
	if err := flatten(f.Stmts[0], &cmds); err != nil {
		return result, err
	}

	if len(cmds) > 256 {
		return result, fmt.Errorf("maximum 256 commands per pipeline")
	}

	return planCommands(cmds, external)
}
