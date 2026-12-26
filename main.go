package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
)

const usage = `pipec runs fused Unix pipelines directly.

Usage
  pipec [run] [--external] PIPELINE
  pipec build [--external] -o FILE PIPELINE
  pipec explain [--external] PIPELINE
  pipec emit [--external] PIPELINE
  pipec version

Read stdin and write stdout. Quote the entire pipeline.
  pipec 'grep -F ERROR | wc -l' < app.log
  pipec build -o users "jq -r '.user' | sort | uniq -c"
  pipec explain --external 'curl -fsS https://example.org | wc -l'

Only build requires the Go toolchain.
--external permits executing programs from PATH. Use trusted pipelines only.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		var status exitStatus
		if errors.As(err, &status) {
			os.Exit(int(status))
		}

		fmt.Fprintln(os.Stderr, "pipec:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing pipeline\n%s", usage)
	}

	action := "run"

	switch args[0] {
	case "help", "--help", "-h":
		fmt.Print(usage)
		return nil
	case "version", "--version":
		version := "dev"
		if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
			version = bi.Main.Version
		}

		fmt.Println("pipec", version, runtime.Version())

		return nil
	case "run", "build", "emit", "explain":
		action, args = args[0], args[1:]
	}

	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	external := flags.Bool("external", false, "permit external commands")

	var output string
	if action == "build" {
		flags.StringVar(&output, "o", "", "executable path")
	}

	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Print(usage)
			return nil
		}

		return err
	}

	if flags.NArg() != 1 {
		return fmt.Errorf("expected one quoted pipeline, see pipec help")
	}

	if action == "build" && output == "" {
		return fmt.Errorf("build requires -o FILE")
	}

	p, err := parse(flags.Arg(0), *external)
	if err != nil {
		return err
	}

	if action == "explain" {
		explain(p)
		return nil
	}

	return executePipeline(action, p, output)
}

func explain(p pipeline) {
	for i, s := range p.Stages {
		kind := "native"
		if s.Args != nil {
			kind = "external"
		}

		fmt.Printf("%2d  %-8s  %s\n", i+1, kind, strings.Join(s.Labels, " -> "))
	}

	fmt.Printf("%d internal pipe(s)\n", len(p.Stages)-1)
}

func executePipeline(action string, p pipeline, output string) error {
	if action == "run" {
		if status := executePlan(p); status != 0 {
			return exitStatus(status)
		}

		return nil
	}

	code, err := generate(p)
	if err != nil {
		return err
	}

	if action == "emit" {
		_, err = os.Stdout.Write(code)
		return err
	}

	return build(code, output)
}

type exitStatus int

func (s exitStatus) Error() string { return fmt.Sprintf("exit status %d", s) }
