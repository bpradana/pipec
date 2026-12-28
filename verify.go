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

func verify(cmds [][]string, p pipeline, limit int) error {
	input, closeInput, err := openInputs(p.Inputs)
	if err != nil {
		return err
	}
	defer func() { _ = closeInput() }()

	dir, err := os.MkdirTemp("", "pipec-verify-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	sample, err := os.CreateTemp(dir, "input")
	if err != nil {
		return err
	}
	defer func() { _ = sample.Close() }()

	reader := bufio.NewReader(input)

	n := 0
	for n < limit {
		line, e := reader.ReadBytes('\n')
		if len(line) > 0 {
			if _, err := sample.Write(line); err != nil {
				return err
			}

			n++
		}

		if e == io.EOF {
			break
		}

		if e != nil {
			return e
		}
	}

	ref := pipeline{}

	for i, a := range cmds {
		if i == 0 && len(p.Inputs) > 0 {
			first, files := splitFiles(canonical(a))
			if len(files) > 0 && slices.Equal(files, p.Inputs) {
				a = first
				// Keep the file-operand form on both sides without letting
				// system wc read past the sampled prefix.
				if a[0] == "wc" && p.Stages[0].CountName != "" {
					p.Stages = slices.Clone(p.Stages)

					name := sample.Name()
					if p.Stages[0].CountName == "-" {
						name = "-"
					}

					p.Stages[0].CountName = name
					a = append(slices.Clone(first), name)
				}

				if a[0] == "jq" && a[1] == "-pretty" {
					a = []string{"jq", a[2]}
				}
			}
		}

		ref.Stages = append(ref.Stages, plan{Args: a, CLocale: useCLocale(a[0])})
	}

	var (
		streams  [2]*bufio.Reader
		statuses [2]int
	)

	for i, job := range []pipeline{ref, p} {
		if _, err := sample.Seek(0, 0); err != nil {
			return err
		}

		out, err := os.CreateTemp(dir, "result")
		if err != nil {
			return err
		}
		defer func() { _ = out.Close() }()

		statuses[i] = job.execute(sample, out)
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
