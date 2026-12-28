package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSnapshotCLI(t *testing.T) {
	dir := t.TempDir()

	cli := filepath.Join(dir, "pipec")
	if output, err := exec.CommandContext(t.Context(), "go", "build", "-o", cli, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}

	src, dst := filepath.Join(dir, "input"), filepath.Join(dir, "snapshot")
	if err := os.WriteFile(src, []byte("one\ntwo\none"), 0600); err != nil {
		t.Fatal(err)
	}

	execute(t, cli, "", 0, "prepare", src, "-o", dst)
	execute(t, cli, "", 2, "prepare", src, "-o", dst)
	execute(t, cli, "", 2, "--prepared", dst, "printf hello")
	execute(t, cli, "", 2, "--prepared", dst, "wc -l other")

	execute(t, cli, "", 2, "session", "--input", src, "--prepared", dst)
	execute(t, cli, "wc -l other\n", 1, "session", "--input", src)

	if got := execute(t, cli, "wc -l\ngrep one | wc -l\nsort -u\n", 0, "session", "--input", src); got != "2\n2\none\ntwo\n" {
		t.Fatal(got)
	}

	const ranked = "sort | uniq -c | sort -rn"

	requests := ranked + " | head -1\n" + ranked + " | head -0\n" + ranked + "\ngrep two | " + ranked + "\n"
	if got := execute(t, cli, requests, 0, "session", "--prepared", dst); got != "      2 one\n      2 one\n      1 two\n      1 two\n" {
		t.Fatal(got)
	}

	if got := execute(t, cli, "", 1, "--prepared", dst, "grep -Fc absent"); got != "0\n" {
		t.Fatal(got)
	}

	if got := execute(t, cli, "wc -l\ngrep -F one | wc -l\ngrep -vF one | wc -l\nsort -u\n", 0, "session", "--prepared", dst); got != "2\n2\n1\none\ntwo\n" {
		t.Fatal(got)
	}
}

func TestLiteralCountBoundaries(t *testing.T) {
	for _, text := range []string{"", "\n", "no LF", "1234567890123456", strings.Repeat("0123456789", 10000) + "\na\nb", strings.Repeat("x", 32) + "\n"} {
		for _, pattern := range []string{"", "x", "no", "56", "89012", strings.Repeat("x", 30)} {
			for _, invert := range []bool{false, true} {
				var a accumulator
				if err := a.countLiteral(bufio.NewReaderSize(strings.NewReader(text), 16), operation{Pattern: pattern, Invert: invert}); err != nil {
					t.Fatal(err)
				}

				var want uint64

				for line := range strings.Lines(text) {
					if strings.Contains(strings.TrimSuffix(line, "\n"), pattern) != invert {
						want++
					}
				}

				if a.count != want {
					t.Fatalf("%.30q %q %v got %d want %d", text, pattern, invert, a.count, want)
				}
			}
		}
	}
}

