package main

import (
	"bytes"
	"embed"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"text/template"
)

//go:embed templates/*.tmpl
var sources embed.FS

var program = template.Must(template.ParseFS(sources, "templates/*.tmpl"))

//go:embed go.mod
var mod []byte

//go:embed go.sum
var sum []byte

func generate(p pipeline) ([]byte, error) {
	var buf bytes.Buffer
	if err := program.ExecuteTemplate(&buf, "program.tmpl", p); err != nil {
		return nil, err
	}

	return format.Source(buf.Bytes())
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
