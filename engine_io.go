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

func byteOrder() bool {
	for _, category := range []string{"LC_COLLATE", "LC_NUMERIC"} {
		locale := os.Getenv("LC_ALL")
		if locale == "" {
			locale = os.Getenv(category)
		}

		if locale == "" {
			locale = os.Getenv("LANG")
		}

		switch strings.ToLower(locale) {
		case "", "c", "posix", "c.utf-8", "c.utf8":
		default:
			return false
		}
	}

	return true
}

func executePlan(p pipeline) int {
	if p.RequireByteOrder && !byteOrder() {
		if p.LocaleFallback == nil {
			fmt.Fprintln(os.Stderr, "pipec: sort requires caller locale, unavailable in native-only mode")
			return 1
		}

		p = *p.LocaleFallback
	}

	return p.runInputs(os.Stdout)
}

func (p pipeline) runInputs(output *os.File) int {
	if len(p.Inputs) == 0 || len(p.Inputs) == 1 && p.Inputs[0] == "-" {
		return p.execute(os.Stdin, output)
	}

	if len(p.Inputs) == 1 {
		f, err := os.Open(p.Inputs[0])
		if err != nil {
			fmt.Fprintln(os.Stderr, "pipec:", err)
			return 1
		}
		defer func() { _ = f.Close() }()

		return p.execute(f, output)
	}
	// A failed sort must never publish partially sorted data.
	if p.SortInput {
		f, err := os.CreateTemp("", "pipec-input-*")
		if err != nil {
			fmt.Fprintln(os.Stderr, "pipec:", err)
			return 1
		}
		defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()

		if !p.copyInputs(f) {
			return 1
		}

		if _, err = f.Seek(0, 0); err != nil {
			fmt.Fprintln(os.Stderr, "pipec:", err)
			return 1
		}

		return p.execute(f, output)
	}

	r, w, err := os.Pipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, "pipec:", err)
		return 1
	}

	done := make(chan bool, 1)
	go func() { done <- p.copyInputs(w); _ = w.Close() }()

	code := p.execute(r, output)
	_ = r.Close()

	select {
	case ok := <-done:
		if !ok {
			return 1
		}
	default: // An early consumer may finish while stdin is still blocked.
	}

	return code
}

func (p pipeline) copyInputs(out *os.File) bool {
	buf := make([]byte, 128<<10)
	partial, ok := false, true

	for _, path := range p.Inputs {
		f := os.Stdin

		var err error
		if path != "-" {
			f, err = os.Open(path)
		}

		if err == nil {
			first := true

			for {
				var n int

				n, err = f.Read(buf)
				if n > 0 {
					var writeErr error
					if first && partial && p.Records {
						_, writeErr = out.WriteString("\n")
					}

					if writeErr == nil {
						_, writeErr = out.Write(buf[:n])
					}

					if writeErr != nil {
						if f != os.Stdin {
							_ = f.Close()
						}

						if errors.Is(writeErr, syscall.EPIPE) {
							return ok
						}

						fmt.Fprintln(os.Stderr, "pipec:", writeErr)

						return false
					}

					first = false
					partial = buf[n-1] != '\n'
				}

				if err != nil {
					break
				}
			}

			if f != os.Stdin {
				_ = f.Close()
			}
		}

		if err != nil && err != io.EOF {
			fmt.Fprintln(os.Stderr, "pipec:", err)

			if !p.CatInput {
				return false
			}

			ok = false
		}
	}

	return ok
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
