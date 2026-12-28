package main

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"runtime"
	"slices"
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
	serial := func() error { return a.readText(a.reader(f)) }

	lexical := a.Sink == "sort" || a.Sink == "freq" || a.Sink == "unique"
	packable := lexical || len(a.Ops) == 0 && a.Sink == "numeric"

	ordered := a.Sink == "head" && a.N >= 65536 && !a.byteMode
	if a.Sink == "" && !a.byteMode {
		ordered = true

		for _, op := range a.Ops {
			if op.Number || op.Only {
				ordered = false
				break
			}
		}
	}

	bounded := (a.Sink == "numericTop" || a.Sink == "lexTop" || a.Sink == "keyTop") && a.N <= 4096

	reducible := bounded || a.Sink == "count" || a.Sink == "freq" || a.Sink == "unique" || a.Sink == "top"
	if a.Sink == "keysort" && len(a.SortKeys) == 1 && len(a.Ops) == 0 {
		if handled, e := a.sortKeyFile(f); handled || e != nil {
			return e
		}
	}

	if a.limit != 0 || !packable && !ordered && !reducible {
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

	if len(a.Ops) == 0 && packable && size >= 256<<10 && size <= maxPackedRows*21 {
		keys, err := readPacked(f, start, size, a.Sink == "numeric")
		if err != nil {
			return err
		}

		if keys != nil {
			a.packed = keys
			_, err = f.Seek(stat.Size(), io.SeekStart)

			return err
		}
	}

	// Probe a separate accumulator. ReadAt leaves input untouched on rejection.
	if lexical && size >= 256<<10 && size <= maxWideRows*17 {
		trial := *a
		trial.Ops = slices.Clone(a.Ops)
		trial.patterns = slices.Clone(a.patterns)
		trial.wide = make([]wideKey, 0, probeRows)
		trial.wideEstimate = int(min(1<<20, size/9+1))

		err := trial.readText(bufio.NewReaderSize(io.NewSectionReader(f, start, size), 256<<10))
		if err == nil {
			a.wide, a.widePrefix = trial.wide, trial.widePrefix
			_, err = f.Seek(stat.Size(), io.SeekStart)

			return err
		}

		if err != errWide {
			return err
		}
	}

	if !ordered && !reducible {
		return serial()
	}

	chunk := int64(chunkBytes)
	if bounded {
		chunk = 1 << 20
	}

	workers := min(runtime.GOMAXPROCS(0), int(size/chunk))
	if workers < 2 {
		return serial()
	}

	if ordered {
		return a.readOrdered(f, start, stat.Size(), workers)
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
			part.numbers.reverse = a.numbers.reverse

			part.byteMode = a.byteMode
			if a.runs != nil {
				part.runs = new(frequencyRuns)
			}

			part.patterns = a.patterns

			part.buffers = make([][]byte, len(a.Ops))
			if a.keys != nil {
				part.keys = make(map[string]uint64)
			}

			reader := io.NewSectionReader(f, bounds[i], bounds[i+1]-bounds[i])

			bufferSize := 256 << 10
			if reader.Size() >= 8<<20 && len(a.Ops) <= 1 {
				bufferSize = 1 << 20
			}

			errs[i] = part.readText(bufio.NewReaderSize(reader, bufferSize))
			part.finishRuns()
			part.restoreCounts()
		})
	}

	group.Wait()

	if a.runs != nil {
		allHashed := true

		for i := range parts {
			if parts[i].runs != nil {
				allHashed = false
				break
			}
		}

		if allHashed {
			a.runs = nil
		}
	}

	for i, part := range parts {
		if errs[i] != nil {
			return errs[i]
		}

		a.emitted = a.emitted || part.emitted

		a.count += part.count
		for _, row := range part.numbers.rows {
			a.offerNumber(row)
		}

		for _, row := range part.keyed.rows {
			a.offerKeyed(row)
		}

		if part.runs != nil {
			a.runs.runs = append(a.runs.runs, part.runs.runs...)
		}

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

// Filters, projections and head queries must preserve order. Limit speculative work to one
// window of chunks. Each worker emits at most the remaining record count.
func (a *accumulator) readOrdered(f *os.File, start, end int64, workers int) error {
	const window = 2 << 20

	buffers := make([]bytes.Buffer, workers)

	for start < end {
		bounds := []int64{start}
		for i := 0; i < workers && start < end; i++ {
			var err error

			start, err = boundary(f, min(start+window, end), end)
			if err != nil {
				return err
			}

			bounds = append(bounds, start)
		}

		n := len(bounds) - 1
		counts := make([]int, n)
		errs := make([]error, n)

		var group sync.WaitGroup
		for i := range n {
			group.Go(func() {
				buffers[i].Reset()
				part := accumulator{plan: a.plan, patterns: a.patterns, buffers: make([][]byte, len(a.Ops)), out: bufio.NewWriter(&buffers[i])}
				reader := io.NewSectionReader(f, bounds[i], bounds[i+1]-bounds[i])

				err := part.readText(bufio.NewReaderSize(reader, 128<<10))
				if err == nil || err == errDone {
					err = part.out.Flush()
				}

				counts[i] = int(part.count)
				errs[i] = err
			})
		}

		group.Wait()

		for i := range n {
			if errs[i] != nil {
				return errs[i]
			}

			block := buffers[i].Bytes()
			if a.Sink == "head" && counts[i] > a.N {
				rest := block
				for range a.N {
					rest = rest[bytes.IndexByte(rest, '\n')+1:]
				}

				block = block[:len(block)-len(rest)]
			}

			if _, err := a.out.Write(block); err != nil {
				return err
			}

			if a.Sink != "head" {
				a.emitted = a.emitted || len(block) > 0
				continue
			}

			a.N -= counts[i]
			if a.N <= 0 {
				_, err := f.Seek(bounds[i+1], io.SeekStart)
				return err
			}
		}
	}

	_, err := f.Seek(end, io.SeekStart)

	return err
}
