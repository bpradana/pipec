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
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
)

type pipeline struct {
	Records, SortInput, CatInput bool
	LocaleFallback               *pipeline
	RequireByteOrder             bool
	Stages                       []plan
	Inputs                       []string
	Stats, WarnExternal          bool
	Jobs, MaxKeys                int
	Memory                       int64
}
type plan struct {
	Before, After                               int
	SortKeys                                    []sortKey
	Separator                                   string
	scratch                                     *[][]uint32
	mapped                                      []byte
	retain                                      *ranking
	CountName, Reason                           string
	ObjectFields                                []string
	NotEqual                                    bool
	maxKeys                                     int
	failed                                      *atomic.Bool
	stats                                       *stageStats
	internal                                    bool
	Mode                                        string
	Pretty, CLocale                             bool
	ArrayFields                                 []string
	N                                           int
	CheckMatches, CountRecords, LastK, AllRanks bool
	Args, Labels                                []string
	Query, MatchKey, MatchValue, OutputKey      string
	JSON, Raw                                   bool
	Ops                                         []operation
	Sink                                        string
}
type operation struct {
	Replacement        string
	Global             bool
	Suppress           bool
	Kind, Pattern      string
	Ranges             [][2]int
	Only, Word, Number bool
	Delim              byte
	Fields             []int
	Invert, Regex      bool
}

// Native groups share the current process. A pipe at each group boundary
// preserves backpressure and allows external tools to inherit file descriptors.
func (p pipeline) supervise(stages []plan, input, output *os.File) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)

	defer signal.Stop(interrupt)

	commands := make([]*exec.Cmd, len(stages))
	for i, s := range stages {
		if len(s.Args) > 0 {
			cmd := exec.CommandContext(ctx, s.Args[0], s.Args[1:]...)
			if cmd.Err != nil {
				fmt.Fprintf(os.Stderr, "stage %d: %v\n", i+1, cmd.Err)
				return 127
			}

			if s.CLocale {
				cmd.Env = append(os.Environ(), "LC_ALL=C")
			}

			cmd.Stderr = os.Stderr
			commands[i] = cmd
		}
	}

	in, out := make([]*os.File, len(stages)), make([]*os.File, len(stages))
	in[0], out[len(out)-1] = input, output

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

	var (
		wg, children sync.WaitGroup
		failed       atomic.Bool
	)

	for i, s := range stages {
		if commands[i] != nil {
			children.Add(1)
		}

		wg.Go(func() {
			defer closeGroup(i)

			if s.stats != nil {
				defer s.stats.measure()()
			}

			s.failed = &failed
			s.internal = i+1 < len(stages)

			cmd := commands[i]
			if cmd == nil {
				status[i] = s.run(in[i], out[i])
				if status[i] != 0 {
					failed.Store(true)
				}

				return
			}

			defer children.Done()

			cmd.Stdin, cmd.Stdout = in[i], out[i]
			if s.stats != nil {
				cmd.Stdout = countWriter{out[i], &s.stats.out}
			}

			if err := cmd.Start(); err != nil {
				fmt.Fprintln(os.Stderr, err)

				failed.Store(true)

				status[i] = 126

				return
			}

			if p.WarnExternal {
				fmt.Fprintf(os.Stderr, "pipec: stage %d: external %q: %s\n", i+1, s.Args[0], s.Reason)
			}
			// Keep the output open until Wait reports the status. Downstream
			// reducers must see a failure before they see EOF.
			if i > 0 {
				_ = in[i].Close()
			}

			if err := cmd.Wait(); err != nil {
				status[i] = cmd.ProcessState.ExitCode()
				if status[i] == 1 && s.internal && s.Args[0] == "grep" {
					status[i] = 0
					return
				}

				if status[i] == 0 && (!s.internal || !errors.Is(err, syscall.EPIPE)) {
					fmt.Fprintln(os.Stderr, err)

					status[i] = 1
				}

				if status[i] < 0 {
					sig := cmd.ProcessState.Sys().(syscall.WaitStatus).Signal()
					if sig == syscall.SIGPIPE && i+1 < len(stages) {
						status[i] = 0
						return
					}

					status[i] = 128 + int(sig)
				}

				if status[i] != 0 {
					failed.Store(true)
				}
			}
		})
	}

	done := make(chan struct{})

	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case sig := <-interrupt:
		// Native workers may be blocked on stdin or sorting. Both entry
		// points exit the process on return, so only reap child processes.
		cancel()
		children.Wait()

		return 128 + int(sig.(syscall.Signal))
	case <-done:
	}

	for i := len(status) - 1; i >= 0; i-- {
		if status[i] != 0 {
			return status[i]
		}
	}

	return 0
}

type accumulator struct {
	dense            ranking
	jsonContinuation bool
	widePrefix       []byte
	wideEstimate     int
	wide             []wideKey
	packed           []uint64
	workers          int
	runs             *frequencyRuns
	plan
	out                *bufio.Writer
	count              uint64
	keys               map[string]uint64
	totals             []uint64
	limit              int
	patterns           []matcher
	buffers            [][]byte
	rows               []string
	numbers            numberHeap
	keyed              keyHeap
	last               string
	groupCount, lineNo uint64
	emitted            bool
	unterminated       bool
	byteMode           bool
}

