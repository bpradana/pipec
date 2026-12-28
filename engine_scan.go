package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// Match complete lines in-place. Carry only the overlap needed for a match
// across buffer boundaries, even for arbitrarily long records.
func (a *accumulator) countLiteral(in *bufio.Reader, op operation) error {
	needle := []byte(op.Pattern)

	var carry []byte

	matched := false

	for {
		line, err := in.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 && !matched && carry == nil {
			return nil
		}

		if err != nil && err != io.EOF && err != bufio.ErrBufferFull {
			return err
		}

		if err == nil {
			line = line[:len(line)-1]
		}

		if !matched {
			if carry != nil {
				line = append(carry, line...)
			}

			matched = containsLiteral(line, needle)
		}

		if err == bufio.ErrBufferFull {
			if !matched {
				carry = append(carry[:0], line[max(0, len(line)-len(needle)+1):]...)
				if carry == nil {
					carry = []byte{}
				}
			}

			continue
		}

		if matched != op.Invert {
			a.count++
			a.emitted = true
		}

		if err == io.EOF {
			return nil
		}

		carry = nil
		matched = false
	}
}

// A single lookup terminates both the key and value scans on any byte
// requiring JSON string decoding, validation, or an end-quote check.
var plainJSONByte = func() [256]bool {
	var plain [256]bool
	for i := 32; i < 128; i++ {
		plain[i] = i != '"' && i != '\\'
	}

	return plain
}()

// A compact object of unescaped strings is common in line-oriented logs.
// Validate every byte, including fields we don't return. Any other grammar
// goes back to the existing JSON decoder before publishing a result.
func flatFields(b []byte, match, output string) (test, value []byte, ok bool) {
	if len(b) < 2 || b[0] != '{' || b[len(b)-1] != '}' {
		return nil, nil, false
	}

	if len(b) == 2 {
		return nil, nil, true
	}

	for i := 1; ; {
		if i >= len(b) || b[i] != '"' {
			return nil, nil, false
		}

		i++

		start := i
		for i < len(b) && plainJSONByte[b[i]] {
			i++
		}

		if i+3 >= len(b) || b[i] != '"' || b[i+1] != ':' || b[i+2] != '"' {
			return nil, nil, false
		}

		key := b[start:i]
		i += 3

		start = i
		for {
			for i < len(b) && plainJSONByte[b[i]] {
				i++
			}

			if i >= len(b) || b[i] < utf8.RuneSelf {
				break
			}

			_, width := utf8.DecodeRune(b[i:])
			if width == 1 {
				return nil, nil, false
			}

			i += width
		}

		if i+1 >= len(b) || b[i] != '"' {
			return nil, nil, false
		}

		if string(key) == match {
			test = b[start:i]
		}

		if string(key) == output {
			value = b[start:i]
		}

		i++
		if i == len(b)-1 {
			return test, value, true
		}

		if b[i] != ',' {
			return nil, nil, false
		}

		i++
	}
}

type jsonReduction struct {
	total uint64
	keys  map[string]uint64
	ok    bool
}

func (p *plan) reduceJSONChunk(r *bufio.Reader, dest *jsonReduction) {
	var result accumulator

	aggregate := p.Sink != "count"
	if aggregate {
		result.keys = make(map[string]uint64)
	}

	for {
		line, e := r.ReadSlice('\n')
		if e != nil && e != io.EOF {
			return
		}

		if e == nil {
			line = line[:len(line)-1]
		}

		if len(line) > 0 && (line[0] != '{' || line[len(line)-1] != '}') {
			line = bytes.Trim(line, " \t\r")
		}

		if len(line) > 0 {
			test, value, ok := flatFields(line, p.MatchKey, p.OutputKey)
			if !ok && (p.OutputKey != "" || line[0] != '{' || !json.Valid(line)) {
				return
			}

			if p.MatchKey == "" || (test != nil && string(test) == p.MatchValue) != p.NotEqual {
				result.count++

				if aggregate {
					if value == nil {
						value = []byte("null")
					}

					// This reduction has no distinct-key limit.
					_ = result.incrementKey(value)
				}
			}
		}

		if e == io.EOF {
			result.restoreCounts()
			*dest = jsonReduction{total: result.count, keys: result.keys, ok: true}

			return
		}
	}
}

