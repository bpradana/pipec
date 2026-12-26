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

	"github.com/itchyny/gojq"
	"github.com/valyala/fastjson"
)

var projection = regexp.MustCompile(`^(?:\.|(?:\.[A-Za-z_][A-Za-z_0-9]*)+)$`)

// Recover at the next physical line, including data already read ahead by Decode.
func recoverJSON(decoder *json.Decoder, stream io.Reader) (io.Reader, error) {
	buffered, err := io.ReadAll(decoder.Buffered())
	if err != nil {
		return stream, err
	}

	buffered = bytes.TrimLeft(buffered, " \t\r\n")
	if _, rest, ok := bytes.Cut(buffered, []byte{'\n'}); ok {
		return io.MultiReader(bytes.NewReader(rest), stream), nil
	}

	reader := bufio.NewReader(stream)
	for {
		_, err := reader.ReadSlice('\n')
		if err != bufio.ErrBufferFull {
			return reader, err
		}
	}
}

func (a *accumulator) readJSON(stream io.Reader) (int, error) {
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

	direct := projection.MatchString(a.Query)
	if direct && a.Query != "." {
		path = strings.Split(a.Query[1:], ".")
	}

	var array []byte

	decoder := json.NewDecoder(stream)
	status := 0

	for {
		if err := decoder.Decode(&raw); err != nil {
			if err == io.EOF {
				return status, nil
			}

			var syntax *json.SyntaxError
			if !errors.As(err, &syntax) && err != io.ErrUnexpectedEOF {
				return 1, err
			}

			fmt.Fprintln(os.Stderr, "pipec: jq:", err)

			status = 1

			stream, err = recoverJSON(decoder, stream)
			if err == io.EOF {
				return status, nil
			}

			if err != nil {
				return 1, err
			}

			decoder = json.NewDecoder(stream)

			continue
		}

		if direct || a.MatchKey != "" || len(a.ArrayFields) > 0 {
			if obj, e := parser.ParseBytes(raw); e == nil {
				if direct {
					value := obj
					for _, key := range path {
						if value == nil || value.Type() != fastjson.TypeObject {
							value = nil
							break
						}

						value = value.Get(key)
					}

					if value != nil {
						if a.Raw && value.Type() == fastjson.TypeString {
							err = a.rawString(value.GetStringBytes())
						} else {
							err = a.consume(value.MarshalTo(nil))
						}

						if err != nil {
							return 1, err
						}

						continue
					}
				} else if len(a.ArrayFields) > 0 {
					if obj.Type() == fastjson.TypeObject && bytes.IndexByte(raw, '\\') < 0 {
						var ok bool

						array, ok = projectArray(array[:0], obj, a.ArrayFields)
						if ok {
							if err := a.consume(array); err != nil {
								return 1, err
							}

							continue
						}
					}
				} else if obj.Type() == fastjson.TypeObject {
					v := obj.Get(a.MatchKey)
					if v == nil || v.Type() != fastjson.TypeString || string(v.GetStringBytes()) != a.MatchValue {
						continue
					}

					if val := obj.Get(a.OutputKey); val != nil && val.Type() == fastjson.TypeString {
						if err := a.rawString(val.GetStringBytes()); err != nil {
							return 1, err
						}

						continue
					}
				}
			}
		}

		var input any

		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()

		if err := d.Decode(&input); err != nil {
			return 1, err
		}

		results := code.Run(input)
		for {
			value, ok := results.Next()
			if !ok {
				break
			}

			if e, ok := value.(error); ok {
				fmt.Fprintln(os.Stderr, "pipec: jq:", e)

				status = 1

				break
			}

			if s, ok := value.(string); ok && a.Raw {
				if err := a.rawString([]byte(s)); err != nil {
					return 1, err
				}

				continue
			}

			data, e := gojq.Marshal(value)
			if e != nil {
				return 1, e
			}

			if err := a.consume(data); err != nil {
				return 1, err
			}
		}
	}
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

		v := obj.Get(name)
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
