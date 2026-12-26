package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
)

type pipeline struct{ Stages []plan }
type plan struct {
	ArrayFields                            []string
	N                                      int
	CheckMatches                           bool
	Args, Labels                           []string
	Query, MatchKey, MatchValue, OutputKey string
	JSON, Raw                              bool
	Ops                                    []operation
	Sink                                   string
}
type operation struct {
	Kind, Pattern string
	Delim         byte
	Fields        []int
	Invert, Regex bool
}

func executePlan(p pipeline) int {
	if len(p.Stages) == 1 && len(p.Stages[0].Args) == 0 {
		return p.Stages[0].run(os.Stdin, os.Stdout)
	}

	return supervise(p.Stages)
}

// Native groups share the current process. A pipe at each group boundary
// preserves backpressure and allows external tools to inherit file descriptors.
func supervise(stages []plan) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	commands := make([]*exec.Cmd, len(stages))
	for i, s := range stages {
		if len(s.Args) > 0 {
			cmd := exec.CommandContext(ctx, s.Args[0], s.Args[1:]...)
			if cmd.Err != nil {
				fmt.Fprintf(os.Stderr, "stage %d: %v\n", i+1, cmd.Err)
				return 127
			}

			cmd.Stderr = os.Stderr
			commands[i] = cmd
		}
	}

	in, out := make([]*os.File, len(stages)), make([]*os.File, len(stages))
	in[0], out[len(out)-1] = os.Stdin, os.Stdout

	closeGroup := func(i int) {
		if i > 0 && in[i] != nil {
			_ = in[i].Close()
		}

		if i+1 < len(out) && out[i] != nil {
			_ = out[i].Close()
		}
	}
	for i := 1; i < len(stages); i++ {
		var err error

		in[i], out[i-1], err = os.Pipe()
		if err != nil {
			for j := range stages {
				closeGroup(j)
			}

			fmt.Fprintln(os.Stderr, err)

			return 1
		}
	}

	status := make([]int, len(stages))

	var wg sync.WaitGroup
	for i, s := range stages {
		wg.Go(func() {
			defer closeGroup(i)

			cmd := commands[i]
			if cmd == nil {
				status[i] = s.run(in[i], out[i])
				return
			}

			cmd.Stdin, cmd.Stdout = in[i], out[i]
			if err := cmd.Start(); err != nil {
				fmt.Fprintln(os.Stderr, err)

				status[i] = 126

				return
			}

			closeGroup(i)

			if err := cmd.Wait(); err != nil {
				status[i] = cmd.ProcessState.ExitCode()
				if status[i] < 0 {
					status[i] = 128 + int(cmd.ProcessState.Sys().(syscall.WaitStatus).Signal())
				}
			}
		})
	}

	wg.Wait()

	for i := len(status) - 1; i >= 0; i-- {
		if status[i] != 0 {
			return status[i]
		}
	}

	return 0
}

type accumulator struct {
	runs *frequencyRuns
	plan
	out          *bufio.Writer
	count        uint64
	keys         map[string]uint64
	limit        int
	patterns     []matcher
	buffers      [][]byte
	rows         []string
	emitted      bool
	unterminated bool
	byteMode     bool
}

func (s plan) run(input *os.File, output *os.File) (status int) {
	a := accumulator{plan: s, out: bufio.NewWriterSize(output, 128<<10)}

	defer func() {
		if err := a.out.Flush(); err != nil {
			fmt.Fprintln(os.Stderr, err)

			status = 1
		}
	}()

	if s.Sink == "head" && s.N == 0 {
		return 0
	}

	a.byteMode = !s.JSON
	for _, op := range s.Ops {
		if op.Kind != "tr" {
			a.byteMode = false
			break
		}
	}

	if a.byteMode && s.Sink == "" {
		return copyTranslated(input, output, s.Ops)
	}

	a.patterns = make([]matcher, len(s.Ops))

	a.buffers = make([][]byte, len(s.Ops))
	for i, op := range s.Ops {
		if op.Regex {
			a.patterns[i] = compileMatcher(op.Pattern)
		}
	}

	if s.Sink == "top" || s.Sink == "freq" || s.Sink == "unique" {
		a.keys = make(map[string]uint64)

		if setting := os.Getenv("PIPEC_MAX_KEYS"); setting != "" {
			n, err := strconv.Atoi(setting)
			if err != nil || n < 1 {
				fmt.Fprintln(os.Stderr, "PIPEC_MAX_KEYS must be positive")
				return 1
			}

			a.limit = n
		}
	}

	if s.Sink == "freq" && a.limit == 0 {
		a.runs = new(frequencyRuns)
	}

	var err error
	if s.JSON {
		status, err = a.readJSON(bufio.NewReaderSize(input, 256<<10))
	} else {
		err = a.readFile(input)
	}

	if errors.Is(err, errDone) {
		err = nil
	}

	if err == nil {
		err = a.finish()
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "pipec:", err)
		return 1
	}

	if s.CheckMatches && !a.emitted {
		return 1
	}

	return status
}

