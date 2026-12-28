package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

var projectionCases = []struct{ name, query, row string }{
	{"raw", "jq -r .user", `{"level":"INFO","user":"user1234","msg":"request"}`},
	{"select", `jq -r 'select(.level == "ERROR") | .user'`, `{"level":"ERROR","user":"user1234","msg":"request"}`},
	{"object", "jq -c '{user,level}'", `{"level":"INFO","user":"user1234","msg":"request"}`},
	{"escaped", "jq -c '{user,level}'", `{"level":"INFO","user":"a\"b\\c1234"}`},
	{"nested", "jq -r .request.actor.name", `{"request":{"actor":{"name":"abc"}}}`},
	{"mixed", "jq -c '{user,level}'", `{"ok":true,"tags":[1,2],"user":null,"level":"INFO"}`},
	{"unicode", "jq -c '{user,level}'", `{"level":"INFO","user":"🚲雪\u00df"}`},
}

func BenchmarkProjection(b *testing.B) {
	for _, tc := range projectionCases {
		b.Run(tc.name, func(b *testing.B) {
			p, err := parse(tc.query, false)
			if err != nil {
				b.Fatal(err)
			}

			in, err := os.CreateTemp(b.TempDir(), "data")
			if err != nil {
				b.Fatal(err)
			}

			defer func() { _ = in.Close() }()

			out, err := os.Create(os.DevNull)
			if err != nil {
				b.Fatal(err)
			}

			defer func() { _ = out.Close() }()

			n, err := in.WriteString(strings.Repeat(tc.row+"\n", 150000))
			if err != nil {
				b.Fatal(err)
			}

			b.SetBytes(int64(n))
			b.ReportAllocs()

			for b.Loop() {
				if _, err = in.Seek(0, 0); err != nil || p.execute(in, out) != 0 {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestProjectionReplay(t *testing.T) {
	dir := t.TempDir()

	in, err := os.CreateTemp(dir, "input")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = in.Close() }()
	// Cross several worker boundaries before encountering multiline JSON,
	// then check recovery, a giant line and the unterminated final record.
	var data, want strings.Builder
	for i := range 120000 {
		fmt.Fprintf(&data, "{\"user\":\"u%d\",\"level\":\"ok\"}\r\n", i)
		fmt.Fprintf(&want, "{\"user\":\"u%d\",\"level\":\"ok\"}\n", i)
	}

	data.WriteString("{\n\"user\":\"multiline\"}\n{bad}\n")
	data.WriteString(`{"padding":"` + strings.Repeat("x", 2<<20) + `","user":"last"}`)
	want.WriteString("{\"user\":\"multiline\",\"level\":null}\n{\"user\":\"last\",\"level\":null}\n")

	if _, err = in.WriteString(data.String()); err != nil {
		t.Fatal(err)
	}

	for _, workers := range []int{1, 4} {
		p, e := parse("jq -c '{user,level}'", false)
		if e != nil {
			t.Fatal(e)
		}

		p.Jobs = workers

		if _, e = in.Seek(0, 0); e != nil {
			t.Fatal(e)
		}

		out, e := os.CreateTemp(dir, "out")
		if e != nil {
			t.Fatal(e)
		}

		defer func() { _ = out.Close() }()

		if status := p.execute(in, out); status != 1 {
			t.Fatal(status)
		}

		got, e := os.ReadFile(out.Name())
		if e != nil || string(got) != want.String() {
			t.Fatalf("replay with %d workers: %v, got %d bytes", workers, e, len(got))
		}
	}
}

func FuzzProjection(f *testing.F) {
	for i, tc := range projectionCases {
		f.Add(uint8(i), []byte(tc.row))
	}

	f.Add(uint8(2), []byte(`{"u\u0073er":"\ud83d\udeb2","level":"a\n","other":[false,1]}`))
	f.Add(uint8(2), []byte(`{"level":null,"user":"a","user":"b"}`))
	f.Add(uint8(4), []byte(`{"request":{"actor":{"name":"abc"}},"n":01}`))
	f.Add(uint8(7), []byte(`{"user":"","level":"\t"}`))

	queries := make([]plan, 0, len(projectionCases)+1)
	for _, tc := range projectionCases {
		p, err := parse(tc.query, false)
		if err != nil {
			f.Fatal(err)
		}

		queries = append(queries, p.Stages[0])
	}

	array, err := parse("jq -c '[.level,.user]'", false)
	if err != nil {
		f.Fatal(err)
	}

	queries = append(queries, array.Stages[0])

	f.Fuzz(func(t *testing.T, k uint8, line []byte) {
		if len(line) > 65536 {
			return
		}

		p := queries[int(k)%len(queries)]

		q, ok := p.outputProjection()
		if !ok {
			t.Fatal(p.Query)
		}

		var b projectionBlock
		if !b.project(line, q) {
			return
		}

		if !json.Valid(line) {
			t.Fatalf("invalid JSON accepted: %.120q", line)
		}

		var want bytes.Buffer

		a := accumulator{plan: p, out: bufio.NewWriter(&want)}

		status, e := a.readJSON(bufio.NewReader(bytes.NewReader(line)))
		if e != nil || status != 0 || a.out.Flush() != nil || !bytes.Equal(want.Bytes(), b.out) {
			t.Fatalf("%s input %.100q got %.100q want %.100q (%v)", p.Query, line, b.out, want.Bytes(), e)
		}
	})
}

func TestProjectionProgram(t *testing.T) {
	exe := compile(t, "jq -c '{user,level}'")

	input, err := os.CreateTemp(t.TempDir(), "events")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = input.Close() }()

	line := `{"level":"雪","user":"a\"b\\c","n":56}` + "\n"
	if _, err = input.WriteString(strings.Repeat(line, 50000)); err != nil {
		t.Fatal(err)
	}

	if _, err = input.Seek(0, 0); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Stdin = input

	got, err := cmd.Output()
	if err != nil || string(got) != strings.Repeat(`{"user":"a\"b\\c","level":"雪"}`+"\n", 50000) {
		t.Fatalf("standalone projection: %v, %.100q", err, got)
	}
}

func TestProjectionBOM(t *testing.T) {
	p, err := parse("jq -r .user", false)
	if err != nil {
		t.Fatal(err)
	}

	file, err := os.CreateTemp(t.TempDir(), "bom")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()
	// Each line is 16 bytes so the second block starts exactly at a BOM.
	line := "{\"user\":\"abcd\"}\n"
	if _, err = file.WriteString(strings.Repeat(line, 65536) + "\ufeff" + line); err != nil {
		t.Fatal(err)
	}

	if _, err = file.Seek(0, 0); err != nil {
		t.Fatal(err)
	}

	out, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = out.Close() }()

	if code := p.execute(file, out); code != 1 {
		t.Fatalf("unexpected BOM was accepted: %d", code)
	}
}
