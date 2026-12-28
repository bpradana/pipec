package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/itchyny/gojq"
	"github.com/valyala/fastjson"
)

var simpleIterator = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^\.([A-Za-z_][A-Za-z_0-9]*)?\[\](?:\s*\|\s*\.([A-Za-z_][A-Za-z_0-9]*))?$`)
})
var projection = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^(?:\.|(?:\.[A-Za-z_][A-Za-z_0-9]*)+)$`) })

// Reuse one replay buffer for decoder read-ahead. Nesting MultiReaders here
// retains all prior readers on streams containing many malformed lines.
type jsonStream struct {
	*bufio.Reader
	replay []byte
}

func (s *jsonStream) Read(p []byte) (int, error) {
	if len(s.replay) == 0 {
		return s.Reader.Read(p)
	}

	n := copy(p, s.replay)
	s.replay = s.replay[n:]

	return n, nil
}

func (s *jsonStream) recover(decoder *json.Decoder) error {
	data, err := io.ReadAll(decoder.Buffered())
	if err != nil {
		return err
	}

	data = bytes.TrimLeft(data, " \t\r\n")
	if _, rest, ok := bytes.Cut(data, []byte{'\n'}); ok {
		s.replay = append(rest, s.replay...)
		return nil
	}

	if _, rest, ok := bytes.Cut(s.replay, []byte{'\n'}); ok {
		s.replay = rest
		return nil
	}

	s.replay = nil
	for {
		_, err := s.ReadSlice('\n')
		if err != bufio.ErrBufferFull {
			return err
		}
	}
}

func (p plan) rawSelector() bool {
	return p.Raw && p.MatchKey != "" && p.OutputKey != ""
}

func lastField(obj *fastjson.Value, key string) *fastjson.Value {
	var result *fastjson.Value

	obj.GetObject().Visit(func(k []byte, v *fastjson.Value) {
		if string(k) == key {
			result = v
		}
	})

	return result
}

func (a *accumulator) readJSON(reader *bufio.Reader) (int, error) {
	if b, err := reader.Peek(1); err == nil && b[0] == 0xef {
		if bom, _ := reader.Peek(3); !a.jsonContinuation && bytes.Equal(bom, []byte{0xef, 0xbb, 0xbf}) {
			_, _ = reader.Discard(3)
		}
	}

	stream := &jsonStream{Reader: reader}

	query, err := gojq.Parse(a.Query)
	if err != nil {
		return 1, err
	}

	code, err := gojq.Compile(query)
	if err != nil {
		return 1, err
	}

	var (
		parser fastjson.Parser
		raw    json.RawMessage
		path   []string
	)

	direct := projection().MatchString(a.Query)
	if direct && a.Query != "." {
		path = strings.Split(a.Query[1:], ".")
	}

	iterator := simpleIterator().FindStringSubmatch(a.Query)
	fast := len(a.ObjectFields) > 0 || direct || a.MatchKey != "" || len(a.ArrayFields) > 0 || iterator != nil

	decoder := json.NewDecoder(stream)
	decoder.UseNumber()

	status := 0

	for {
		var input any

		if fast {
			err = decoder.Decode(&raw)
		} else {
			err = decoder.Decode(&input)
		}

		if err != nil {
			if err == io.EOF {
				return status, nil
			}

			var syntax *json.SyntaxError
			if !errors.As(err, &syntax) && err != io.ErrUnexpectedEOF {
				return status, err
			}

			fmt.Fprintln(os.Stderr, "pipec: jq:", err)

			status = 1
			if err = stream.recover(decoder); err == io.EOF {
				return status, nil
			} else if err != nil {
				return status, err
			}

			decoder = json.NewDecoder(stream)
			decoder.UseNumber()

			continue
		}

		if fast {
			if obj, e := parser.ParseBytes(raw); e == nil {
				handled, e := a.orderedQuery(obj, path, iterator)
				if e != nil {
					return status, e
				}

				if handled {
					continue
				}
			}

			d := json.NewDecoder(bytes.NewReader(raw))
			d.UseNumber()

			if err := d.Decode(&input); err != nil {
				return status, err
			}
		}

		if !fast && a.workers > 1 {
			if e := a.jsonBatch(decoder, code, input, &status); e != nil {
				return status, e
			}

			continue
		}

		row := startQuery(code, input)
		if e := a.writeQuery(row, &status); e != nil {
			return status, e
		}
	}
}

// Start independent queries concurrently, then drain their iterators in
// source order. A query can produce arbitrarily many results per input.
type queryRow struct {
	iter  gojq.Iter
	first any
	ok    bool
}

func startQuery(code *gojq.Code, input any) queryRow {
	it := code.Run(input)
	first, ok := it.Next()

	return queryRow{it, first, ok}
}

func (a *accumulator) writeQuery(row queryRow, status *int) error {
	for v, ok := row.first, row.ok; ok; v, ok = row.iter.Next() {
		if err := a.jsonValue(v, status); err != nil {
			return err
		}

		if _, failed := v.(error); failed {
			break
		}
	}

	return nil
}

func (a *accumulator) jsonBatch(decoder *json.Decoder, code *gojq.Code, first any, status *int) error {
	batch := []any{first}

	start := decoder.InputOffset()
	for len(batch) < 256 && decoder.InputOffset()-start < 1<<20 {
		var input any
		// Decode retains stream errors. The outer loop handles recovery after
		// the values already decoded here have been emitted.
		if decoder.Decode(&input) != nil {
			break
		}

		batch = append(batch, input)
	}

	rows := make([]queryRow, len(batch))

	var wg sync.WaitGroup
	for i := range min(a.workers, len(batch)) {
		wg.Go(func() {
			for j := i; j < len(batch); j += a.workers {
				rows[j] = startQuery(code, batch[j])
			}
		})
	}

	wg.Wait()

	for _, row := range rows {
		if err := a.writeQuery(row, status); err != nil {
			return err
		}
	}

	return nil
}

