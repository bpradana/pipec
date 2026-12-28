package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"math/bits"
	"runtime"
	"slices"
	"strconv"
	"sync"
)

// Bound the two radix buffers to 256 MiB of live keys. A signed decimal
// int64 takes at most 21 bytes including its newline.
const maxPackedRows = 16 << 20
const signBit = uint64(1) << 63

// Encode only when the original line can be reconstructed exactly. The
// sign-bit flip puts signed integers in unsigned order. Leading zeroes,
// decimal points, suffixes and large values need the full sort comparator.
func packedKey(line []byte, numeric bool) (uint64, bool) {
	if numeric {
		if len(line) == 0 || line[0] == '+' || len(line) > 1 && line[0] == '0' || bytes.HasPrefix(line, []byte("-0")) {
			return 0, false
		}

		n, err := strconv.ParseInt(string(line), 10, 64)

		return uint64(n) ^ signBit, err == nil
	}
	// Right padding preserves byte order, including prefix comparisons.
	if len(line) > 8 || bytes.IndexByte(line, 0) >= 0 {
		return 0, false
	}

	var key [8]byte
	copy(key[:], line)

	return binary.BigEndian.Uint64(key[:]), true
}

// Probe through ReadAt so an unsupported line anywhere in the file can
// fall back without losing the prefix or publishing any output.
func readPacked(src io.ReaderAt, start, size int64, numeric bool) ([]uint64, error) {
	in := bufio.NewReaderSize(io.NewSectionReader(src, start, size), 256<<10)
	keys := make([]uint64, 0, probeRows)

	var consumed int64

	for {
		line, err := in.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			return nil, nil
		}

		if err != nil && err != io.EOF {
			return nil, err
		}

		if len(line) == 0 {
			break
		}

		if len(keys) == maxPackedRows {
			return nil, nil
		}

		consumed += int64(len(line))
		if err == nil {
			line = line[:len(line)-1]
		}

		key, ok := packedKey(line, numeric)
		if !ok {
			return nil, nil
		}

		keys = append(keys, key)
		if len(keys) == probeRows {
			// Repeated keys are cheaper to aggregate in a hash table.
			if !numeric {
				slices.Sort(keys)

				if duplicateHeavy(keys) {
					return nil, nil
				}
			}

			estimate := size * probeRows / consumed
			estimate = min(maxPackedRows, estimate+estimate/16)
			keys = slices.Grow(keys, int(estimate)-len(keys))
		}
	}

	return keys, nil
}

// Each worker owns a contiguous input range and a disjoint slice of
// every output bucket. Assign ranges in input order to keep each pass stable.
func parallelRadix(keys []uint64, workers int) []uint64 {
	counts := make([][256]int, workers)
	scratch := make([]uint64, len(keys))
	visit := func(fn func(int, []uint64)) {
		var wg sync.WaitGroup
		for w := range workers {
			wg.Go(func() { fn(w, keys[w*len(keys)/workers:(w+1)*len(keys)/workers]) })
		}

		wg.Wait()
	}

	for shift := 0; shift < 64; shift += 8 {
		clear(counts)
		visit(func(w int, chunk []uint64) {
			hist := &counts[w]
			for _, key := range chunk {
				hist[byte(key>>shift)]++
			}
		})

		offset, used := 0, 0
		for b := range 256 {
			start := offset

			for w := range workers {
				n := counts[w][b]
				counts[w][b] = offset
				offset += n
			}

			if offset > start {
				used++
			}
		}

		if used <= 1 {
			continue
		}

		visit(func(w int, chunk []uint64) {
			offsets := &counts[w]

			for _, key := range chunk {
				b := byte(key >> shift)
				scratch[offsets[b]] = key
				offsets[b]++
			}
		})

		keys, scratch = scratch, keys
	}

	return keys
}

// Stable least-significant-byte passes. Count all digits in a single
// scan and skip constant bytes, common in both text and integer keys.
func radixSort(keys []uint64) []uint64 {
	if workers := min(runtime.GOMAXPROCS(0), len(keys)>>18); workers > 1 {
		return parallelRadix(keys, workers)
	}

	if len(keys) < 2 {
		return keys
	}

	var (
		counts  [8][256]int
		varying uint64
	)
	for _, key := range keys {
		varying |= key ^ keys[0]
		for i := range counts {
			counts[i][byte(key)]++
			key >>= 8
		}
	}

	var scratch []uint64

	for shift := 0; shift < 64; shift += 8 {
		if byte(varying>>shift) == 0 {
			continue
		}

		if scratch == nil {
			scratch = make([]uint64, len(keys))
		}

		offsets := &counts[shift/8]

		total := 0
		for i, n := range offsets {
			offsets[i] = total
			total += n
		}

		for _, key := range keys {
			b := byte(key >> shift)
			scratch[offsets[b]] = key
			offsets[b]++
		}

		keys, scratch = scratch, keys
	}

	return keys
}

