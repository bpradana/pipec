package main

import (
	"bytes"
	"cmp"
	"container/heap"
	"io"
	"maps"
	"os"
	"runtime"
	"slices"
	"strconv"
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

// A compact row points into one immutable input buffer. The first eight
// significant bytes usually decide the order without chasing either offset.
type fieldRow struct {
	prefix             uint64
	start, end, lo, hi uint32
}

func fieldPrefix(key []byte) uint64 {
	var n uint64
	for _, b := range key[:min(8, len(key))] {
		n = n<<8 | uint64(b)
	}

	return n << (8 * (8 - min(8, len(key))))
}

func (a *accumulator) sortKeyFile(f *os.File) (bool, error) {
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return false, nil
	}

	start, err := f.Seek(0, io.SeekCurrent)

	size := st.Size() - start
	if err != nil || size < 256<<10 || size > 1<<30 {
		return false, nil
	}

	data := make([]byte, size)
	if _, err = io.ReadFull(f, data); err != nil {
		return true, err
	}

	k := a.SortKeys[0]

	n := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		n++
	}

	rows := make([]fieldRow, 0, n)

	integers := k.Numeric

	for at := 0; at < len(data); {
		line, _, _ := bytes.Cut(data[at:], []byte{'\n'})
		end := at + len(line)
		lo, hi := keyBounds(line, a.Separator, k)

		row := fieldRow{start: uint32(at), end: uint32(end), lo: uint32(at + lo), hi: uint32(at + hi)}

		if k.Numeric {
			if integers {
				value, e := strconv.ParseInt(strings.TrimLeft(string(line[lo:hi]), " \t"), 10, 64)
				if e != nil || bytes.IndexByte(line[lo:hi], '+') >= 0 {
					integers = false
				}

				row.prefix = uint64(value) ^ (1 << 63)
			}
		} else {
			row.prefix = fieldPrefix(line[lo:hi])
		}

		rows = append(rows, row)
		at = end + 1
	}

	var numbers []numericRow
	if k.Numeric && !integers {
		numbers = make([]numericRow, len(rows))
		for i, row := range rows {
			numbers[i] = k.value(string(data[row.lo:row.hi]))
			rows[i].prefix = uint64(i)
		}
	}

	if !k.Numeric && a.Mode != "-r" {
		if handled, e := a.writeGroupedFields(data, rows, k.Reverse); handled {
			return true, e
		}
	}

	parallelSort(rows, min(8, runtime.GOMAXPROCS(0)), func(x, y fieldRow) int {
		var c int
		if integers {
			c = cmp.Compare(x.prefix, y.prefix)
		} else if k.Numeric {
			c = compareNumber(numbers[x.prefix], numbers[y.prefix])
		} else {
			c = cmp.Compare(x.prefix, y.prefix)
			if c == 0 {
				c = bytes.Compare(data[x.lo:x.hi], data[y.lo:y.hi])
			}
		}

		if c != 0 {
			if k.Reverse {
				return -c
			}

			return c
		}

		c = bytes.Compare(data[x.start:x.end], data[y.start:y.end])
		if a.Mode == "-r" {
			return -c
		}

		return c
	})

	for _, row := range rows {
		if _, err = a.out.Write(data[row.start:row.end]); err != nil {
			return true, err
		}

		if err = a.out.WriteByte('\n'); err != nil {
			return true, err
		}
	}

	return true, nil
}

// Chronological logs are often already in whole-line tie-break order.
// Group their offsets by key and sort only the distinct keys.
func (a *accumulator) writeGroupedFields(data []byte, rows []fieldRow, reverse bool) (bool, error) {
	groups := make(map[string]*[]uint32)

	var previous []byte

	for i, r := range rows {
		line := data[r.start:r.end]
		if bytes.Compare(previous, line) > 0 || len(groups) > 65536 {
			return false, nil
		}

		previous = line
		key := data[r.lo:r.hi]

		group := groups[string(key)]
		if group == nil {
			group = new([]uint32)
			groups[string(key)] = group
		}

		*group = append(*group, uint32(i))
	}

	keys := slices.Sorted(maps.Keys(groups))
	if reverse {
		slices.Reverse(keys)
	}

	for _, key := range keys {
		for _, i := range *groups[key] {
			row := rows[i]
			if _, err := a.out.Write(data[row.start:row.end]); err != nil {
				return true, err
			}

			if err := a.out.WriteByte('\n'); err != nil {
				return true, err
			}
		}
	}

	return true, nil
}
