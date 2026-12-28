package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestRadixSort(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 19))

	for _, mask := range []uint64{0, 0xff, 0xff00ff00, 1 << 63, ^uint64(0)} {
		keys := make([]uint64, 10000)
		for i := range keys {
			keys[i] = (rng.Uint64() & mask) ^ 0x81000000
		}

		want := slices.Clone(keys)
		slices.Sort(want)

		if !slices.Equal(radixSort(keys), want) {
			t.Errorf("incorrect order for mask %x", mask)
		}
	}
}

func TestPackedKeyFallback(t *testing.T) {
	for _, s := range []string{"", "-0", "00001", "+1", " 2", "-03", "2.00", "1e4", "6 abc", "9223372036854775808", "-9223372036854775809"} {
		if _, ok := packedKey([]byte(s), true); ok {
			t.Errorf("accepted %q", s)
		}
	}

	for _, s := range []string{"123456789", "a\x00", "\x00b"} {
		if _, ok := packedKey([]byte(s), false); ok {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestPackedFile(t *testing.T) {
	rng := rand.New(rand.NewPCG(77, 88))

	var shuffled strings.Builder
	for _, i := range rng.Perm(60000) {
		fmt.Fprintln(&shuffled, i-30000)
	}

	const prefix = "skip this record\n"

	for _, tc := range []struct {
		query, tail string
		packed      bool
	}{
		{"sort -u", "\na\naa\na\nabcdefgh\n\xff", true},
		{"sort | uniq -c", "\na\naa\na\nabcdefgh\n\xff", true},
		{"sort -n", "0\n-9223372036854775808\n9223372036854775807\n-7", true},
		{"sort -rn", "0\n-9223372036854775808\n9223372036854775807\n-7", true},
		{"sort -rn", "0004\n2.50\n-0\n999999999999999999999999", false},
		{"sort -u", "a\x00b\n", false},
		{"sort -r", "1234567890123456\n1234567890123456\n\nabc", false},
		{"sort | uniq -c", "123456789\n123456789\n1234567891234567", false},
		{"sort -u", "12345678901234567\n", false},
		{"sort | uniq -c", strings.Repeat("z", 300000), false},
		{"grep -F 77 | sort -u", "a", false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			p, err := parse(tc.query, false)
			if err != nil {
				t.Fatal(err)
			}

			data := shuffled.String() + tc.tail

			f, err := os.CreateTemp(t.TempDir(), "input")
			if err != nil {
				t.Fatal(err)
			}

			defer func() { _ = f.Close() }()

			if _, err := f.WriteString(prefix + data); err != nil {
				t.Fatal(err)
			}

			if _, err := f.Seek(int64(len(prefix)), io.SeekStart); err != nil {
				t.Fatal(err)
			}

			makeAccumulator := func(dst *bytes.Buffer) *accumulator {
				a := &accumulator{plan: p.Stages[0], out: bufio.NewWriterSize(dst, 67), keys: map[string]uint64{}}
				a.numbers.reverse = strings.Contains(a.Mode, "r")

				return a
			}

			var got, want bytes.Buffer

			fast, reference := makeAccumulator(&got), makeAccumulator(&want)
			if err := fast.readFile(f); err != nil {
				t.Fatal(err)
			}

			if (fast.packed != nil) != tc.packed {
				t.Fatalf("expected packed=%v", tc.packed)
			}

			if pos, e := f.Seek(0, io.SeekCurrent); e != nil || pos != int64(len(prefix)+len(data)) {
				t.Fatalf("offset %d, %v", pos, e)
			}

			if err := reference.readText(bufio.NewReader(strings.NewReader(data))); err != nil {
				t.Fatal(err)
			}

			for _, a := range []*accumulator{fast, reference} {
				if err := a.finish(); err != nil {
					t.Fatal(err)
				}

				if err := a.out.Flush(); err != nil {
					t.Fatal(err)
				}
			}

			if !bytes.Equal(got.Bytes(), want.Bytes()) {
				t.Fatalf("output differs, lengths %d and %d", got.Len(), want.Len())
			}
		})
	}
}

func TestPackedDuplicateProbe(t *testing.T) {
	input := strings.Repeat("a\nb\n", probeRows)

	keys, err := readPacked(strings.NewReader(input), 0, int64(len(input)), false)
	if err != nil || keys != nil {
		t.Fatalf("expected hash aggregation, got %d packed keys and error %v", len(keys), err)
	}
}

func BenchmarkShuffledSort(b *testing.B) {
	for _, tc := range []struct {
		name, query string
		rows        int
	}{
		{"unique", "sort -u", 2000000},
		{"long", "sort | uniq -c", 1000000},
		{"frequency", "sort | uniq -c", 2000000},
		{"numeric", "sort -rn", 1000000},
	} {
		b.Run(tc.name, func(b *testing.B) {
			p, err := parse(tc.query, false)
			if err != nil {
				b.Fatal(err)
			}

			input, err := os.CreateTemp(b.TempDir(), "input")
			if err != nil {
				b.Fatal(err)
			}

			defer func() { _ = input.Close() }()

			w := bufio.NewWriter(input)

			for _, i := range rand.New(rand.NewPCG(73, 1)).Perm(tc.rows) {
				if tc.name == "long" {
					i += 100000000
				}

				if _, err := fmt.Fprintln(w, i); err != nil {
					b.Fatal(err)
				}
			}

			if err := w.Flush(); err != nil {
				b.Fatal(err)
			}

			out, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
			if err != nil {
				b.Fatal(err)
			}

			defer func() { _ = out.Close() }()

			b.Setenv("PIPEC_MAX_KEYS", "")
			b.ReportAllocs()

			for b.Loop() {
				if _, err := input.Seek(0, io.SeekStart); err != nil {
					b.Fatal(err)
				}

				if code := p.execute(input, out); code != 0 {
					b.Fatal(code)
				}
			}
		})
	}
}

func TestParallelRadix(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 7))

	for _, mask := range []uint64{0, 1, 0xff0000, 0xffffffffffffffff} {
		keys := make([]uint64, 10003)
		for i := range keys {
			keys[i] = rng.Uint64() & mask
		}

		want := slices.Clone(keys)
		slices.Sort(want)

		if !slices.Equal(parallelRadix(keys, 6), want) {
			t.Fatalf("mask %x", mask)
		}
	}
}

func TestWideSharedPrefix(t *testing.T) {
	prefix := "log/request/2026/"

	var out bytes.Buffer

	a := accumulator{plan: plan{Sink: "freq"}, wide: make([]wideKey, 0, 4), out: bufio.NewWriter(&out)}
	for _, suffix := range []string{"1234567890abcdef", "", "a", "a"} {
		if err := a.addWide([]byte(prefix + suffix)); err != nil {
			t.Fatal(err)
		}
	}

	for _, bad := range []string{"log", "other/", "log/request/2027/foo", prefix + "0123456789abcdefg", prefix + "\x00"} {
		if a.addWide([]byte(bad)) != errWide {
			t.Fatalf("accepted %q", bad)
		}
	}

	if e := a.writeWide(); e != nil {
		t.Fatal(e)
	}

	if e := a.out.Flush(); e != nil {
		t.Fatal(e)
	}

	want := "      1 " + prefix + "\n      1 " + prefix + "1234567890abcdef\n      2 " + prefix + "a\n"
	if out.String() != want {
		t.Fatalf("got %q", out.String())
	}
}