func (a *accumulator) writePacked() error {
	keys := radixSort(a.packed)
	if a.numbers.reverse {
		slices.Reverse(keys)
	}

	for len(keys) > 0 {
		key := keys[0]
		n := 1
		// Reserve room for the count, key and line terminator.
		if a.out.Available() < 32 {
			if err := a.out.Flush(); err != nil {
				return err
			}
		}

		buf := a.out.AvailableBuffer()
		if a.Sink == "numeric" {
			buf = strconv.AppendInt(buf, int64(key^signBit), 10)
		} else {
			for a.Sink != "sort" && n < len(keys) && keys[n] == key {
				n++
			}

			if a.Sink == "freq" {
				buf = frequencyPrefix(buf, uint64(n))
			}

			size := 8 - bits.TrailingZeros64(key)/8
			buf = binary.BigEndian.AppendUint64(buf, key)
			buf = buf[:len(buf)-8+size]
		}

		if _, err := a.out.Write(append(buf, '\n')); err != nil {
			return err
		}

		keys = keys[n:]
	}

	return nil
}

// Two big-endian words preserve byte order. Zero bytes are excluded so
// trailing padding can be removed without storing lengths.
type wideKey struct{ hi, lo uint64 }

const maxWideRows = maxPackedRows / 2

func (a *accumulator) addWide(line []byte) error {
	// A shared prefix does not affect order or equality. Keep one copy
	// and abandon the speculative scan if any later key disagrees.
	if len(a.wide) == 0 && len(line) > 16 && len(line) <= 64 {
		a.widePrefix = bytes.Clone(line[:len(line)-16])
	}

	if len(line) > 16+len(a.widePrefix) || bytes.IndexByte(line, 0) >= 0 || len(a.wide) == maxWideRows {
		return errWide
	}

	if len(a.widePrefix) > 0 {
		var ok bool

		line, ok = bytes.CutPrefix(line, a.widePrefix)
		if !ok {
			return errWide
		}
	}

	var b [16]byte
	copy(b[:], line)
	k := wideKey{binary.BigEndian.Uint64(b[:8]), binary.BigEndian.Uint64(b[8:])}

	if len(a.wide) == cap(a.wide) {
		next := make([]wideKey, len(a.wide), min(maxWideRows, max(a.wideEstimate, 2*cap(a.wide))))
		copy(next, a.wide)
		a.wide = next
	}

	a.wide = append(a.wide, k)
	if len(a.wide) == probeRows && a.Sink != "sort" {
		seen := make(map[wideKey]struct{}, probeRows)
		for _, v := range a.wide {
			seen[v] = struct{}{}
		}

		if len(seen) <= probeRows/2 {
			return errWide
		}
	}

	return nil
}

// A stable low-word pass precedes the high word. Skip constant bytes.
func radixWide(keys []wideKey) []wideKey {
	if len(keys) < 2 {
		return keys
	}

	scratch := make([]wideKey, len(keys))

	for word := 0; word < 2; word++ {
		var (
			hist    [8][256]int
			varying uint64
		)

		first := keys[0].lo
		if word == 1 {
			first = keys[0].hi
		}

		for _, k := range keys {
			v := k.lo
			if word == 1 {
				v = k.hi
			}

			varying |= first ^ v
			for j := range hist {
				hist[j][byte(v)]++
				v >>= 8
			}
		}

		for j := range hist {
			shift := 8 * j
			if byte(varying>>shift) == 0 {
				continue
			}

			offsets := &hist[j]

			sum := 0
			for i, n := range offsets {
				offsets[i] = sum
				sum += n
			}

			for _, k := range keys {
				v := k.lo
				if word == 1 {
					v = k.hi
				}

				b := byte(v >> shift)
				scratch[offsets[b]] = k
				offsets[b]++
			}

			keys, scratch = scratch, keys
		}
	}

	return keys
}

func (a *accumulator) writeWide() error {
	keys := radixWide(a.wide)
	if a.Mode == "-r" {
		slices.Reverse(keys)
	}

	for len(keys) > 0 {
		k := keys[0]

		n := 1
		if a.Sink != "sort" {
			for n < len(keys) && keys[n] == k {
				n++
			}
		}

		if a.out.Available() < 40+len(a.widePrefix) {
			if err := a.out.Flush(); err != nil {
				return err
			}
		}

		buf := a.out.AvailableBuffer()
		if a.Sink == "freq" {
			buf = frequencyPrefix(buf, uint64(n))
		}

		buf = append(buf, a.widePrefix...)
		buf = binary.BigEndian.AppendUint64(buf, k.hi)
		buf = binary.BigEndian.AppendUint64(buf, k.lo)

		pad := bits.TrailingZeros64(k.lo) / 8
		if k.lo == 0 {
			pad += bits.TrailingZeros64(k.hi) / 8
		}

		if _, err := a.out.Write(append(buf[:len(buf)-pad], '\n')); err != nil {
			return err
		}

		keys = keys[n:]
	}

	return nil
}