func (a *accumulator) readText(in *bufio.Reader) error {
	if a.Sink == "count" && a.byteMode {
		// ASCII translation leaves newline bytes untouched.
		buf := make([]byte, 128<<10)
		for {
			n, err := in.Read(buf)
			a.count += uint64(bytes.Count(buf[:n], []byte{'\n'}))

			if err == io.EOF {
				return nil
			}

			if err != nil {
				return err
			}
		}
	}

	var pending []byte

	for {
		line, err := in.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			pending = append(pending, line...)
			continue
		}

		if err != nil && err != io.EOF {
			return err
		}

		if len(pending) > 0 {
			line = append(pending, line...)
			pending = line[:0]
		}

		if err == io.EOF && (len(line) == 0) {
			return nil
		}

		if err == nil {
			line = line[:len(line)-1]
		}

		a.unterminated = err == io.EOF && a.byteMode && a.Sink == "head"
		if e := a.consume(line); e != nil {
			return e
		}

		if err == io.EOF {
			return nil
		}
	}
}

func field(line []byte, delim byte, n int) []byte {
	for i := 1; i < n; i++ {
		j := bytes.IndexByte(line, delim)
		if j < 0 {
			if i == 1 {
				return line
			}

			return nil
		}

		line = line[j+1:]
	}

	if j := bytes.IndexByte(line, delim); j >= 0 {
		return line[:j]
	}

	return line
}

var errDone = errors.New("head limit reached")

func fields(line []byte, op operation, buf []byte) []byte {
	selected := 0
	for n := 1; selected < len(op.Fields); n++ {
		j := bytes.IndexByte(line, op.Delim)

		part := line
		if j >= 0 {
			part = line[:j]
		}

		if n == op.Fields[selected] {
			if selected > 0 {
				buf = append(buf, op.Delim)
			}

			buf = append(buf, part...)
			selected++
		}

		if j < 0 {
			break
		}

		line = line[j+1:]
	}

	return buf
}

func (a *accumulator) consume(line []byte) error {
	for i, op := range a.Ops {
		if op.Kind == "tr" {
			// JSON projections can borrow parser storage. Translate a private copy.
			if a.JSON {
				a.buffers[i] = append(a.buffers[i][:0], line...)
				line = a.buffers[i]
			}

			translate(line, op.Delim)

			continue
		}

		if op.Kind == "cut" {
			if len(op.Fields) == 1 {
				line = field(line, op.Delim, op.Fields[0])
			} else {
				// Do not retain views into the input buffer or alias the next projection.
				if bytes.IndexByte(line, op.Delim) < 0 {
					continue
				}

				a.buffers[i] = fields(line, op, a.buffers[i][:0])
				line = a.buffers[i]
			}

			continue
		}

		var match bool
		if op.Regex {
			match = a.patterns[i].match(line)
		} else {
			match = bytes.Contains(line, []byte(op.Pattern))
		}

		if match == op.Invert {
			return nil
		}
	}

	a.emitted = true
	switch a.Sink {
	case "numeric":
		a.rows = append(a.rows, string(line))
	case "count":
		a.count++
	case "top", "freq", "unique":
		if a.runs != nil {
			a.addFrequency(line)
			return nil
		}

		if a.limit > 0 && len(a.keys) >= a.limit && a.keys[string(line)] == 0 {
			return errors.New("distinct key limit exceeded")
		}

		a.keys[string(line)]++
	default:
		if _, err := a.out.Write(line); err != nil {
			return err
		}

		if !a.unterminated {
			if err := a.out.WriteByte('\n'); err != nil {
				return err
			}
		}

		if a.Sink == "head" {
			a.count++
			if a.count >= uint64(a.N) {
				return errDone
			}
		}
	}

	return nil
}
