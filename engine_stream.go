package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Byte-oriented commands preserve partial records and form a boundary
// between groups of line-oriented transformations.
func (a *accumulator) stream(f *os.File) error {
	switch a.Sink {
	case "gzip":
		z, err := gzip.NewReader(f)
		if err != nil {
			return err
		}

		_, err = io.Copy(a.out, z)
		if err != nil {
			return err
		}

		return z.Close()
	case "sed":
		in := a.reader(f)
		for {
			line, err := in.ReadBytes('\n')
			if len(line) > 0 {
				if _, e := a.out.Write(bytes.Replace(line, []byte(a.Mode), []byte(a.Separator), a.N)); e != nil {
					return e
				}
			}

			if err == io.EOF {
				return nil
			}

			if err != nil {
				return err
			}
		}
	case "context":
		return a.contextGrep(f)
	}

	var drop [256]bool
	for _, b := range []byte(a.Mode) {
		drop[b] = true
	}

	var lines, words, size uint64

	inWord := false

	buf := make([]byte, 64<<10)
	for {
		n, err := f.Read(buf)
		if a.Sink == "delete" {
			out := buf[:0]
			for _, b := range buf[:n] {
				if !drop[b] {
					out = append(out, b)
				}
			}

			if _, e := a.out.Write(out); e != nil {
				return e
			}
		} else {
			size += uint64(n)
			if strings.Contains(a.Mode, "l") {
				lines += uint64(bytes.Count(buf[:n], []byte{'\n'}))
			}

			if strings.Contains(a.Mode, "w") {
				for _, b := range buf[:n] {
					word := b != ' ' && (b < '\t' || b > '\r')
					if word && !inWord {
						words++
					}

					inWord = word
				}
			}
		}

		if err == io.EOF {
			break
		}

		if err != nil {
			return err
		}
	}

	if a.Sink == "delete" {
		return nil
	}

	width := 1
	if len(a.Mode) > 1 {
		width = 7
		if info, err := f.Stat(); err == nil && info.Mode().IsRegular() {
			width = len(strconv.FormatInt(info.Size(), 10))
		}
	}

	var fields []string

	for i, count := range []uint64{lines, words, size} {
		if strings.IndexByte(a.Mode, "lwc"[i]) >= 0 {
			fields = append(fields, fmt.Sprintf("%*d", width, count))
		}
	}

	if a.CountName != "" {
		fields = append(fields, a.CountName)
	}

	_, err := fmt.Fprintln(a.out, strings.Join(fields, " "))

	return err
}

func (a *accumulator) contextGrep(f *os.File) error {
	in := a.reader(f)
	op := a.Ops[0]

	var recent [][]byte

	last, through, matches := 0, 0, 0

	for row := 1; a.N != 0; row++ {
		line, err := in.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return err
		}

		if len(line) == 0 {
			break
		}

		line = bytes.TrimSuffix(line, []byte{'\n'})

		match := bytes.Contains(line, []byte(op.Pattern))
		if op.Regex {
			match = a.patterns[0].match(line)
		}

		if match != op.Invert {
			a.emitted = true
			if a.Mode == "quiet" {
				return nil
			}

			matches++

			if last != 0 && row-len(recent) > last+1 && a.Mode == "context" {
				if _, e := a.out.WriteString("--\n"); e != nil {
					return e
				}
			}

			for _, prev := range recent {
				if _, e := a.out.Write(append(prev, '\n')); e != nil {
					return e
				}
			}

			recent = recent[:0]
			through = row + a.After
		}

		if row <= through {
			if _, e := a.out.Write(append(line, '\n')); e != nil {
				return e
			}

			last = row

			if matches == a.N {
				return nil
			}
		} else if a.Before > 0 {
			recent = append(recent, line)
			if len(recent) > a.Before {
				recent[0] = nil
				recent = recent[1:]
			}
		}
	}

	return nil
}
