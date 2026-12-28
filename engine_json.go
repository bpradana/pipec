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

	fast := len(a.ObjectFields) > 0 || direct || a.MatchKey != "" || len(a.ArrayFields) > 0

	var array []byte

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
		// Escaped strings must be decoded and emitted with consistent spelling.
		if fast && bytes.IndexByte(raw, '\\') < 0 {
			if obj, e := parser.ParseBytes(raw); e == nil {
				if direct {
					value := obj
					for _, key := range path {
						if value == nil || value.Type() != fastjson.TypeObject {
							value = nil
							break
						}

						value = lastField(value, key)
					}

					if value != nil {
						if a.Raw && value.Type() == fastjson.TypeString {
							err = a.rawString(value.GetStringBytes())
						} else {
							err = a.emitJSON(value.MarshalTo(nil))
						}

						if err != nil {
							return status, err
						}

						continue
					}
				} else if len(a.ObjectFields) > 0 {
					if obj.Type() == fastjson.TypeObject {
						array = append(array[:0], '{')

						for i, name := range a.ObjectFields {
							if i > 0 {
								array = append(array, ',')
							}

							array = append(array, '"')
							array = append(array, name...)

							array = append(array, '"', ':')
							if v := lastField(obj, name); v != nil {
								array = v.MarshalTo(array)
							} else {
								array = append(array, "null"...)
							}
						}

						array = append(array, '}')
						if err := a.emitJSON(array); err != nil {
							return status, err
						}

						continue
					}
				} else if len(a.ArrayFields) > 0 {
					if obj.Type() == fastjson.TypeObject {
						var ok bool

						array, ok = projectArray(array[:0], obj, a.ArrayFields)
						if ok {
							if err := a.emitJSON(array); err != nil {
								return status, err
							}

							continue
						}
					}
				} else if obj.Type() == fastjson.TypeObject {
					v := lastField(obj, a.MatchKey)
					if (v != nil && v.Type() == fastjson.TypeString && string(v.GetStringBytes()) == a.MatchValue) == a.NotEqual {
						continue
					}

					if val := lastField(obj, a.OutputKey); val != nil && val.Type() == fastjson.TypeString {
						if err := a.rawString(val.GetStringBytes()); err != nil {
							return status, err
						}

						continue
					}
				}
			}
		}

		if fast {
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

// For simple string fields the raw representation is already compact JSON.
// Delegate other types and escaped values to gojq for its formatting rules.
func projectArray(dst []byte, obj *fastjson.Value, fields []string) ([]byte, bool) {
	dst = append(dst, '[')

	for i, name := range fields {
		if i > 0 {
			dst = append(dst, ',')
		}

		v := lastField(obj, name)
		if v == nil {
			dst = append(dst, "null"...)
			continue
		}

		if v.Type() != fastjson.TypeString {
			return dst, false
		}

		dst = v.MarshalTo(dst)
	}

	return append(dst, ']'), true
}