// Workers read disjoint whole records with ReadAt. Only a complete successful
// reduction advances the caller's offset or changes the live accumulator.
func (a *accumulator) reduceJSONFile(f *os.File) (bool, error) {
	p := a.plan
	if len(p.Ops) != 0 || a.stats != nil || a.limit != 0 {
		return false, nil
	}

	switch {
	case !p.Pretty && len(p.ObjectFields)+len(p.ArrayFields) > 0:
		if p.Sink != "count" {
			return false, nil
		}
	case p.rawSelector() || p.Raw && projection().MatchString(p.Query) && strings.Count(p.Query, ".") == 1 && p.Query != ".":
		if p.Sink != "count" && p.Sink != "freq" && p.Sink != "unique" && p.Sink != "top" {
			return false, nil
		}

		if p.MatchKey == "" {
			p.OutputKey = p.Query[1:]
		}
	default:
		return false, nil
	}

	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return false, nil
	}

	start, err := f.Seek(0, io.SeekCurrent)
	if err != nil || start >= st.Size() {
		return false, nil
	}

	size := st.Size() - start
	n := min(runtime.GOMAXPROCS(0), 1+int(size>>19))

	bounds := []int64{start}
	for i := 1; i < n; i++ {
		pos := start + size*int64(i)/int64(n)
		if pos <= bounds[len(bounds)-1] {
			continue
		}

		end, e := boundary(f, pos, st.Size())
		if e != nil {
			return false, e
		}

		if end < st.Size() {
			bounds = append(bounds, end)
		}
	}

	bounds = append(bounds, st.Size())
	parts := make([]jsonReduction, len(bounds)-1)

	const bufferSize = 128 << 10

	var wg sync.WaitGroup
	for i := range parts {
		wg.Go(func() {
			r := bufio.NewReaderSize(io.NewSectionReader(f, bounds[i], bounds[i+1]-bounds[i]), bufferSize)
			p.reduceJSONChunk(r, &parts[i])
		})
	}

	wg.Wait()

	for _, part := range parts {
		if !part.ok {
			return false, nil
		}
	}

	if _, err = f.Seek(st.Size(), io.SeekStart); err != nil {
		return false, err
	}

	a.runs = nil
	for _, part := range parts {
		a.count += part.total
		if len(part.keys) > len(a.keys) {
			a.keys, part.keys = part.keys, a.keys
		}

		for k, v := range part.keys {
			a.keys[k] += v
		}
	}

	a.emitted = a.count > 0

	return true, nil
}

// Only adjacent literal predicates over the same unmodified record commute.
// Estimate rejection rates from the first buffered records without advancing
// the stream. Clone before reordering because workers share a logical plan.
func (a *accumulator) prioritizeFilters(in *bufio.Reader) error {
	n := 0

	for i := range a.Ops {
		op := &a.Ops[i]
		if op.Kind != "grep" || op.Regex || op.Only || op.Word || op.Number || i == 8 {
			break
		}

		n++
	}

	if n < 2 {
		return nil
	}

	if _, e := in.Peek(1); e != nil {
		return e
	}

	sample, _ := in.Peek(min(32768, in.Buffered()))

	var reject [8]int

	for len(sample) > 0 {
		line, rest, ok := bytes.Cut(sample, []byte{'\n'})
		if !ok {
			break
		}

		for i := range n {
			op := &a.Ops[i]
			if containsLiteral(line, []byte(op.Pattern)) == op.Invert {
				reject[i]++
			}
		}

		sample = rest
	}

	best := 0
	for i := 1; i < n; i++ {
		if reject[i] > reject[best] {
			best = i
		}
	}

	if best != 0 {
		a.Ops = slices.Clone(a.Ops)
		a.Ops[0], a.Ops[best] = a.Ops[best], a.Ops[0]
	}

	return nil
}
