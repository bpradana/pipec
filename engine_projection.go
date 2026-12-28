package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/itchyny/gojq"
	"github.com/valyala/fastjson"
)

// A projection only emits complete records. Reductions and downstream
// transformations have their own state and stay on their existing paths.
type jsonProjection struct {
	path, fields   []string
	prefixes       [][]byte
	match, literal string
	invert, object bool
}

func (p plan) outputProjection() (jsonProjection, bool) {
	var q jsonProjection
	if p.Sink != "" || len(p.Ops) > 0 || p.stats != nil {
		return q, false
	}

	switch {
	case p.MatchKey != "":
		q.path = []string{p.OutputKey}
		q.match, q.literal, q.invert = p.MatchKey, p.MatchValue, p.NotEqual
	case p.Raw && p.Query != "." && projection().MatchString(p.Query):
		q.path = strings.Split(p.Query[1:], ".")
	case !p.Pretty && len(p.ObjectFields)+len(p.ArrayFields) > 0:
		q.fields = p.ArrayFields
		if len(p.ObjectFields) > 0 {
			q.fields = p.ObjectFields
			q.object = true
		}

		for i, k := range q.fields {
			prefix := ","
			if i == 0 {
				prefix = "["
				if q.object {
					prefix = "{"
				}
			}

			if q.object {
				prefix += `"` + k + `":`
			}

			q.prefixes = append(q.prefixes, []byte(prefix))
		}
	default:
		return q, false
	}

	return q, true
}

type projectionBlock struct {
	in, out []byte
	parser  fastjson.Parser
	ok      bool
	err     error
}

func (b *projectionBlock) read(f *os.File, start, end int64, q jsonProjection) {
	b.ok = false
	b.out = b.out[:0]

	size := int(end - start)
	if cap(b.in) < size {
		b.in = make([]byte, size+32768)
	}

	if b.out == nil {
		capacity := size
		if len(q.path) > 0 {
			capacity = size / 4
		}

		b.out = make([]byte, 0, capacity)
	}

	data := b.in[:size]

	_, b.err = f.ReadAt(data, start)
	if b.err != nil {
		return
	}

	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte{'\n'})
		data = rest

		line = bytes.Trim(line, " \t\r")
		if len(line) == 0 {
			continue
		}

		if !b.project(line, q) || len(b.out) > 4<<20 {
			return
		}
	}

	b.ok = true
}

// The compact scanner validates all fields. The general branch validates
// the entire JSON value before using the reusable parser's borrowed views.
func (b *projectionBlock) project(line []byte, q jsonProjection) bool {
	if len(q.path) > 1 {
		if value, rest, ok := compactPath(line, q.path, 0); ok && len(rest) == 0 {
			if value == nil {
				b.out = append(b.out, "null"...)
			} else {
				b.out = append(b.out, value...)
			}

			b.out = append(b.out, '\n')

			return true
		}
	}

	if len(q.path) == 1 {
		test, value, ok := flatFields(line, q.match, q.path[0])
		if ok {
			if q.match != "" && (test != nil && string(test) == q.literal) == q.invert {
				return true
			}

			if value == nil {
				b.out = append(b.out, "null"...)
			} else {
				b.out = append(b.out, value...)
			}

			b.out = append(b.out, '\n')

			return true
		}
	}

	if len(q.fields) == 2 {
		left, right, ok := flatFields(line, q.fields[0], q.fields[1])
		if ok {
			for i, v := range [2][]byte{left, right} {
				b.out = append(b.out, q.prefixes[i]...)
				if v == nil {
					b.out = append(b.out, "null"...)
				} else {
					b.out = append(b.out, '"')
					b.out = append(b.out, v...)
					b.out = append(b.out, '"')
				}
			}

			if q.object {
				b.out = append(b.out, '}')
			} else {
				b.out = append(b.out, ']')
			}

			b.out = append(b.out, '\n')

			return true
		}
	}

	if len(line) == 0 || line[0] != '{' || !utf8.Valid(line) || !json.Valid(line) {
		return false
	}

	escaped := bytes.IndexByte(line, '\\') >= 0
	if escaped && !validSurrogates(line) {
		return false
	}

	obj, err := b.parser.ParseBytes(line)
	if err != nil {
		return false
	}

	if q.match != "" {
		v := lastField(obj, q.match)
		if (v != nil && v.Type() == fastjson.TypeString && string(v.GetStringBytes()) == q.literal) == q.invert {
			return true
		}
	}

	if len(q.path) > 0 {
		v := obj
		for _, key := range q.path {
			if v == nil || v.Type() == fastjson.TypeNull {
				break
			}

			if v.Type() != fastjson.TypeObject {
				return false
			}

			v = lastField(v, key)
		}

		if !b.scalar(v, true, escaped) {
			return false
		}
	} else {
		for i, key := range q.fields {
			b.out = append(b.out, q.prefixes[i]...)
			if !b.scalar(lastField(obj, key), false, escaped) {
				return false
			}
		}

		if q.object {
			b.out = append(b.out, '}')
		} else {
			b.out = append(b.out, ']')
		}
	}

	b.out = append(b.out, '\n')

	return true
}

// fastjson tolerates unpaired surrogates differently from encoding/json.
// Only use it for well-formed pairs. json.Valid has already checked syntax.
func validSurrogates(s []byte) bool {
	for {
		i := bytes.IndexByte(s, '\\')
		if i < 0 {
			return true
		}

		s = s[i+1:]
		if s[0] != 'u' {
			s = s[1:]
			continue
		}

		if s[1]|32 == 'd' && s[2] >= '8' {
			if s[2]|32 >= 'c' || len(s) < 11 || s[5] != '\\' || s[6] != 'u' || s[7]|32 != 'd' || s[8]|32 < 'c' {
				return false
			}

			s = s[11:]
		} else {
			s = s[5:]
		}
	}
}

