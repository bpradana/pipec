package main

import (
	"bufio"
	"slices"
	"strconv"
	"strings"
)

// Large, mostly distinct inputs favor sequential storage over hashing each
// string, merging worker maps, sorting keys, then looking those keys up again.
// Probe the first records. Switch to a map early on duplicate-heavy streams.
const (
	probeRows = 8192
	batchRows = 65536
)

type frequencyRuns struct {
	batch   []string
	arena   strings.Builder
	runs    [][]rank
	sampled bool
}

func (a *accumulator) addFrequency(line []byte) {
	r := a.runs
	if r.batch == nil {
		r.batch = make([]string, 0, probeRows)
	}

	if r.arena.Cap() == 0 {
		r.arena.Grow(128 << 10)
	}

	start := r.arena.Len()
	r.arena.Write(line)

	r.batch = append(r.batch, r.arena.String()[start:])
	if len(r.batch) == probeRows && !r.sampled {
		r.sampled = true
		orderKeys(r.batch)

		if duplicateHeavy(r.batch) {
			for i := 0; i < len(r.batch); {
				j := i + 1
				for j < len(r.batch) && r.batch[j] == r.batch[i] {
					j++
				}

				a.totals = append(a.totals, uint64(j-i))
				a.keys[r.batch[i]] = uint64(len(a.totals))
				i = j
			}

			a.runs = nil

			return
		}

		r.batch = slices.Grow(r.batch, batchRows-len(r.batch))
		r.arena.Grow(min(1<<20, r.arena.Len()*(batchRows/probeRows-1)))
	}

	if len(r.batch) == batchRows || r.arena.Len() >= 4<<20 {
		r.flush()
	}
}

// The sample must already be sorted.
func duplicateHeavy[T comparable](sample []T) bool {
	distinct := 1

	for i := 1; i < len(sample); i++ {
		if sample[i] != sample[i-1] {
			distinct++
		}
	}

	return distinct <= len(sample)/2
}

func (r *frequencyRuns) flush() {
	if len(r.batch) == 0 {
		return
	}

	r.sampled = true
	orderKeys(r.batch)

	entries := make([]rank, 0, len(r.batch))
	for _, key := range r.batch {
		if n := len(entries); n > 0 && entries[n-1].key == key {
			entries[n-1].count++
		} else {
			entries = append(entries, rank{key, 1})
		}
	}

	r.arena.Reset()
	clear(r.batch)
	r.batch = r.batch[:0]
	r.runs = append(r.runs, entries)
	// Compact periodically so repeated keys in long inputs stay bounded.
	if len(r.runs) >= 16 {
		r.runs = [][]rank{mergeRuns(r.runs)}
	}
}

// A rotated sorted batch needs only a linear rotation.
func orderKeys(keys []string) {
	pivot := 0

	for i := 1; i < len(keys); i++ {
		if keys[i] < keys[i-1] {
			if pivot != 0 || keys[len(keys)-1] > keys[0] {
				slices.Sort(keys)
				return
			}

			pivot = i
		}
	}

	if pivot != 0 {
		slices.Reverse(keys[:pivot])
		slices.Reverse(keys[pivot:])
		slices.Reverse(keys)
	}
}

func mergeRuns(runs [][]rank) []rank {
	if len(runs) == 0 {
		return nil
	}

	for len(runs) > 1 {
		n := 0

		for i := 0; i < len(runs); i += 2 {
			if i+1 == len(runs) {
				runs[n] = runs[i]
			} else {
				runs[n] = mergePair(runs[i], runs[i+1])
			}

			n++
		}

		clear(runs[n:])
		runs = runs[:n]
	}

	return runs[0]
}

func mergePair(left, right []rank) []rank {
	if len(left) == 0 {
		return right
	}

	if len(right) == 0 {
		return left
	}

	if left[len(left)-1].key < right[0].key {
		return append(left, right...)
	}
	// Combine identical key sets in place, including common prefixes.
	if len(left) == len(right) && left[0].key == right[0].key && left[len(left)-1].key == right[len(right)-1].key {
		if slices.EqualFunc(left, right, func(a, b rank) bool { return a.key == b.key }) {
			for i := range left {
				left[i].count += right[i].count
			}

			return left
		}
	}

	merged := make([]rank, 0, len(left)+len(right))
	for len(left) > 0 && len(right) > 0 {
		switch {
		case left[0].key < right[0].key:
			merged = append(merged, left[0])
			left = left[1:]
		case right[0].key < left[0].key:
			merged = append(merged, right[0])
			right = right[1:]
		default:
			merged = append(merged, rank{left[0].key, left[0].count + right[0].count})
			left, right = left[1:], right[1:]
		}
	}

	merged = append(merged, left...)

	return append(merged, right...)
}

func (a *accumulator) finishRuns() {
	if a.runs == nil {
		return
	}

	a.runs.flush()

	if len(a.keys) > 0 {
		keys := make([]rank, 0, len(a.keys))
		for key, n := range a.keys {
			keys = append(keys, rank{key, n})
		}

		slices.SortFunc(keys, func(a, b rank) int { return strings.Compare(a.key, b.key) })
		a.runs.runs = append(a.runs.runs, keys)
	}
}

// Format a count in a field at least seven bytes wide. The caller
// reserves 28 bytes for padding, uint64 digits and the space separator.
func frequencyPrefix(buf []byte, count uint64) []byte {
	digits := strconv.AppendUint(buf[7:7], count, 10)
	start := min(7, len(digits))
	copy(buf[start:7], "       ")

	return append(buf[start:7+len(digits)], ' ')
}

func writeFrequency(out *bufio.Writer, key string, count uint64) error {
	if out.Available() < 28 {
		if err := out.Flush(); err != nil {
			return err
		}
	}

	if _, err := out.Write(frequencyPrefix(out.AvailableBuffer(), count)); err != nil {
		return err
	}

	if _, err := out.WriteString(key); err != nil {
		return err
	}

	return out.WriteByte('\n')
}

// Disjoint batches can stream in order without a merge or a second copy.
func (r *frequencyRuns) write(out *bufio.Writer, unique bool) error {
	runs := r.runs
	for i := 1; i < len(runs); i++ {
		prev := runs[i-1]
		if prev[len(prev)-1].key >= runs[i][0].key {
			runs = [][]rank{mergeRuns(runs)}
			break
		}
	}

	for _, run := range runs {
		for _, entry := range run {
			if unique {
				if _, err := out.WriteString(entry.key); err != nil {
					return err
				}

				if err := out.WriteByte('\n'); err != nil {
					return err
				}

				continue
			}

			if err := writeFrequency(out, entry.key, entry.count); err != nil {
				return err
			}
		}
	}

	return nil
}

// In the accumulation phase keys map to one-based counter slots. Convert
// once before merging partitions or emitting the final aggregate.
func (a *accumulator) restoreCounts() {
	if a.totals == nil {
		return
	}

	for key, id := range a.keys {
		a.keys[key] = a.totals[id-1]
	}

	a.totals = nil
}
