package main

import "strings"

type sortKey struct {
	First, Last      int
	Numeric, Reverse bool
}

// GNU default fields include the blanks before each word.
func keyText(s, sep string, k sortKey) string {
	start, end := 0, 0

	for field := 1; ; field++ {
		if field == k.First {
			start = end
		}

		if sep != "" {
			n := strings.Index(s[end:], sep)
			if n < 0 {
				end = len(s)
			} else {
				end += n
			}
		} else {
			for end < len(s) && (s[end] == ' ' || s[end] == '\t') {
				end++
			}

			for end < len(s) && s[end] != ' ' && s[end] != '\t' {
				end++
			}
		}

		if field == k.Last || end == len(s) {
			if field < k.First {
				return ""
			}

			return s[start:end]
		}

		if sep != "" {
			end++
		}
	}
}

func (p plan) compareKeys(x, y string) int {
	for _, k := range p.SortKeys {
		a, b := keyText(x, p.Separator, k), keyText(y, p.Separator, k)

		n := strings.Compare(a, b)
		if k.Numeric {
			left, right := numberRow(a), numberRow(b)
			left.text, right.text = "", ""
			n = compareNumber(left, right)
		}

		if n != 0 {
			if k.Reverse {
				return -n
			}

			return n
		}
	}

	if p.Mode == "-r" {
		return strings.Compare(y, x)
	}

	return strings.Compare(x, y)
}

func awkField(line []byte, n int) []byte {
	if n == 0 {
		return line
	}

	for i := 0; i < len(line); {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}

		start := i
		for i < len(line) && line[i] != ' ' && line[i] != '\t' {
			i++
		}

		n--
		if n == 0 {
			return line[start:i]
		}
	}

	return nil
}
