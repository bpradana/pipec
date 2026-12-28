package main

import (
	"bytes"
	"container/heap"
	"encoding/binary"
	"io"
	"math/bits"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync"
	"syscall"
)

// Learn the exact record prefixes of a compact pair of string fields.
// Only the final decimal ID varies within each prefix. Any unfamiliar
// input invalidates the entire speculative reduction before publication.
type recordPrefix struct {
	text      []byte
	increment uint32
}

type denseSelector struct {
	prefixes [256]recordPrefix
	offset   int
	base     string
}

func learnSelector(sample []byte, p plan) *denseSelector {
	if p.MatchKey == p.OutputKey {
		return nil
	}

	first := []byte(`{"` + p.MatchKey + `":"`)
	middle := []byte(`","` + p.OutputKey + `":"`)
	d := &denseSelector{offset: len(first)}

	for n := 0; n < 256; n++ {
		row, rest, ok := bytes.Cut(sample, []byte{'\n'})
		if !ok {
			break
		}

		sample = rest

		test, value, valid := flatFields(row, p.MatchKey, p.OutputKey)
		if !valid || len(test) == 0 || len(value) == 0 || len(row) != len(first)+len(test)+len(middle)+len(value)+2 || !bytes.HasPrefix(row, first) || !bytes.HasPrefix(row[len(first)+len(test):], middle) {
			return nil
		}

		i := len(value)
		for i > 0 && value[i-1]-'0' <= 9 {
			i--
		}

		if i == len(value) {
			return nil
		}

		if n == 0 {
			d.base = string(value[:i])
		}

		if string(value[:i]) != d.base {
			return nil
		}

		prefix := row[:len(row)-2-len(value)+i]

		slot := &d.prefixes[test[0]]
		if slot.text != nil && !bytes.Equal(slot.text, prefix) {
			return nil
		}

		slot.text = prefix
		if (string(test) == p.MatchValue) != p.NotEqual {
			slot.increment = 1
		}
	}

	return d
}

func (d *denseSelector) scan(b []byte, counts []uint32) bool {
	for len(b) > d.offset {
		prefix := &d.prefixes[b[d.offset]]

		k := len(prefix.text)
		if k == 0 || len(b) < k+4 || !bytes.Equal(b[:k], prefix.text) {
			return false
		}

		b = b[k:]

		id := int(b[0] - '0')
		if id > 9 || id == 0 && b[1] != '"' {
			return false
		}

		i := 1

		if len(b) >= 7 && b[1]-'0' <= 9 && b[2]-'0' <= 9 && b[3]-'0' <= 9 {
			id = id*1000 + int(b[1]-'0')*100 + int(b[2]-'0')*10 + int(b[3]-'0')
			i = 4
		}

		for i < len(b) && b[i]-'0' <= 9 {
			id = id*10 + int(b[i]-'0')
			if id >= len(counts) {
				return false
			}

			i++
		}

		if i+3 > len(b) || b[i] != '"' || b[i+1] != '}' || b[i+2] != '\n' {
			return false
		}

		counts[id] += prefix.increment
		b = b[i+3:]
	}

	return len(b) == 0
}

// Files can shrink during a scan. Convert a mapping fault into a failed
// speculation so the caller can retry through normal file I/O.
func scanMapped(data []byte, scan func([]byte, []uint32) bool, counts []uint32) (ok bool) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if v := recover(); v != nil {
			if _, fault := v.(interface{ Addr() uintptr }); !fault {
				panic(v)
			}

			ok = false
		}
	}()

	return len(data) > 0 && data[len(data)-1] == '\n' && scan(data, counts)
}

func denseChunks(f *os.File, start, end int64, data []byte, scratch *[][]uint32, scan func([]byte, []uint32) bool) []uint32 {
	if end > 1<<32 || int64(int(end)) != end {
		return nil
	}

	if int64(len(data)) != end {
		var err error

		data, err = syscall.Mmap(int(f.Fd()), 0, int(end), syscall.PROT_READ, syscall.MAP_PRIVATE)
		if err != nil {
			return nil
		}

		defer func() { _ = syscall.Munmap(data) }()
	}

	n := min(32, runtime.GOMAXPROCS(0), int((end-start)>>20))

	bounds := []int64{start}
	for i := 1; i < n; i++ {
		pos, err := boundary(f, start+(end-start)*int64(i)/int64(n), end)
		if err != nil || pos <= bounds[i-1] || pos >= end {
			return nil
		}

		bounds = append(bounds, pos)
	}

	bounds = append(bounds, end)

	var parts [][]uint32
	if scratch != nil && len(*scratch) == n {
		parts = *scratch
	} else {
		parts = make([][]uint32, n)
		if scratch != nil {
			*scratch = parts
		}
	}

	var wg sync.WaitGroup
	for i := range parts {
		wg.Go(func() {
			counts := parts[i]
			parts[i] = nil

			if counts == nil {
				counts = make([]uint32, 65536)
			} else {
				clear(counts)
			}

			if !scanMapped(data[bounds[i]:bounds[i+1]], scan, counts) {
				return
			}

			parts[i] = counts
		})
	}

	wg.Wait()

	for i, part := range parts {
		if part == nil {
			return nil
		}

		if i != 0 {
			for k, v := range part {
				parts[0][k] += v
			}
		}
	}

	return parts[0]
}