func TestFileKernels(t *testing.T) {
	for _, tc := range []struct{ query, input, want string }{
		{"jq -c '.user' | jq -r '.' | wc -l", "{\"user\":\"a\"}\n{\"user\":\"c\"}\n", "2\n"},
		{"jq -c '.user' | jq -r '.' | wc -l", "{\"user\":\"a\\nb\"}\n{\"user\":\"c\"}\n", "3\n"},
		{"cut -f1 | wc -l", "a\nb", "2\n"},
		{"sort -n | wc -l", "11\n2", "2\n"},
		{"sort | wc -l", "", "0\n"},
		{"tr a-z A-Z | wc -l", "a\nb", "1\n"},
		{"grep -F x | sort -rn | wc -l", "x\ny\nx", "2\n"},
		{"jq -r '.user' | wc -l", "{\"user\":\"a\\nb\"}\n{\"user\":\"c\"}\n", "3\n"},
		{"jq -r '.user' | sort | uniq -c", "{\"user\":\"a\"}\n{}\n{\"user\":\"b\",\"user\":\"a\"}", "      2 a\n      1 null\n"},
		{"jq -r 'select(.level == \"\") | .user' | wc -l", "{\"level\":\"\"}\n{}\n{\"level\":\"INFO\"}\n", "1\n"},
		{"jq -r 'select(.level != \"INFO\") | .user' | sort -u", "{\"level\":\"INFO\",\"level\":\"WARN\",\"user\":\"a\"}\n{}\n", "a\nnull\n"},
		{"jq -r '.user' | sort | uniq -c | sort -rn | head -1", strings.Repeat("{\"user\":\"a\"}\n{\"user\":\"b\"}\n", 60000), "  60000 b\n"},
		{"sort | uniq -c | sort -nr", "a\nz\na\n\nb", "      2 a\n      1 z\n      1 b\n      1 \n"},
		{"grep ' 50' | cut -d' ' -f1 | sort | uniq -c | sort -rn | head -5", "ip 500 500\nother 200\nip 502\nzz 500", "      2 ip\n      1 zz\n"},
		{`jq -r 'select(.level=="error")|.path' | sort | uniq -c | sort -rn`, `{"level":"error","path":"foo"}
{"level":"error","path":"bar"}
{"level":"info","path":"bar"}`, "      1 foo\n      1 bar\n"},
		{"sort | head -n 3", "2\n11\n2\n4\n0", "0\n11\n2\n"},
		{"sort -r | tail -n 2", "2\n11\n4\n0", "11\n0\n"},
		{"sort -n | tail -n 3", "1\n11\n-4\n2", "1\n2\n11\n"},
		{"sort -rn | tail -n 3", "1\n11\n-4\n2", "2\n1\n-4\n"},
		{"sort -rn | head -n 3", strings.Repeat("1\n-3\n7.0\n", 300000) + "99\n8.1", "99\n8.1\n7.0\n"},
		{"jq -c '{a,b}' | wc -l", strings.Repeat("{\"a\":1}\n", 200000), "200000\n"},
		{"jq -c '[.a]' | wc -l", "{}\n{\n\"a\":2\n} {}", "3\n"},
		{"grep -F a | cut -f1 | wc -l", "a\nb\na", "2\n"},
		{"tr a-z A-Z | cut -f1 | wc -l", "a\nb\na", "3\n"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			p, err := parse(tc.query, false)
			if err != nil {
				t.Fatal(err)
			}

			dir := t.TempDir()

			src, dst := filepath.Join(dir, "in"), filepath.Join(dir, "out")
			if err = os.WriteFile(src, []byte(tc.input), 0600); err != nil {
				t.Fatal(err)
			}

			in, err := os.Open(src)
			if err != nil {
				t.Fatal(err)
			}

			defer func() { _ = in.Close() }()

			out, err := os.Create(dst)
			if err != nil {
				t.Fatal(err)
			}

			defer func() { _ = out.Close() }()

			if code := p.execute(in, out); code != 0 {
				t.Fatal(code)
			}

			data, err := os.ReadFile(dst)
			if err != nil || !bytes.Equal(data, []byte(tc.want)) {
				t.Fatalf("%q %v", data, err)
			}
		})
	}
}

// Arbitrary bytes only reach the in-process recognizer and the reference
// decoder. A false negative simply selects the streaming fallback.
func FuzzFlatFields(f *testing.F) {
	for _, seed := range []string{`{}`, `{"v":"雪🚲"}`, `{"m":"","v":"ok"}`, `{"m":"a","m":"b"}`, `{"v":"x",}`, `{"m":"\\t"}`} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		m, v, ok := flatFields(data, "m", "v")
		if !ok {
			return
		}

		var fields map[string]string
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatalf("accepted invalid object: %v", err)
		}

		for k, b := range map[string][]byte{"m": m, "v": v} {
			s, present := fields[k]
			if string(b) != s || present != (b != nil) {
				t.Fatalf("incorrect field %q", k)
			}
		}
	})
}

func TestTranslationLanes(t *testing.T) {
	for _, base := range []byte{'a', 'A'} {
		table := translation(base)

		for offset := range 8 {
			data := make([]byte, 65536+offset)
			for i := range data {
				data[i] = byte(i + offset)
			}

			translate(data, base)

			for i, b := range data {
				if b != table[byte(i+offset)] {
					t.Fatalf("offset %d byte %d", offset, i)
				}
			}
		}
	}
}

func TestSampledFilters(t *testing.T) {
	p, err := parse("grep -F abc | grep -vF noisy | grep -F rare | wc -l", false)
	if err != nil {
		t.Fatal(err)
	}

	a := accumulator{plan: p.Stages[0]}

	input := strings.Repeat("abc common\n", 4000) + "abc rare\nabc rare noisy\nabc rare"
	if err := a.readText(bufio.NewReaderSize(strings.NewReader(input), 4096)); err != nil {
		t.Fatal(err)
	}

	if a.count != 2 || a.Ops[0].Pattern != "rare" || p.Stages[0].Ops[0].Pattern != "abc" {
		t.Fatalf("count=%d first=%q original=%q", a.count, a.Ops[0].Pattern, p.Stages[0].Ops[0].Pattern)
	}
}

func TestLiteralLanes(t *testing.T) {
	for _, needle := range [][]byte{[]byte(" 50"), {0, 255, 128}, {1, 0, 1}, []byte("xxx")} {
		for n := 0; n < 65; n++ {
			for i := 0; i <= n; i++ {
				line := bytes.Repeat([]byte{1}, n)
				copy(line[i:], needle)

				if containsLiteral(line, needle) != bytes.Contains(line, needle) {
					t.Fatalf("%x %x", line, needle)
				}
			}
		}
	}
}