func (a *accumulator) jsonValue(value any, status *int) error {
	if e, ok := value.(error); ok {
		fmt.Fprintln(os.Stderr, "pipec: jq:", e)

		*status = 1

		return nil
	}

	if s, ok := value.(string); ok && a.Raw {
		return a.rawString([]byte(s))
	}

	if obj, ok := value.(map[string]any); ok && len(a.ObjectFields) > 0 {
		data := []byte{'{'}

		for i, key := range a.ObjectFields {
			if i > 0 {
				data = append(data, ',')
			}

			data = append(data, '"')
			data = append(data, key...)
			data = append(data, '"', ':')

			v, err := gojq.Marshal(obj[key])
			if err != nil {
				return err
			}

			data = append(data, v...)
		}

		return a.emitJSON(append(data, '}'))
	}

	data, err := gojq.Marshal(value)
	if err != nil {
		return err
	}

	return a.emitJSON(data)
}

func (a *accumulator) emitJSON(data []byte) error {
	if a.Pretty && len(data) > 0 && (data[0] == '{' || data[0] == '[') {
		var out bytes.Buffer
		if err := json.Indent(&out, data, "", "  "); err != nil {
			return err
		}

		return a.rawString(out.Bytes())
	}

	return a.consume(data)
}

func (a *accumulator) rawString(b []byte) error {
	for {
		line, rest, more := bytes.Cut(b, []byte{'\n'})
		if err := a.consume(line); err != nil || !more {
			return err
		}

		b = rest
	}
}

// Visit keys in source order. Duplicate keys replace their first value in place.
func orderedFields(obj *fastjson.Value) ([]string, map[string]*fastjson.Value) {
	var keys []string

	values := make(map[string]*fastjson.Value)

	obj.GetObject().Visit(func(key []byte, v *fastjson.Value) {
		if values[string(key)] == nil {
			keys = append(keys, string(key))
		}

		values[string(key)] = v
	})

	return keys, values
}

func appendOrdered(dst []byte, v *fastjson.Value) []byte {
	if v == nil {
		return append(dst, "null"...)
	}

	switch v.Type() {
	case fastjson.TypeString:
		b, _ := gojq.Marshal(string(v.GetStringBytes()))
		return append(dst, b...)
	case fastjson.TypeArray:
		dst = append(dst, '[')

		for i, item := range v.GetArray() {
			if i > 0 {
				dst = append(dst, ',')
			}

			dst = appendOrdered(dst, item)
		}

		return append(dst, ']')
	case fastjson.TypeObject:
		keys, values := orderedFields(v)

		dst = append(dst, '{')

		for i, key := range keys {
			if i > 0 {
				dst = append(dst, ',')
			}

			b, _ := gojq.Marshal(key)
			dst = append(dst, b...)
			dst = appendOrdered(append(dst, ':'), values[key])
		}

		return append(dst, '}')
	default:
		return v.MarshalTo(dst)
	}
}

func (a *accumulator) emitOrdered(v *fastjson.Value) error {
	if a.Raw && v != nil && v.Type() == fastjson.TypeString {
		return a.rawString(v.GetStringBytes())
	}

	return a.emitJSON(appendOrdered(nil, v))
}

func (a *accumulator) orderedQuery(obj *fastjson.Value, path, iterator []string) (bool, error) {
	if iterator != nil && iterator[1] != "" {
		path = iterator[1:2]
	}

	for _, key := range path {
		if obj == nil || obj.Type() == fastjson.TypeNull {
			break
		}

		if obj.Type() != fastjson.TypeObject {
			return false, nil
		}

		obj = lastField(obj, key)
	}

	if iterator != nil {
		if obj == nil {
			return false, nil
		}

		var items []*fastjson.Value

		switch obj.Type() {
		case fastjson.TypeArray:
			items = obj.GetArray()
		case fastjson.TypeObject:
			keys, values := orderedFields(obj)
			for _, k := range keys {
				items = append(items, values[k])
			}
		default:
			return false, nil
		}

		if iterator[2] != "" {
			for _, item := range items {
				if item.Type() != fastjson.TypeObject {
					return false, nil
				}
			}
		}

		for _, item := range items {
			if iterator[2] != "" {
				item = lastField(item, iterator[2])
			}

			if err := a.emitOrdered(item); err != nil {
				return true, err
			}
		}

		return true, nil
	}

	if a.MatchKey != "" {
		if obj.Type() != fastjson.TypeObject {
			return false, nil
		}

		v := lastField(obj, a.MatchKey)
		if (v != nil && v.Type() == fastjson.TypeString && string(v.GetStringBytes()) == a.MatchValue) == a.NotEqual {
			return true, nil
		}

		if a.OutputKey != "" {
			obj = lastField(obj, a.OutputKey)
		}
	}

	fields := a.ArrayFields
	start, end := byte('['), byte(']')

	if len(a.ObjectFields) > 0 {
		fields = a.ObjectFields
		start, end = '{', '}'
	}

	if len(fields) == 0 {
		return true, a.emitOrdered(obj)
	}

	if obj.Type() != fastjson.TypeObject {
		return false, nil
	}

	dst := []byte{start}

	for i, name := range fields {
		if i > 0 {
			dst = append(dst, ',')
		}

		if start == '{' {
			dst = append(dst, '"')
			dst = append(dst, name...)
			dst = append(dst, '"', ':')
		}

		dst = appendOrdered(dst, lastField(obj, name))
	}

	return true, a.emitJSON(append(dst, end))
}
