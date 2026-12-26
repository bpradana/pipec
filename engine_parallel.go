package main

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"runtime"
	"sync"
)

const chunkBytes = 8 << 20

// Return the first line boundary at or after pos. ReadAt leaves the shared
// offset alone until every worker has finished.
func boundary(f *os.File, pos, end int64) (int64, error) {
	var block [32768]byte
	for cursor := pos - 1; cursor < end; {
		n, err := f.ReadAt(block[:min(int64(len(block)), end-cursor)], cursor)
		if i := bytes.IndexByte(block[:n], '\n'); i >= 0 {
			return cursor + int64(i) + 1, nil
		}

		if err != nil {
			return 0, err
		}

		cursor += int64(n)
	}

	return end, nil
}

// Only associative reductions can merge unordered chunks. Keep key-limited
// jobs serial so the requested cap applies across the entire input.
func (a *accumulator) readFile(f *os.File) error {
	serial := func() error { return a.readText(bufio.NewReaderSize(f, 256<<10)) }
	if a.limit != 0 || (a.Sink != "count" && a.Sink != "freq" && a.Sink != "top") {
		return serial()
	}

	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		return serial()
	}

	start, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return serial()
	}

	size := stat.Size() - start

	workers := min(runtime.GOMAXPROCS(0), 8, int(size/chunkBytes))
	if workers < 2 {
		return serial()
	}

	bounds := []int64{start}
	for i := 1; i < workers; i++ {
		pos := start + size/int64(workers)*int64(i)
		if pos <= bounds[len(bounds)-1] {
			continue
		}

		cut, err := boundary(f, pos, stat.Size())
		if err != nil {
			return err
		}

		if cut < stat.Size() {
			bounds = append(bounds, cut)
		} else {
			break
		}
	}

	bounds = append(bounds, stat.Size())
	parts := make([]accumulator, len(bounds)-1)
	errs := make([]error, len(parts))

	var group sync.WaitGroup
	for i := range parts {
		group.Go(func() {
			part := &parts[i]
			part.plan = a.plan
			part.patterns = a.patterns

			part.buffers = make([][]byte, len(a.Ops))
			if a.keys != nil {
				part.keys = make(map[string]uint64)
			}

			reader := io.NewSectionReader(f, bounds[i], bounds[i+1]-bounds[i])
			errs[i] = part.readText(bufio.NewReaderSize(reader, 256<<10))
		})
	}

	group.Wait()

	for i, part := range parts {
		if errs[i] != nil {
			return errs[i]
		}

		a.emitted = a.emitted || part.emitted

		a.count += part.count
		if len(part.keys) > len(a.keys) {
			a.keys, part.keys = part.keys, a.keys
		}

		for key, n := range part.keys {
			a.keys[key] += n
		}
	}

	_, err = f.Seek(stat.Size(), io.SeekStart)

	return err
}