func (a *accumulator) denseTop(f *os.File) (bool, error) {
	if a.Sink != "top" || a.limit != 0 || a.stats != nil || a.retain != nil {
		return false, nil
	}

	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return false, nil
	}

	start, err := f.Seek(0, io.SeekCurrent)

	size := st.Size() - start
	if err != nil || size < 4<<20 || size >= 1<<32 {
		return false, nil
	}

	sample := make([]byte, 32768)
	if _, err = f.ReadAt(sample, start); err != nil {
		return false, nil
	}

	var (
		scan func([]byte, []uint32) bool
		key  func(int) string
	)

	switch {
	case len(a.Ops) == 0 && a.JSON && a.MatchKey != "":
		d := learnSelector(sample, a.plan)
		if d == nil {
			return false, nil
		}

		scan = d.scan
		key = func(i int) string { return d.base + strconv.Itoa(i) }
	case !a.JSON && len(a.Ops) == 1:
		cut := a.Ops[0]
		if cut.Suppress || cut.Kind != "cut" || len(cut.Ranges) != 0 || len(cut.Fields) != 1 {
			return false, nil
		}

		pre, post, ok := decimalField(sample, cut)
		if !ok {
			return false, nil
		}

		key = func(i int) string { return pre + strconv.Itoa(i) + post }
		scan = func(b []byte, counts []uint32) bool {
			for len(b) > 0 {
				i := bytes.IndexByte(b, '\n')
				if i < 0 {
					return false
				}

				v := field(b[:i], cut.Delim, cut.Fields[0])
				b = b[i+1:]

				end := len(v) - len(post)
				if end <= len(pre) || end-len(pre) > 5 || string(v[:len(pre)]) != pre || string(v[end:]) != post {
					return false
				}

				digits := v[len(pre):end]
				if len(digits) > 1 && digits[0] == '0' {
					return false
				}

				id := 0

				for _, digit := range digits {
					if digit-'0' > 9 {
						return false
					}

					id = id*10 + int(digit-'0')
				}

				if id >= len(counts) {
					return false
				}

				counts[id]++
			}

			return true
		}
	case !a.JSON && len(a.Ops) == 2:
		filter, cut := a.Ops[0], a.Ops[1]
		if filter.Kind != "grep" || filter.Only || filter.Number || filter.Word || filter.Invert || cut.Suppress || cut.Kind != "cut" || cut.Delim-'0' <= 9 || len(cut.Ranges) > 0 || len(cut.Fields) != 1 || cut.Fields[0] != 1 {
			return false, nil
		}

		needle := []byte(filter.Pattern)
		if filter.Regex {
			m := a.patterns[0]
			if m.anchored || m.fold || len(m.parts) != 1 {
				return false, nil
			}

			needle = m.parts[0]
		}

		first, _, ok := bytes.Cut(sample, []byte{cut.Delim})
		if !ok || len(first) > 15 || bytes.Count(first, []byte{'.'}) != 3 {
			return false, nil
		}

		dot := bytes.IndexByte(first, '.') + 1
		dot += bytes.IndexByte(first[dot:], '.') + 1

		prefix := string(first[:dot])
		if bytes.IndexByte(first[:dot], '\n') >= 0 {
			return false, nil
		}

		fn := scanAddresses
		if maskBlocks != nil && len(needle) == 3 && bytes.IndexByte(needle, '\n') < 0 && cut.Delim != '\n' && (cut.Delim-'0') > 9 {
			fn = maskedAddresses
		}

		scan = func(b []byte, counts []uint32) bool { return fn(b, counts, prefix, cut.Delim, needle) }
		key = func(i int) string { return prefix + strconv.Itoa(i>>8) + "." + strconv.Itoa(i&255) }
	default:
		return false, nil
	}

	counts := denseChunks(f, start, st.Size(), a.mapped, a.scratch, scan)
	if counts == nil {
		return false, nil
	}

	if _, err = f.Seek(st.Size(), io.SeekStart); err != nil {
		return false, err
	}

	limit := min(a.N, len(counts))
	if a.AllRanks {
		limit = len(counts)
	}

	h := make(ranking, 0, min(limit, 4096))
	if limit != 0 {
		for id, n := range counts {
			if n == 0 || len(h) == limit && uint64(n) < h[0].count {
				continue
			}

			r := rank{key(id), uint64(n)}
			if limit == len(counts) {
				h = append(h, r)
			} else if len(h) < limit {
				heap.Push(&h, r)
			} else if compareRank(r, h[0]) > 0 {
				h[0] = r
				heap.Fix(&h, 0)
			}
		}
	}

	a.dense = h
	a.emitted = len(h) > 0

	return true, nil
}

