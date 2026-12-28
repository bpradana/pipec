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
	"unicode/utf8"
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

	if !word {
		for _, loc := range re.FindAllIndex(line, -1) {
			hits = append(hits, [2]int{loc[0], loc[1]})
		}

		return hits
	}

	for at := 0; at <= len(line); {
		loc := re.FindIndex(line[at:])
		if loc == nil {
			break
		}

		l, h := at+loc[0], at+loc[1]

		_, width := utf8.DecodeRune(line[l:])

		at = l + max(1, width)
		if l > 0 && wordByte(line[l-1]) || h < len(line) && wordByte(line[h]) {
			continue
		}

		hits = append(hits, [2]int{l, h})
		at = max(at, h)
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

func parallelSort[T any](rows []T, workers int, compare func(T, T) int) {
	if workers < 2 || len(rows) < 65536 {
		slices.SortFunc(rows, compare)
		return
	}

	mid := len(rows) / 2

	var wg sync.WaitGroup
	wg.Go(func() { parallelSort(rows[:mid], workers/2, compare) })
	parallelSort(rows[mid:], workers-workers/2, compare)
	wg.Wait()

	if compare(rows[mid-1], rows[mid]) <= 0 {
		return
	}

	l, r := slices.Clone(rows[:mid]), rows[mid:]
	for i := 0; len(l) > 0; i++ {
		if len(r) == 0 || compare(l[0], r[0]) <= 0 {
			rows[i], l = l[0], l[1:]
		} else {
			rows[i], r = r[0], r[1:]
		}
	}
}

func (a *accumulator) writeNumbers() error {
	// Tail selected in reverse order, but output follows the requested sort.
	if a.LastK {
		a.numbers.reverse = !a.numbers.reverse
	}

	parallelSort(a.numbers.rows, min(8, runtime.GOMAXPROCS(0)), a.numbers.compare)

	for _, row := range a.numbers.rows {
		if _, err := fmt.Fprintln(a.out, row.text); err != nil {
			return err
		}
	}

	return nil
}

func containsWord(line, needle []byte) bool {
	for at := 0; at <= len(line); {
		n := bytes.Index(line[at:], needle)
		if n < 0 {
			return false
		}

		lo := at + n

		hi := lo + len(needle)
		if (lo == 0 || !wordByte(line[lo-1])) && (hi == len(line) || !wordByte(line[hi])) {
			return true
		}

		at = lo + 1
	}

	return false
}

// For alternatives made of word characters, no shorter match can end at
// a word boundary inside the longest match. Keep native -wo extraction.
var wordAlternatives = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^\w+(\|\w+)*$`)
})
