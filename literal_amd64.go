package main

import (
	"math/bits"
	"unsafe"

	"golang.org/x/sys/cpu"
)

//go:noescape
func literalMasks(data *byte, pattern uint64) (breaks, hits uint64)

func init() {
	if cpu.X86.HasAVX2 {
		maskBlocks = vectorStarts
	}
}

// The caller reserves an extra slot for the next line start and two
// readable suffix bytes for matches straddling a block boundary.
func vectorStarts(data *byte, blocks int, pattern uint64, dst *uint32, offset, start int) int {
	out := unsafe.Slice(dst, blocks+1)
	n := 0

	for i := range blocks {
		nl, hits := literalMasks((*byte)(unsafe.Add(unsafe.Pointer(data), 64*i)), pattern)
		if hits != 0 {
			if hits&(hits-1) != 0 {
				return -1
			}

			pos := start
			if prior := nl & (hits - 1); prior != 0 {
				pos = offset + bits.Len64(prior)
			}

			out[n] = uint32(pos)
			n++
		}

		if nl != 0 {
			start = offset + bits.Len64(nl)
		}

		offset += 64
	}

	out[n] = uint32(start)

	return n
}
