package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

func sampleFile(dir, path string, limit int) (string, int, error) {
	f := os.Stdin

	if path != "-" {
		var err error

		f, err = os.Open(path)
		if err != nil {
			return "", 0, err
		}

		defer func() { _ = f.Close() }()
	}

	out, err := os.CreateTemp(dir, "input")
	if err != nil {
		return "", 0, err
	}

	defer func() { _ = out.Close() }()

	reader := bufio.NewReader(f)

	n := 0
	for n < limit {
		line, e := reader.ReadBytes('\n')
		if len(line) > 0 {
			if _, err = out.Write(line); err != nil {
				return "", 0, err
			}

			n++
		}

		if e == io.EOF {
			break
		}

		if e != nil {
			return "", 0, e
		}
	}

	return out.Name(), n, nil
}

// Build reference stdin independently of the native multi-file reader.
func referenceInput(dir string, paths []string, records bool) (*os.File, error) {
	if len(paths) == 1 {
		return os.Open(paths[0])
	}

	out, err := os.CreateTemp(dir, "stdin")
	if err != nil {
		return nil, err
	}

	partial := false

	for _, path := range paths {
		f, e := os.Open(path)
		if e != nil {
			_ = out.Close()
			return nil, e
		}

		info, e := f.Stat()
		if e == nil && info.Size() > 0 {
			if records && partial {
				_, e = out.WriteString("\n")
			}

			if e == nil {
				_, e = io.Copy(out, f)
			}

			if e == nil && records {
				var last [1]byte

				_, e = f.ReadAt(last[:], info.Size()-1)
				partial = last[0] != '\n'
			}
		}

		_ = f.Close()
		if e != nil {
			_ = out.Close()
			return nil, e
		}
	}

	if _, err = out.Seek(0, 0); err != nil {
		_ = out.Close()
		return nil, err
	}

	return out, nil
}

func verify(cmds [][]string, p pipeline, limit int) error {
	dir, err := os.MkdirTemp("", "pipec-verify-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	paths := p.Inputs
	if len(paths) == 0 {
		paths = []string{"-"}
	}

	n := 0

	var samples []string

	for _, path := range paths {
		file, count, e := sampleFile(dir, path, limit-n)
		if e != nil {
			return e
		}

		n += count

		samples = append(samples, file)
	}

	ref := pipeline{}
	stdin := samples

	for i, a := range cmds {
		if i == 0 && len(p.Inputs) > 0 {
			_, files := splitFiles(canonical(a))
			if len(files) > 0 && slices.Equal(files, p.Inputs) && (len(files) != 1 || files[0] != "-") {
				a = append(slices.Clone(a[:len(a)-len(files)]), samples...)
				stdin = nil

				if p.Stages[0].CountName != "" {
					p.Stages = slices.Clone(p.Stages)
					p.Stages[0].CountName = samples[0]
				}
			}
		}

		ref.Stages = append(ref.Stages, plan{Args: a})
	}

	p.Inputs = samples

	sample, err := referenceInput(dir, stdin, p.Records)
	if err != nil {
		return err
	}

	defer func() { _ = sample.Close() }()

	var (
		streams  [2]*bufio.Reader
		statuses [2]int
	)

	for i, job := range []pipeline{ref, p} {
		out, err := os.CreateTemp(dir, "result")
		if err != nil {
			return err
		}
		defer func() { _ = out.Close() }()

		if i == 0 {
			statuses[i] = job.execute(sample, out)
		} else {
			statuses[i] = job.runInputs(out)
		}

		if _, err := out.Seek(0, 0); err != nil {
			return err
		}

		streams[i] = bufio.NewReader(out)
	}

	for line := 1; ; line++ {
		a, e := streams[0].ReadBytes('\n')
		b, f := streams[1].ReadBytes('\n')

		if e != nil && e != io.EOF {
			return e
		}

		if f != nil && f != io.EOF {
			return f
		}

		if !bytes.Equal(a, b) {
			fmt.Printf("%s on %d sampled lines, first difference at output line %d\nsystem  %.200q\npipec   %.200q\n", style(os.Stdout, "196", "Results differ"), n, line, a, b)
			return exitStatus(1)
		}

		if e == io.EOF && f == io.EOF {
			break
		}
	}

	if statuses[0] != statuses[1] || statuses[0] > 1 {
		return fmt.Errorf("verification of %s returned system %d and pipec %d", strings.Join(cmds[0], " "), statuses[0], statuses[1])
	}

	fmt.Printf("%s on %d sampled lines (status %d)\n", style(os.Stdout, "42", "Results match"), n, statuses[0])

	return nil
}
