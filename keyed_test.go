package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkKeySort(b *testing.B) {
	in, err := os.CreateTemp(b.TempDir(), "rows")
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = in.Close() }()

	w := bufio.NewWriter(in)
	for i := range 1000000 {
		_, _ = fmt.Fprintf(w, "%09d INFO user%d api request GET /items/%d status=200\n", i, (i*7919)%4096, i%1000)
	}

	if err := w.Flush(); err != nil {
		b.Fatal(err)
	}

	out, err := os.Create(os.DevNull)
	if err != nil {
		b.Fatal(err)
	}

	defer func() { _ = out.Close() }()

	for _, tc := range []struct{ name, query string }{
		{"head", "sort -k3,3 | head -5"},
		{"full", "sort -k3,3"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			p, err := parse(tc.query, false)
			if err != nil {
				b.Fatal(err)
			}

			b.ReportAllocs()

			for b.Loop() {
				if _, err := in.Seek(0, 0); err != nil || p.execute(in, out) != 0 {
					b.Fatal("key sort failed", err)
				}
			}
		})
	}
}

func TestParallelKeySort(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data")
	// The best rows lie in different chunks. Numeric ties must use the next
	// field, then the original line, including an unterminated final row.
	data := "z,02,9\n" + strings.Repeat("m,99,7\n", 400000) + "b,2,9\na,2,8\nc,-1,2"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	p, err := parse("sort -t, -k2,2n -k3,3nr | head -3", false)
	if err != nil || len(p.Stages) != 1 || p.Stages[0].Sink != "keyTop" {
		t.Fatalf("expected one bounded sort: %v, %v", p, err)
	}

	exe := compile(t, "sort -t, -k2,2n -k3,3nr | head -3")
	t.Setenv("GOMAXPROCS", "4")

	in, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = in.Close() }()

	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Stdin = in

	got, err := cmd.Output()
	if err != nil || string(got) != "c,-1,2\nb,2,9\nz,02,9\n" {
		t.Fatalf("got %q: %v", got, err)
	}
}
