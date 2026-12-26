package main

import (
	"bytes"
	"regexp"
	"regexp/syntax"
	"unicode"
)

// A sequence of literals separated by .* can be searched from left to right.
// The first occurrence leaves the longest possible tail for the next literal.
type matcher struct {
	alternatives   [][]byte
	fallback       *regexp.Regexp
	parts          [][]byte
	anchored, fold bool
}

func compileMatcher(pattern string) matcher {
	fallback := matcher{fallback: regexp.MustCompile(pattern)}

	expr, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return fallback
	}

	for expr.Op == syntax.OpCapture {
		expr = expr.Sub[0]
	}

	if expr.Op == syntax.OpAlternate {
		var m matcher

		for _, term := range expr.Sub {
			if term.Op != syntax.OpLiteral || term.Flags&syntax.FoldCase != 0 {
				return fallback
			}

			m.alternatives = append(m.alternatives, []byte(string(term.Rune)))
		}

		return m
	}

	terms := []*syntax.Regexp{expr}
	if expr.Op == syntax.OpConcat {
		terms = expr.Sub
	}

	m := matcher{}
	if terms[0].Op == syntax.OpBeginText {
		m.anchored = true
		terms = terms[1:]
	}

	if len(terms)%2 == 0 {
		return fallback
	}

	for i, t := range terms {
		if i%2 == 1 {
			if t.Op != syntax.OpStar || t.Sub[0].Op != syntax.OpAnyCharNotNL {
				return fallback
			}

			continue
		}

		if t.Op != syntax.OpLiteral || len(t.Rune) == 0 {
			return fallback
		}

		fold := t.Flags&syntax.FoldCase != 0
		if fold && len(t.Rune) > 64 || i > 0 && fold != m.fold {
			return fallback
		}

		m.fold = fold
		for _, r := range t.Rune {
			// Keep Unicode fold classes such as K/k/K on the regexp path.
			if r > 127 || fold && (unicode.SimpleFold(r) > 127 || unicode.SimpleFold(unicode.SimpleFold(r)) > 127) {
				return fallback
			}
		}

		m.parts = append(m.parts, []byte(string(t.Rune)))
	}

	return m
}

func (m matcher) match(line []byte) bool {
	if len(m.alternatives) > 0 {
		for _, v := range m.alternatives {
			if bytes.Contains(line, v) {
				return true
			}
		}

		return false
	}

	if m.fallback != nil {
		return m.fallback.Match(line)
	}

	for i, part := range m.parts {
		if len(line) < len(part) {
			return false
		}

		if i == 0 && m.anchored {
			prefix := line[:len(part)]
			if m.fold && !bytes.EqualFold(prefix, part) || !m.fold && !bytes.Equal(prefix, part) {
				return false
			}

			line = line[len(part):]

			continue
		}

		var pos int
		if m.fold {
			pos = foldIndex(line, part)
		} else {
			pos = bytes.Index(line, part)
		}

		if pos < 0 {
			return false
		}

		line = line[pos+len(part):]
	}

	return true
}

func foldIndex(line, part []byte) int {
	first := part[0] | 0x20
	for i := 0; i <= len(line)-len(part); i++ {
		if line[i]|0x20 == first && bytes.EqualFold(line[i:i+len(part)], part) {
			return i
		}
	}

	return -1
}
