package main

import (
	"bytes"
	"encoding/binary"
	"regexp"
	"regexp/syntax"
	"unicode"
)

// A sequence of literals separated by .* can be searched from left to right.
// The first occurrence leaves the longest possible tail for the next literal.
type matcher struct {
	required       []byte
	alternatives   [][]byte
	suffixes       [][]byte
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

	fallback.required = requiredLiteral(expr)
	for expr.Op == syntax.OpCapture {
		expr = expr.Sub[0]
	}

	if expr.Op == syntax.OpAlternate {
		var m matcher

		for _, term := range expr.Sub {
			if suffix := literalSuffix(term); suffix != nil {
				m.suffixes = append(m.suffixes, suffix)
				continue
			}

			if term.Op != syntax.OpLiteral || term.Flags&syntax.FoldCase != 0 {
				return fallback
			}

			m.alternatives = append(m.alternatives, []byte(string(term.Rune)))
		}

		return m
	}

	if suffix := literalSuffix(expr); suffix != nil {
		return matcher{suffixes: [][]byte{suffix}}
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

func literalSuffix(expr *syntax.Regexp) []byte {
	if expr.Op == syntax.OpConcat && len(expr.Sub) == 2 && expr.Sub[0].Op == syntax.OpLiteral && expr.Sub[0].Flags&syntax.FoldCase == 0 && expr.Sub[1].Op == syntax.OpEndText {
		return []byte(string(expr.Sub[0].Rune))
	}

	return nil
}
func (m matcher) match(line []byte) bool {
	if len(m.alternatives)+len(m.suffixes) > 0 {
		for _, v := range m.suffixes {
			if bytes.HasSuffix(line, v) {
				return true
			}
		}

		for _, v := range m.alternatives {
			if bytes.Contains(line, v) {
				return true
			}
		}

		return false
	}

	if m.fallback != nil {
		return (len(m.required) == 0 || bytes.Contains(line, m.required)) && m.fallback.Match(line)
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
			if i == len(m.parts)-1 {
				return containsLiteral(line, part)
			}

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

// Compare eight candidate starts per iteration. OR the differences for each
// byte of the pattern, then test for a zero lane (an exact match).
func containsLiteral(line, pattern []byte) bool {
	if len(pattern) != 3 || len(line) < 10 {
		return bytes.Contains(line, pattern)
	}

	const ones uint64 = 0x0101010101010101

	x, y, z := uint64(pattern[0])*ones, uint64(pattern[1])*ones, uint64(pattern[2])*ones
	for len(line) >= 10 {
		diff := (binary.LittleEndian.Uint64(line) ^ x) | (binary.LittleEndian.Uint64(line[1:]) ^ y) | (binary.LittleEndian.Uint64(line[2:]) ^ z)
		if (diff-ones) & ^diff & (ones<<7) != 0 {
			return true
		}

		line = line[8:]
	}

	return bytes.Contains(line, pattern)
}

// Only descend through mandatory children. Optional branches cannot
// safely reject a line before the full regexp runs.
func requiredLiteral(e *syntax.Regexp) []byte {
	switch e.Op {
	case syntax.OpLiteral:
		if e.Flags&syntax.FoldCase == 0 && len(e.Rune) >= 3 {
			for _, r := range e.Rune {
				if r > 127 {
					return nil
				}
			}

			return []byte(string(e.Rune))
		}
	case syntax.OpConcat, syntax.OpCapture, syntax.OpPlus, syntax.OpRepeat:
		if e.Op == syntax.OpRepeat && e.Min == 0 {
			return nil
		}

		var best []byte
		for _, child := range e.Sub {
			if v := requiredLiteral(child); len(v) > len(best) {
				best = v
			}
		}

		return best
	}

	return nil
}
