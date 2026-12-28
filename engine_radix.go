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
			for n < len(keys) && keys[n] == key {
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
