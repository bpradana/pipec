package main

import (
	"bytes"
	"container/heap"
	"strings"
)

type sortKey struct {
	First, Last      int
	Numeric, Reverse bool
}

// GNU default fields include the blanks before each word.
func keyBounds(s []byte, sep string, k sortKey) (start, end int) {
	for field := 1; ; field++ {
		if field == k.First {
			start = end
		}

		if sep != "" {
			n := bytes.IndexByte(s[end:], sep[0])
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
				return 0, 0
			}

			return start, end
		}

		if sep != "" {
			end++
		}
	}
}

// Each retained row owns its original text and one parsed value per key.
// Numeric fields leave text empty so only the final whole-line comparison
// breaks ties between equal numbers with different spellings.
type keyedRow struct {
	text   string
	values []numericRow
}

func (k sortKey) value(text string) numericRow {
	if !k.Numeric {
		return numericRow{text: text}
	}

	row := numberRow(text)
	row.text = ""

	return row
}

func (k sortKey) compare(x, y numericRow) int {
	var n int
	if k.Numeric {
		n = compareNumber(x, y)
	} else {
		n = strings.Compare(x.text, y.text)
	}

	if k.Reverse {
		return -n
	}

	return n
}

func (p *plan) compareKeys(x, y keyedRow) int {
	for i, k := range p.SortKeys {
		if n := k.compare(x.values[i], y.values[i]); n != 0 {
			return n
		}
	}

	return p.compareLines(x.text, y.text)
}

func (p *plan) compareLines(x, y string) int {
	if p.Mode == "-r" {
		return strings.Compare(y, x)
	}

	return strings.Compare(x, y)
}

// The worst retained row is the first one to be replaced.
type keyHeap struct {
	rows  []keyedRow
	order *plan
}

func (h keyHeap) Len() int           { return len(h.rows) }
func (h keyHeap) Less(i, j int) bool { return h.order.compareKeys(h.rows[i], h.rows[j]) > 0 }
func (h keyHeap) Swap(i, j int)      { h.rows[i], h.rows[j] = h.rows[j], h.rows[i] }
func (h *keyHeap) Push(v any)        { h.rows = append(h.rows, v.(keyedRow)) }
func (h *keyHeap) Pop() any {
	last := len(h.rows) - 1
	row := h.rows[last]
	h.rows = h.rows[:last]

	return row
}

func (a *accumulator) addKeyed(line []byte) {
	if a.Sink == "keyTop" && a.N == 0 {
		return
	}

	h := &a.keyed
	first := a.SortKeys[0]
	lo, hi := keyBounds(line, a.Separator, first)
	// Reject losers on the primary key before copying a potentially large line.
	// A tie still needs the other fields and the whole-line tie breaker.
	if a.Sink == "keyTop" && len(h.rows) == a.N {
		root := h.rows[0]

		var n int
		if first.Numeric {
			n = first.compare(first.value(string(line[lo:hi])), root.values[0])
		} else {
			n = bytes.Compare(line[lo:hi], []byte(root.values[0].text))
			if first.Reverse {
				n = -n
			}
		}

		if n > 0 || n == 0 && len(a.SortKeys) == 1 && a.compareLines(string(line), root.text) >= 0 {
			return
		}
	}

	row := keyedRow{string(line), make([]numericRow, len(a.SortKeys))}
	row.values[0] = first.value(row.text[lo:hi])

	for i := 1; i < len(a.SortKeys); i++ {
		k := a.SortKeys[i]
		lo, hi := keyBounds(line, a.Separator, k)
		row.values[i] = k.value(row.text[lo:hi])
	}

	if a.Sink == "keysort" {
		h.rows = append(h.rows, row)
		return
	}

	a.offerKeyed(row)
}

func (a *accumulator) offerKeyed(row keyedRow) {
	h := &a.keyed
	if len(h.rows) < a.N {
		h.order = &a.plan
		heap.Push(h, row)
	} else if a.compareKeys(row, h.rows[0]) < 0 {
		h.rows[0] = row
		heap.Fix(h, 0)
	}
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
