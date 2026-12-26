package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"flag"
	"fmt"
	"go/format"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"text/template"
)

//go:embed program.tmpl
var program string

//go:embed supervisor.tmpl
var supervisor string

//go:embed go.mod
var mod []byte

//go:embed go.sum
var sum []byte

const usage = `pipec compiles literal Unix pipelines into Go executables.

Usage
  pipec run [--external] PIPELINE
  pipec build [--external] -o FILE PIPELINE
  pipec explain [--external] PIPELINE
  pipec emit [--external] PIPELINE
  pipec version

Read stdin and write stdout. Quote the entire pipeline.
  pipec run 'grep -F ERROR | wc -l' < app.log
  pipec build -o users "jq -r '.user' | sort | uniq -c"
  pipec explain --external 'curl -fsS https://example.org | wc -l'

run caches executables in the user cache directory.
--external permits executing programs from PATH. Use trusted pipelines only.
`

func generate(p pipeline) ([]byte, error) {
	t, err := template.New("program").Parse(program)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err = t.Execute(&buf, p); err != nil {
		return nil, err
	}
	src := buf.String()
	if p.External || len(p.Stages) > 1 {
		src += supervisor
	}
	return format.Source([]byte(src))
}

func build(code []byte, output string) error {
	out, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	if info, err := os.Stat(out); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular output file: %s", out)
	}
	dir, err := os.MkdirTemp("", "pipec-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for name, data := range map[string][]byte{"main.go": code, "go.mod": mod, "go.sum": sum} {
		if err = os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			return err
		}
	}
	cmd := exec.Command("go", "build", "-trimpath", "-mod=readonly", "-o", out, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GO111MODULE=on")
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func cached(code []byte) (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "pipec")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return "", fmt.Errorf("expected private cache directory owned by current user: %s", dir)
	}
	h := sha256.New()
	env := exec.Command("go", "env", "-json", "GOVERSION", "GOOS", "GOARCH", "GOAMD64", "GOARM64", "GOFLAGS", "GOEXPERIMENT", "CGO_ENABLED")
	env.Env = append(os.Environ(), "GOWORK=off", "GO111MODULE=off")
	config, err := env.Output()
	if err != nil {
		return "", fmt.Errorf("read Go toolchain configuration: %w", err)
	}
	h.Write(config)
	for _, data := range [][]byte{code, mod, sum} {
		h.Write(data)
	}
	path := filepath.Join(dir, fmt.Sprintf("%x", h.Sum(nil)))
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0100 != 0 {
		return path, nil
	}
	tmp, err := os.MkdirTemp(dir, "build-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	exe := filepath.Join(tmp, "run")
	if err = build(code, exe); err != nil {
		return "", err
	}
	return path, os.Rename(exe, path)
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing command\n%s", usage)
	}
	action := args[0]
	switch action {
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
	default:
		return fmt.Errorf("unknown command %q, see pipec help", action)
	}
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	external := flags.Bool("external", false, "permit external commands")
	var output string
	if action == "build" {
		flags.StringVar(&output, "o", "", "executable path")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			fmt.Print(usage)
			return nil
		}
		return err
	}
	if flags.NArg() != 1 || action == "build" && output == "" {
		return fmt.Errorf("expected one quoted pipeline and -o FILE for build, see pipec help")
	}
	p, err := parse(flags.Arg(0), *external)
	if err != nil {
		return err
	}
	if action == "explain" {
		for i, s := range p.Stages {
			kind := "native"
			if s.Args != nil {
				kind = "external"
			}
			fmt.Printf("%2d  %-8s  %s\n", i+1, kind, strings.Join(s.Labels, " -> "))
		}
		fmt.Printf("%d internal pipe(s)\n", len(p.Stages)-1)
		return nil
	}
	code, err := generate(p)
	if err != nil {
		return err
	}
	switch action {
	case "emit":
		_, err = os.Stdout.Write(code)
		return err
	case "build":
		return build(code, output)
	default:
		path, err := cached(code)
		if err != nil {
			return err
		}
		return syscall.Exec(path, []string{path}, os.Environ())
	}
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pipec:", err)
		os.Exit(1)
	}
}