func (b *projectionBlock) scalar(v *fastjson.Value, raw, escaped bool) bool {
	if v == nil {
		b.out = append(b.out, "null"...)
		return true
	}

	switch v.Type() {
	case fastjson.TypeString:
		s := v.GetStringBytes()
		if raw {
			b.out = append(b.out, s...)
			return true
		}

		if !escaped {
			b.out = v.MarshalTo(b.out)
			return true
		}
		// Encode quotes and backslashes directly. Let gojq spell uncommon control bytes.
		start := len(b.out)
		b.out = append(b.out, '"')

		for _, c := range s {
			if c < 32 || c == 127 {
				encoded, err := gojq.Marshal(string(v.GetStringBytes()))
				if err != nil {
					return false
				}

				b.out = append(b.out[:start], encoded...)

				return true
			}

			if c == '"' || c == '\\' {
				b.out = append(b.out, '\\')
			}

			b.out = append(b.out, c)
		}

		b.out = append(b.out, '"')
	case fastjson.TypeNumber:
		if escaped {
			return false
		}

		b.out = v.MarshalTo(b.out)
	case fastjson.TypeTrue, fastjson.TypeFalse, fastjson.TypeNull:
		b.out = v.MarshalTo(b.out)
	default:
		return false
	}

	return true
}

// Commit blocks in order. On a multiline, oversized or unsupported record,
// restart the streaming decoder at the first unpublished block.
func (a *accumulator) projectFile(f *os.File) (bool, error) {
	q, ok := a.outputProjection()
	if !ok {
		return false, nil
	}

	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return false, nil
	}

	start, err := f.Seek(0, io.SeekCurrent)
	if err != nil || st.Size()-start < 512<<10 {
		return false, nil
	}

	const chunk = 1 << 20

	n := min(runtime.GOMAXPROCS(0), int((st.Size()-start+chunk-1)/chunk))
	blocks := make([]projectionBlock, n)

	bounds := make([]int64, n+1)
	for start < st.Size() {
		bounds[0] = start

		count := 0
		for count < n && bounds[count] < st.Size() {
			pos := min(bounds[count]+chunk, st.Size())

			end, e := boundary(f, pos, min(pos+32768, st.Size()))
			if e != nil {
				return false, e
			}

			if end != st.Size() && end == pos+32768 {
				break
			}

			count++
			bounds[count] = end
		}

		var wg sync.WaitGroup
		for i := range count {
			wg.Go(func() { blocks[i].read(f, bounds[i], bounds[i+1], q) })
		}

		wg.Wait()

		for i := range count {
			block := &blocks[i]
			if block.err != nil {
				return false, block.err
			}

			if !block.ok {
				_, err = f.Seek(start, io.SeekStart)
				return false, err
			}

			if _, err = a.out.Write(block.out); err != nil {
				return false, err
			}

			// A BOM is only valid at the start of the original input.
			a.jsonContinuation = true
			start = bounds[i+1]
		}

		if count == 0 {
			break
		}
	}

	_, err = f.Seek(start, io.SeekStart)

	return start == st.Size(), err
}

// compactPath validates compact, unescaped objects while following one
// raw field path. Return the remaining input so callers validate siblings
// even after finding the requested value. Later duplicate keys win.
func compactPath(s []byte, path []string, depth int) (value, rest []byte, ok bool) {
	if depth >= 32 || len(s) < 2 || s[0] != '{' {
		return nil, nil, false
	}

	s = s[1:]
	if s[0] == '}' {
		return nil, s[1:], true
	}

	for {
		if len(s) < 4 || s[0] != '"' {
			return nil, nil, false
		}

		i := 1
		for i < len(s) && plainJSONByte[s[i]] {
			i++
		}

		if i+2 >= len(s) || s[i] != '"' || s[i+1] != ':' {
			return nil, nil, false
		}

		match := len(path) > 0 && string(s[1:i]) == path[0]
		s = s[i+2:]

		var field []byte

		switch s[0] {
		case '{':
			var child []string

			if match {
				if len(path) == 1 {
					return nil, nil, false
				}

				child = path[1:]
			}

			field, s, ok = compactPath(s, child, depth+1)
			if !ok {
				return nil, nil, false
			}
		case '"':
			i = 1
			for i < len(s) && plainJSONByte[s[i]] {
				i++
			}

			if i >= len(s) || s[i] != '"' || match && len(path) > 1 {
				return nil, nil, false
			}

			field, s = s[1:i], s[i+1:]
		case 'n':
			if !bytes.HasPrefix(s, []byte("null")) {
				return nil, nil, false
			}

			s = s[4:]
		default:
			// Only skip unsigned integers. Other scalars use the general parser.
			if match || s[0] < '0' || s[0] > '9' {
				return nil, nil, false
			}

			i = 1
			if s[0] != '0' {
				for i < len(s) && s[i] >= '0' && s[i] <= '9' {
					i++
				}
			}

			s = s[i:]
		}

		if match {
			value = field
		}

		if len(s) == 0 {
			return nil, nil, false
		}

		if s[0] == '}' {
			return value, s[1:], true
		}

		if s[0] != ',' {
			return nil, nil, false
		}

		s = s[1:]
	}
}
