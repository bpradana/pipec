package main

import (
	"cmp"
	"container/heap"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Compare decimal prefixes as digits so very large integers retain their order.
func decimal(s string) (negative bool, whole, fraction string) {
	s = strings.TrimLeft(s, " \t")
	s, negative = strings.CutPrefix(s, "-")

	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}

	whole = strings.TrimLeft(s[:end], "0")
	if end < len(s) && s[end] == '.' {
		start := end + 1

		end = start
		for end < len(s) && s[end] >= '0' && s[end] <= '9' {
			end++
		}

		fraction = strings.TrimRight(s[start:end], "0")
	}

	return negative && (whole != "" || fraction != ""), whole, fraction
}

func numericDesc(a, b string) int {
	na, wa, fa := decimal(a)

	nb, wb, fb := decimal(b)
	if na != nb {
		if na {
			return 1
		}

		return -1
	}

	order := cmp.Or(cmp.Compare(len(wb), len(wa)), strings.Compare(wb, wa), strings.Compare(fb, fa))
	if na {
		order = -order
	}

	return cmp.Or(order, strings.Compare(b, a))
}

func (a *accumulator) finish() error {
	switch a.Sink {
	case "top":
		return a.writeTop()
	case "count":
		_, err := fmt.Fprintln(a.out, a.count)
		return err
	case "numeric":
		slices.SortFunc(a.rows, numericDesc)

		for _, line := range a.rows {
			if _, err := fmt.Fprintln(a.out, line); err != nil {
				return err
			}
		}
	case "freq", "unique":
		if a.runs != nil {
			a.finishRuns()
			return a.runs.write(a.out)
		}

		for _, key := range slices.Sorted(maps.Keys(a.keys)) {
			var err error
			if a.Sink == "unique" {
				_, err = fmt.Fprintln(a.out, key)
			} else {
				err = writeFrequency(a.out, key, a.keys[key])
			}

			if err != nil {
				return err
			}
		}
	}

	return nil
}

type rank struct {
	key   string
	count uint64
}

// The least desirable entry stays at the root. GNU sort -rn reverses the
// whole-line tie breaker as well as the numeric comparison.
func compareRank(a, b rank) int {
	return cmp.Or(cmp.Compare(a.count, b.count), strings.Compare(a.key, b.key))
}

type ranking []rank

func (h ranking) Len() int           { return len(h) }
func (h ranking) Less(i, j int) bool { return compareRank(h[i], h[j]) < 0 }
func (h ranking) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *ranking) Push(v any)        { *h = append(*h, v.(rank)) }
func (h *ranking) Pop() any {
	last := len(*h) - 1
	v := (*h)[last]
	*h = (*h)[:last]

	return v
}

func (a *accumulator) writeTop() error {
	if a.N == 0 {
		return nil
	}

	h := make(ranking, 0, min(a.N, len(a.keys)))
	for key, n := range a.keys {
		candidate := rank{key, n}
		if len(h) < a.N {
			heap.Push(&h, candidate)
		} else if compareRank(candidate, h[0]) > 0 {
			h[0] = candidate
			heap.Fix(&h, 0)
		}
	}

	slices.SortFunc(h, compareRank)

	for i := len(h) - 1; i >= 0; i-- {
		if _, err := fmt.Fprintf(a.out, "%7d %s\n", h[i].count, h[i].key); err != nil {
			return err
		}
	}

	return nil
}