// Within one dotted prefix, the final two canonical decimal octets
// uniquely identify a key. Reject aliases such as leading zeroes.
func addressID(line []byte, prefix string, delim byte) int {
	if len(line) < len(prefix)+4 || string(line[:len(prefix)]) != prefix {
		return -1
	}

	if len(line) < len(prefix)+8 {
		// A short record can still hold two small octets. Pad with a byte
		// distinct from both separators and from decimal digits.
		var tail [8]byte
		if delim == 0 {
			for i := range tail {
				tail[i] = 1
			}
		}

		copy(tail[:], line[len(prefix):])

		return addressID(tail[:], "", delim)
	}

	// Both octets and the separators fit in one load.
	v := binary.LittleEndian.Uint64(line[len(prefix):])
	x := v ^ 0x2e2e2e2e2e2e2e2e

	dot := bits.TrailingZeros64((x-0x0101010101010101)&^x&0x8080808080808080) >> 3
	if dot < 1 || dot > 3 {
		return -1
	}

	w := uint32(v >> (8 * (dot + 1)))
	y := w ^ uint32(delim)*0x01010101

	end := bits.TrailingZeros32((y-0x01010101)&^y&0x80808080) >> 3
	if end < 1 || end > 3 {
		return -1
	}

	hi := decodeOctet(uint32(v), dot)
	lo := decodeOctet(w, end)

	if hi < 0 {
		return -1
	}

	return hi<<8 | lo
}

func scanAddresses(b []byte, counts []uint32, prefix string, delim byte, needle []byte) bool {
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			return false
		}

		line := b[:i]
		if containsLiteral(line, needle) {
			id := addressID(line, prefix, delim)
			if id < 0 {
				return false
			}

			counts[id]++
		}

		b = b[i+1:]
	}

	return true
}

var maskBlocks func(*byte, int, uint64, *uint32, int, int) int

func maskedAddresses(b []byte, counts []uint32, prefix string, delim byte, needle []byte) bool {
	var starts [1025]uint32

	pattern := uint64(needle[0]) | uint64(needle[1])<<8 | uint64(needle[2])<<16

	start, last, offset := 0, -1, 0
	for len(b)-offset >= 66 {
		n := min(len(starts)-1, (len(b)-offset-2)/64)

		hits := maskBlocks(&b[offset], n, pattern, &starts[0], offset, start)
		if hits < 0 {
			break
		}

		for _, pos := range starts[:hits] {
			if int(pos) == last {
				continue
			}

			id := addressID(b[pos:], prefix, delim)
			if id < 0 {
				return false
			}

			counts[id]++
			last = int(pos)
		}

		start = int(starts[hits])
		offset += 64 * n
	}
	// The last line may straddle the vector boundary.
	if start == last {
		end := bytes.IndexByte(b[start:], '\n')
		if end < 0 {
			return false
		}

		start += end + 1
	}

	return scanAddresses(b[start:], counts, prefix, delim, needle)
}

// Find a single varying decimal component between two constant fragments.
func decimalField(sample []byte, cut operation) (string, string, bool) {
	var first []byte

	for len(sample) > 0 {
		row, rest, ok := bytes.Cut(sample, []byte{'\n'})
		if !ok {
			break
		}

		sample = rest

		v := field(row, cut.Delim, cut.Fields[0])
		if len(v) == 0 || len(v) > 128 {
			break
		}

		if first == nil {
			first = v
			continue
		}

		if bytes.Equal(first, v) {
			continue
		}

		i := 0
		for i < len(first) && i < len(v) && first[i] == v[i] {
			i++
		}

		j := i
		for i > 0 && first[i-1]-'0' <= 9 {
			i--
		}

		for j < len(first) && first[j]-'0' <= 9 {
			j++
		}

		return string(first[:i]), string(first[j:]), j > i
	}

	return "", "", false
}

var octetText = func() (out [256]uint32) {
	for i := range out {
		var b [4]byte

		b[3] = byte(copy(b[:], strconv.Itoa(i)))
		out[i] = binary.LittleEndian.Uint32(b[:])
	}

	return out
}()

// Multiply the three aligned digit lanes by 100, 10 and 1. Verify
// the candidate against its canonical spelling and length, including NULs.
func decodeOctet(v uint32, n int) int {
	v &= (1 << (n * 8)) - 1
	digits := (v & 0x0f0f0f) << ((3 - n) * 8)

	id := byte((digits * 0x640a01) >> 16)
	if octetText[id] != v|uint32(n)<<24 {
		return -1
	}

	return int(id)
}
