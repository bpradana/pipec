package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed engine*.go
var sources embed.FS

//go:embed literal_arm64.go literal_arm64.s literal_amd64.go literal_amd64.s
var vectorFiles embed.FS

//go:embed go.mod
var mod []byte

//go:embed go.sum
var sum []byte

// Embed the validated plan in a standalone copy of the same execution engine.
// Only explicit builds and source inspection need this path.
func generate(p pipeline) ([]byte, error) {
	names, err := sources.ReadDir(".")
	if err != nil {
		return nil, err
	}

	imports := map[string]bool{}

	var body bytes.Buffer

	for _, entry := range names {
		if strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		data, err := sources.ReadFile(entry.Name())
		if err != nil {
			return nil, err
		}

		fs := token.NewFileSet()

		file, err := parser.ParseFile(fs, entry.Name(), data, parser.ImportsOnly)
		if err != nil {
			return nil, err
		}

		for _, spec := range file.Imports {
			imports[spec.Path.Value] = true
		}

		offset := fs.Position(file.Decls[len(file.Decls)-1].End()).Offset
		body.Write(data[offset:])
	}

	var src bytes.Buffer
	src.WriteString("package main\nimport (\n")

	for _, path := range slices.Sorted(maps.Keys(imports)) {
		src.WriteString(path + "\n")
	}

	src.WriteString(")\n")
	src.Write(body.Bytes())

	data, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}

	fmt.Fprintf(&src, `
func main() {
 if len(os.Args)!=1 {
  fmt.Fprintln(os.Stderr, "This saved pipeline takes no arguments. Read from stdin and write to stdout.")
  os.Exit(2)
 }
 var p pipeline
 if err:=json.Unmarshal([]byte(%q), &p);err!=nil{panic(err)}
 os.Exit(executePlan(p))
}
`, data)

	return format.Source(src.Bytes())
}

func build(code []byte, output string) error {
	out, err := filepath.Abs(output)
	if err != nil {
		return err
	}

	if info, err := os.Stat(filepath.Dir(out)); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("expected directory %s", filepath.Dir(out))
	}

	if info, err := os.Stat(out); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular output file: %s", out)
	}

	dir, err := os.MkdirTemp("", "pipec-")
	if err != nil {
		return err
	}

	defer func() { _ = os.RemoveAll(dir) }()

	files := map[string][]byte{"main.go": code, "go.mod": mod, "go.sum": sum}
	for _, name := range []string{"literal_arm64.go", "literal_arm64.s", "literal_amd64.go", "literal_amd64.s"} {
		files[name], err = vectorFiles.ReadFile(name)
		if err != nil {
			return err
		}
	}

	for name, data := range files {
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
