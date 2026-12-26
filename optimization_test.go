package main

import (
	"bufio"
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestMatcherEquivalence(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 73))
	cases := []string{"^0.*error", "(?i)^0.*error", "(?i)foo.*Bar.*bAz", "(?i)k", "(?i)s", "a.*a", "(?i)ab.c", "[A-Z]+", "a$", "a.*", "é", "(?i)ñ", "^", "(?i)^a.*z", "^xyz"}
	inputs := []string{"", "0 ERROR", "0error", "x0error", "fooBARbaz", "A0z", "a", "aa", "a-a", "abcd", "aa\r", "K", "ſ", "É", "ñ", "é", "xyz", "\xff"}

	for range 500 {
		line := make([]byte, rng.IntN(90))
		for i := range line {
			line[i] = byte(rng.Uint32())
		}

		inputs = append(inputs, strings.ReplaceAll(string(line), "\n", " "))
	}

	for _, pattern := range cases {
		fast := compileMatcher(pattern)

		reference := regexp.MustCompile(pattern)
		for _, line := range inputs {
			if fast.match([]byte(line)) != reference.MatchString(line) {
				t.Fatalf("%q on %q", pattern, line)
			}
		}
	}

	if compileMatcher("(?i)^0.*error").fallback != nil {
		t.Fatal("expected a literal chain")
	}
}

func TestFrequencyRuns(t *testing.T) {
	for _, kind := range []string{"repeated", "ordered", "rotated", "mixed", "shuffled"} {
		t.Run(kind, func(t *testing.T) {
			var result, want bytes.Buffer

			a := accumulator{plan: plan{Sink: "freq"}, out: bufio.NewWriterSize(&result, 37), keys: make(map[string]uint64), runs: new(frequencyRuns)}
			counts := map[string]int{}
			rng := rand.New(rand.NewPCG(42, 5))

			for i := range 2*batchRows + 31 {
				key := i

				switch kind {
				case "repeated":
					key %= 11
				case "rotated":
					key = (i + 137) % batchRows
				case "shuffled":
					key = rng.IntN(95000)
				case "mixed":
					if i > probeRows {
						key %= 47
					}
				}

				line := fmt.Sprintf("k%07d", key)

				counts[line]++
				if err := a.consume([]byte(line)); err != nil {
					t.Fatal(err)
				}
			}

			if err := a.finish(); err != nil {
				t.Fatal(err)
			}

			if err := a.out.Flush(); err != nil {
				t.Fatal(err)
			}

			keys := make([]string, 0, len(counts))
			for key := range counts {
				keys = append(keys, key)
			}

			slices.Sort(keys)

			for _, key := range keys {
				fmt.Fprintf(&want, "%7d %s\n", counts[key], key)
			}

			if !bytes.Equal(result.Bytes(), want.Bytes()) {
				t.Fatal("incorrect frequency output")
			}
		})
	}
}

func TestFrequencyFormatting(t *testing.T) {
	var out bytes.Buffer

	w := bufio.NewWriterSize(&out, 31)
	for _, v := range []uint64{0, 1, 20, 9999999, 10000000, ^uint64(0)} {
		if err := writeFrequency(w, "abc", v); err != nil {
			t.Fatal(err)
		}

		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}

		if got, want := out.String(), fmt.Sprintf("%7d abc\n", v); got != want {
			t.Fatalf("got %q want %q", got, want)
		}

		out.Reset()
	}
}

func TestInlineTransforms(t *testing.T) {
	cases := []struct{ query, data, want string }{
		{"cat | tr a-z A-Z", "a\x00z\nÀx", "A\x00Z\nÀX"},
		{"cat | cat", "no newline", "no newline"},
		{"tr A-Z a-z | wc -l", "A\nB", "1\n"},
		{"tr A-Z a-z | head -n 2", "A\nB", "a\nb"},
		{"grep -F foo | tr a-z A-Z | grep -F BAR | wc -l", "foo bar\nfoo baz\n", "1\n"},
		{`jq -r '((select(.type == "ok") | .id))'`, `{"type":"ok","id":"abc"} {"type":"err"}`, "abc\n"},
		{`jq -c '[.id,.name]'`, `{"id":"u"} {"id":12,"name":"one"} {"id":"a","name":"b\nc"}`, "[\"u\",null]\n[12,\"one\"]\n[\"a\",\"b\\nc\"]\n"},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			p, err := parse(tc.query, false)
			if err != nil || len(p.Stages) != 1 {
				t.Fatalf("plan %v: %v", p, err)
			}

			input := testFile(t, tc.data)

			output := testFile(t, "")
			if code := p.Stages[0].run(input, output); code != 0 {
				t.Fatalf("status %d", code)
			}

			data, err := os.ReadFile(output.Name())
			if err != nil || string(data) != tc.want {
				t.Fatalf("got %q want %q: %v", data, tc.want, err)
			}
		})
	}
}

func testFile(t *testing.T, data string) *os.File {
	t.Helper()

	f, err := os.CreateTemp(t.TempDir(), "stream")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = f.Close() })

	if _, err = f.WriteString(data); err != nil {
		t.Fatal(err)
	}

	if _, err = f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}

	return f
}

func TestOrderedWindows(t *testing.T) {
	padding := strings.Repeat("z", 56)
	data := strings.Repeat(padding+" x0\n"+padding+" y1\n", 50000)
	input := testFile(t, data)
	output := testFile(t, "")
	query := "cut -d' ' -f2 | head -n 65537"

	p, err := parse(query, false)
	if err != nil {
		t.Fatal(err)
	}

	a := accumulator{plan: p.Stages[0], out: bufio.NewWriter(output)}
	if err := a.readOrdered(input, 0, int64(len(data)), 3); err != nil {
		t.Fatal(err)
	}

	if err := a.out.Flush(); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(output.Name())
	if err != nil || string(got) != strings.Repeat("x0\ny1\n", 32768)+"x0\n" {
		t.Fatal("wrong prefix or order")
	}
}
