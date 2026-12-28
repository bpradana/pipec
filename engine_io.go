package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

func executePlan(p pipeline) int {
	input, closeInput, err := openInputs(p.Inputs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pipec:", err)
		return 1
	}

	code := p.execute(input, os.Stdout)

	if err := closeInput(); err != nil {
		fmt.Fprintln(os.Stderr, "pipec:", err)
		return 1
	}

	return code
}

func openInputs(paths []string) (*os.File, func() error, error) {
	noop := func() error { return nil }
	if len(paths) == 0 || len(paths) == 1 && paths[0] == "-" {
		return os.Stdin, noop, nil
	}

	if len(paths) == 1 {
		f, err := os.Open(paths[0])
		if err != nil {
			return nil, nil, err
		}

		return f, f.Close, nil
	}

	r, w, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}

	done := make(chan error, 1)

	go func() {
		defer func() { _ = w.Close() }()

		for _, path := range paths {
			f := os.Stdin

			if path != "-" {
				var e error

				f, e = os.Open(path)
				if e != nil {
					done <- e
					return
				}
			}

			_, e := io.Copy(w, f)
			if f != os.Stdin {
				_ = f.Close()
			}

			if e != nil {
				if errors.Is(e, syscall.EPIPE) {
					e = nil
				}

				done <- e

				return
			}
		}

		done <- nil
	}()

	return r, func() error {
		_ = r.Close()

		select {
		case e := <-done:
			return e
		default:
			return nil
		}
	}, nil
}

type stageStats struct {
	in, out atomic.Int64
	elapsed time.Duration
	peak    atomic.Uint64
}

func (s *stageStats) measure() func() {
	start := time.Now()
	stop := make(chan struct{})
	sample := func() {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)

		if m.Alloc > s.peak.Load() {
			s.peak.Store(m.Alloc)
		}
	}

	done := make(chan struct{})
	go func() {
		defer close(done)

		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				sample()
			case <-stop:
				sample()
				return
			}
		}
	}()

	return func() { close(stop); <-done; s.elapsed = time.Since(start) }
}

type countWriter struct {
	dest io.Writer
	rows *atomic.Int64
}

func (w countWriter) Write(b []byte) (int, error) {
	n, err := w.dest.Write(b)
	w.rows.Add(int64(bytes.Count(b[:n], []byte{'\n'})))

	return n, err
}

func (p pipeline) execute(input, output *os.File) int {
	if p.Jobs > 0 {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(p.Jobs))
	}

	if p.Memory > 0 {
		defer debug.SetMemoryLimit(debug.SetMemoryLimit(p.Memory))
	}

	for i := range p.Stages {
		p.Stages[i].maxKeys = p.MaxKeys
	}

	if !p.Stats && len(p.Stages) == 2 {
		// A compact field followed by raw identity is equivalent to a
		// direct raw projection on flat string objects. Keep both stages
		// intact for streams, escaped values and normal error recovery.
		first, last := p.Stages[0], p.Stages[1]
		if first.JSON && !first.Raw && !first.Pretty && first.Sink == "" && len(first.Ops) == 0 &&
			projection().MatchString(first.Query) && last.JSON && last.Raw && last.Query == "." &&
			last.Sink == "count" && len(last.Ops) == 0 {
			first.Raw = true
			first.Sink = "count"
			a := accumulator{plan: first}

			ok, err := a.reduceJSONFile(input)
			if err == nil && ok {
				_, err = fmt.Fprintln(output, a.count)
			}

			if err != nil {
				fmt.Fprintln(os.Stderr, "pipec:", err)
				return 1
			}

			if ok {
				return 0
			}
		}
	}

	if !p.Stats && len(p.Stages) == 1 && len(p.Stages[0].Args) == 0 {
		return p.Stages[0].run(input, output)
	}

	if !p.Stats {
		return p.supervise(p.Stages, input, output)
	}

	start := time.Now()

	for i := range p.Stages {
		p.Stages[i].stats = new(stageStats)
	}
	// Observe the input stream without consuming it twice.
	r, w, err := os.Pipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = r.Close() }()

	copyErr := make(chan error, 1)

	go func() {
		_, err := io.Copy(countWriter{w, &p.Stages[0].stats.in}, input)
		copyErr <- err

		_ = w.Close()
	}()

	code := p.supervise(p.Stages, r, output)
	if code == 130 || code == 143 {
		return code
	}

	select {
	case err := <-copyErr:
		if err != nil && !errors.Is(err, syscall.EPIPE) {
			fmt.Fprintln(os.Stderr, "pipec:", err)

			code = 1
		}
	default:
	}

	fmt.Fprintln(os.Stderr, "STAGE  RUNS AS   ROWS IN  ROWS OUT   TIME      PEAK GO HEAP   WHAT")

	var peak uint64

	for i, s := range p.Stages {
		kind := "native"
		if s.Args != nil {
			kind = "external"
		}

		m := s.stats

		rows := m.in.Load()
		if i > 0 {
			rows = p.Stages[i-1].stats.out.Load()
		}

		peak = max(peak, m.peak.Load())
		fmt.Fprintf(os.Stderr, "%5d  %-8s %8d %9d %9s %8d KiB   %s\n", i+1, kind, rows, m.out.Load(), m.elapsed.Round(time.Microsecond), m.peak.Load()/1024, strings.Join(s.Labels, " + "))
	}

	fmt.Fprintf(os.Stderr, "Total %s, sampled process heap peak %d KiB\n", time.Since(start).Round(time.Microsecond), peak/1024)

	return code
}
