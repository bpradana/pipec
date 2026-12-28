package main

import (
	"bytes"
	"cmp"
	"container/heap"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"sync"
)

func rangeFields(line []byte, op operation, buf []byte) []byte {
	if bytes.IndexByte(line, op.Delim) < 0 {
		return line
	}

	selected := false

	for field := 1; ; field++ {
		part, rest, more := bytes.Cut(line, []byte{op.Delim})
		for _, r := range op.Ranges {
			if field >= r[0] && field <= r[1] {
				if selected {
					buf = append(buf, op.Delim)
				}

				buf = append(buf, part...)
				selected = true

				break
			}
		}

		if !more {
			return buf
		}

		line = rest
	}
}

func wordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func wordMatches(re *regexp.Regexp, line []byte, word bool) [][2]int {
	var hits [][2]int

	for _, loc := range re.FindAllIndex(line, -1) {
		l, h := loc[0], loc[1]
		if word && (l > 0 && wordByte(line[l-1]) || h < len(line) && wordByte(line[h])) {
			continue
		}

		hits = append(hits, [2]int{l, h})
	}

	return hits
}

func (a *accumulator) writeGroup() error {
	if a.groupCount == 0 || a.Mode == "-u" && a.groupCount != 1 || a.Mode == "-d" && a.groupCount == 1 {
		return nil
	}

	if a.Mode == "-c" {
		return writeFrequency(a.out, a.last, a.groupCount)
	}

	_, err := fmt.Fprintln(a.out, a.last)

	return err
}

type numericRow struct {
	text, whole, fraction string
	negative              bool
}

func numberRow(line string) numericRow {
	neg, w, f := decimal(line)
	return numericRow{line, w, f, neg}
}

func compareNumber(a, b numericRow) int {
	if a.negative != b.negative {
		if a.negative {
			return -1
		}

		return 1
	}

	n := cmp.Or(cmp.Compare(len(a.whole), len(b.whole)), cmp.Compare(a.whole, b.whole), cmp.Compare(a.fraction, b.fraction))
	if a.negative {
		n = -n
	}

	return cmp.Or(n, cmp.Compare(a.text, b.text))
}

type numberHeap struct {
	rows    []numericRow
	reverse bool
}

func (h numberHeap) Len() int      { return len(h.rows) }
func (h numberHeap) Swap(i, j int) { h.rows[i], h.rows[j] = h.rows[j], h.rows[i] }
func (h numberHeap) compare(a, b numericRow) int {
	n := compareNumber(a, b)
	if h.reverse {
		return -n
	}

	return n
}
func (h numberHeap) Less(i, j int) bool { return h.compare(h.rows[i], h.rows[j]) > 0 }
func (h *numberHeap) Push(x any)        { h.rows = append(h.rows, x.(numericRow)) }
func (h *numberHeap) Pop() any          { n := h.Len() - 1; x := h.rows[n]; h.rows = h.rows[:n]; return x }

func (a *accumulator) addNumber(line []byte) {
	h := &a.numbers

	// With no numeric components the same heap compares only the original bytes.
	if a.Sink == "lexTop" {
		if a.N > 0 && (h.Len() < a.N || h.compare(numericRow{text: string(line)}, h.rows[0]) < 0) {
			a.offerNumber(numericRow{text: string(line)})
		}

		return
	}

	// Compare borrowed bytes before copying a candidate into the retained heap.
	if a.Sink == "numericTop" && (a.N == 0 || h.Len() == a.N && h.compare(numberRow(string(line)), h.rows[0]) >= 0) {
		return
	}

	row := numberRow(string(line))
	if a.Sink == "numeric" {
		h.rows = append(h.rows, row)
		return
	}

	a.offerNumber(row)
}

func (a *accumulator) offerNumber(row numericRow) {
	h := &a.numbers

	if h.Len() < a.N {
		heap.Push(h, row)
	} else if a.N > 0 && h.compare(row, h.rows[0]) < 0 {
		h.rows[0] = row
		heap.Fix(h, 0)
	}
}

func (h numberHeap) sort(workers int) {
	if workers < 2 || len(h.rows) < 65536 {
		slices.SortFunc(h.rows, h.compare)
		return
	}

	mid := len(h.rows) / 2
	left, right := numberHeap{h.rows[:mid], h.reverse}, numberHeap{h.rows[mid:], h.reverse}

	var wg sync.WaitGroup
	wg.Go(func() { left.sort(workers / 2) })
	right.sort(workers - workers/2)
	wg.Wait()

	if h.compare(left.rows[mid-1], right.rows[0]) <= 0 {
		return
	}

	l, r := slices.Clone(left.rows), right.rows
	for i := 0; len(l) > 0; i++ {
		if len(r) == 0 || h.compare(l[0], r[0]) <= 0 {
			h.rows[i], l = l[0], l[1:]
		} else {
			h.rows[i], r = r[0], r[1:]
		}
	}
}

func (a *accumulator) writeNumbers() error {
	// Tail selected in reverse order, but output follows the requested sort.
	if a.LastK {
		a.numbers.reverse = !a.numbers.reverse
	}

	a.numbers.sort(min(8, runtime.GOMAXPROCS(0)))

	for _, row := range a.numbers.rows {
		if _, err := fmt.Fprintln(a.out, row.text); err != nil {
			return err
		}
	}

	return nil
}