func (s plan) run(input *os.File, output *os.File) (status int) {
	var dest io.Writer = output
	if s.stats != nil {
		dest = countWriter{output, &s.stats.out}
	}

	a := accumulator{plan: s, out: bufio.NewWriterSize(dest, 128<<10)}

	internalClose := func(err error) bool {
		return s.internal && errors.Is(err, syscall.EPIPE)
	}

	defer func() {
		if err := a.out.Flush(); err != nil && !internalClose(err) && status == 0 {
			fmt.Fprintln(os.Stderr, err)

			status = 1
		}
	}()

	if s.Sink == "head" && s.N == 0 {
		return 0
	}

	a.numbers.reverse = strings.Contains(s.Mode, "r") != s.LastK

	a.byteMode = !s.JSON
	for _, op := range s.Ops {
		if op.Kind != "tr" {
			a.byteMode = false
			break
		}
	}

	if a.byteMode && s.Sink == "" {
		if err := copyTranslated(input, dest, s.Ops); err != nil && !internalClose(err) {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}

		return 0
	}

	a.patterns = make([]matcher, len(s.Ops))

	a.buffers = make([][]byte, len(s.Ops))
	for i, op := range s.Ops {
		if op.Regex {
			if op.Only || op.Word {
				re := regexp.MustCompile(op.Pattern)
				re.Longest()

				a.patterns[i] = matcher{fallback: re}
				if op.Word && !op.Only && wordAlternatives().MatchString(op.Pattern) {
					a.patterns[i].alternatives = bytes.Split([]byte(op.Pattern), []byte("|"))
				}
			} else {
				a.patterns[i] = compileMatcher(op.Pattern)
			}
		}
	}

	if s.Sink == "top" || s.Sink == "freq" || s.Sink == "unique" {
		a.keys = make(map[string]uint64)

		if setting := os.Getenv("PIPEC_MAX_KEYS"); s.maxKeys > 0 {
			a.limit = s.maxKeys
		} else if setting != "" {
			n, err := strconv.Atoi(setting)
			if err != nil || n < 1 {
				fmt.Fprintln(os.Stderr, "PIPEC_MAX_KEYS must be positive")
				return 1
			}

			a.limit = n
		}
	}

	if (s.Sink == "freq" || s.Sink == "unique") && a.limit == 0 {
		a.runs = new(frequencyRuns)
	}

	var err error

	if s.Sink == "wc" || s.Sink == "gzip" || s.Sink == "context" || s.Sink == "delete" {
		err = a.stream(input)
	} else if done, e := a.denseTop(input); done || e != nil {
		err = e
	} else if s.JSON {
		var handled bool

		handled, err = a.reduceJSONFile(input)
		if !handled && err == nil {
			handled, err = a.projectFile(input)
		}

		if !handled && err == nil {
			if st, e := input.Stat(); e == nil && st.Mode().IsRegular() && st.Size() > 1<<20 && s.Sink != "head" {
				a.workers = min(8, runtime.GOMAXPROCS(0))
			}

			status, err = a.readJSON(a.reader(input))
		}
	} else {
		err = a.readFile(input)
	}

	if errors.Is(err, errDone) {
		err = nil
	}

	if err == nil && (s.failed == nil || !s.failed.Load()) {
		err = a.finish()
	}

	if internalClose(err) {
		return status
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
		var partial bool

		for {
			if _, err := in.Peek(1); err != nil {
				if err == io.EOF {
					if partial && a.CountRecords {
						a.count++
					}

					return nil
				}

				return err
			}

			block, _ := in.Peek(in.Buffered())
			partial = block[len(block)-1] != '\n'
			a.count += uint64(bytes.Count(block, []byte{'\n'}))
			_, _ = in.Discard(len(block))
		}
	}

	if a.Sink == "count" && len(a.Ops) == 1 {
		op := a.Ops[0]
		if op.Kind == "grep" && !op.Regex && !op.Word && !op.Only && !op.Number {
			return a.countLiteral(in, op)
		}
	}

	if len(a.Ops) > 1 {
		if err := a.prioritizeFilters(in); err != nil {
			if err == io.EOF {
				return nil
			}

			return err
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

		a.unterminated = err == io.EOF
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

var errWide = errors.New("unsupported packed key")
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
	for i := range a.Ops {
		op := &a.Ops[i]
		if op.Kind == "sed" || op.Kind == "delete" {
			if op.Kind == "sed" {
				if bytes.Contains(line, []byte(op.Pattern)) {
					n := 1
					if op.Global {
						n = -1
					}

					line = bytes.Replace(line, []byte(op.Pattern), []byte(op.Replacement), n)
				}
			} else {
				buf := a.buffers[i][:0]

				for _, b := range line {
					if strings.IndexByte(op.Pattern, b) < 0 {
						buf = append(buf, b)
					}
				}

				a.buffers[i] = buf
				line = buf
			}

			if a.unterminated && len(line) == 0 {
				a.unterminated = false
				return nil
			}

			continue
		}

		if op.Kind == "tr" {
			// JSON projections can borrow parser storage. Translate a private copy.
			if a.JSON {
				a.buffers[i] = append(a.buffers[i][:0], line...)
				line = a.buffers[i]
			}

			translate(line, op.Delim)

			continue
		}

		a.unterminated = false

		if op.Kind == "awk" {
			line = awkField(line, op.Fields[0])
			continue
		}

		if op.Kind == "chars" {
			buf := a.buffers[i][:0]

			for j, c := range line {
				for _, r := range op.Ranges {
					if j+1 >= r[0] && j+1 <= r[1] {
						buf = append(buf, c)
						break
					}
				}
			}

			a.buffers[i] = buf
			line = buf

			continue
		}

		if op.Kind == "cut" {
			if op.Suppress && bytes.IndexByte(line, op.Delim) < 0 {
				return nil
			}

			if len(op.Ranges) > 0 {
				if bytes.IndexByte(line, op.Delim) >= 0 {
					a.buffers[i] = rangeFields(line, *op, a.buffers[i][:0])
					line = a.buffers[i]
				}
			} else if len(op.Fields) == 1 {
				line = field(line, op.Delim, op.Fields[0])
			} else {
				// Do not retain views into the input buffer or alias the next projection.
				if bytes.IndexByte(line, op.Delim) < 0 {
					continue
				}

				a.buffers[i] = fields(line, *op, a.buffers[i][:0])
				line = a.buffers[i]
			}

			continue
		}

		var (
			match bool
			hits  [][2]int
		)

		if op.Word && len(a.patterns[i].alternatives) > 0 {
			for _, needle := range a.patterns[i].alternatives {
				if containsWord(line, needle) {
					match = true
					break
				}
			}
		} else if op.Word && !op.Only {
			re := a.patterns[i].fallback

			prefix, complete := re.LiteralPrefix()
			if complete {
				match = containsWord(line, []byte(prefix))
			} else {
				match = len(wordMatches(re, line, true)) > 0
			}
		} else if op.Only {
			hits = wordMatches(a.patterns[i].fallback, line, op.Word)
			match = len(hits) > 0
		} else if op.Regex {
			match = a.patterns[i].match(line)
		} else {
			match = containsLiteral(line, []byte(op.Pattern))
		}

		if op.Number {
			a.lineNo++
		}

		if match == op.Invert {
			return nil
		}

		if op.Only {
			a.emitted = true

			if !op.Invert {
				for _, hit := range hits {
					if hit[0] != hit[1] {
						if op.Number {
							if _, err := fmt.Fprintf(a.out, "%d:", a.lineNo); err != nil {
								return err
							}
						}

						if _, err := fmt.Fprintf(a.out, "%s\n", line[hit[0]:hit[1]]); err != nil {
							return err
						}
					}
				}
			}

			return nil
		}

		if op.Number {
			if _, err := fmt.Fprintf(a.out, "%d:", a.lineNo); err != nil {
				return err
			}
		}
	}

	a.emitted = true
	if a.wide != nil {
		return a.addWide(line)
	}

	switch a.Sink {
	case "numeric", "numericTop", "lexTop":
		a.addNumber(line)
	case "keysort", "keyTop":
		a.addKeyed(line)
	case "sort":
		a.rows = append(a.rows, string(line))
	case "tail":
		if a.N == 0 {
			return nil
		}

		if len(a.rows) < a.N {
			a.rows = append(a.rows, string(line))
		} else {
			a.rows[a.count%uint64(a.N)] = string(line)
		}

		a.count++
	case "uniq":
		if a.groupCount == 0 || a.last != string(line) {
			if err := a.writeGroup(); err != nil {
				return err
			}

			a.last = string(line)
			a.groupCount = 0
		}

		a.groupCount++
	case "count":
		if !a.unterminated || a.CountRecords {
			a.count++
		}
	case "top", "freq", "unique":
		if a.runs != nil {
			a.addFrequency(line)
			return nil
		}

		return a.incrementKey(line)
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

// Publish complete records before refilling the input buffer on a live stream.
type flushReader struct {
	io.Reader
	out *bufio.Writer
}

func (r flushReader) Read(p []byte) (int, error) {
	if r.out.Buffered() > 0 {
		if err := r.out.Flush(); err != nil {
			return 0, err
		}
	}

	return r.Reader.Read(p)
}

func (a *accumulator) reader(input io.Reader) *bufio.Reader {
	return bufio.NewReaderSize(flushReader{input, a.out}, 256<<10)
}

func (a *accumulator) incrementKey(line []byte) error {
	// Repeated keys borrow the input bytes and update an existing counter.
	if id := a.keys[string(line)]; id != 0 {
		a.totals[id-1]++
		return nil
	}

	if a.limit > 0 && len(a.keys) >= a.limit {
		return errors.New("distinct key limit exceeded")
	}

	a.totals = append(a.totals, 1)
	a.keys[string(line)] = uint64(len(a.totals))

	return nil
}
