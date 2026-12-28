package main

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestDenseAddresses(t *testing.T) {
	for i := 0; i < 65536; i++ {
		row := fmt.Sprintf("10.7.%d.%d rest", i>>8, i&255)
		if got := addressID([]byte(row), "10.7.", ' '); got != i {
			t.Fatalf("%q got %d", row, got)
		}
	}

	for _, s := range []string{"10.9.2.3 ", "10.7.3.0", "10.7.3.00 ", "10.7.1.256 ", "10.7.256.1 ", "10.7.01.10 ", "10.7..2 ", "10.7.2.x ", "10.7.1.2\x00 rest", "10.7.1\x00.2 rest"} {
		if addressID([]byte(s), "10.7.", ' ') != -1 {
			t.Fatal(s)
		}
	}
}

func TestVectorLineStarts(t *testing.T) {
	if maskBlocks == nil {
		t.Skip("vector scan unavailable")
	}

	for _, needle := range []string{" 50", "abc", "aaa"} {
		var input strings.Builder
		for i := 0; i < 4000; i++ {
			fmt.Fprintf(&input, "10.0.%d.%d %s", i>>8, i&255, strings.Repeat("x", i%128))

			if i%3 != 0 {
				input.WriteString(needle)
			}

			input.WriteString(strings.Repeat("y", 80))

			if i%5 == 0 {
				input.WriteString(needle)
			}

			input.WriteByte('\n')
		}

		input.WriteString("10.0.1.2 " + needle + needle + "\n10.0.1.3 " + needle + "\n")
		data := []byte(input.String())

		got, want := make([]uint32, 65536), make([]uint32, 65536)
		if !maskedAddresses(data, got, "10.0.", ' ', []byte(needle)) || !scanAddresses(data, want, "10.0.", ' ', []byte(needle)) || !slices.Equal(got, want) {
			t.Fatalf("incorrect matching lines for %q", needle)
		}
	}
}

func TestDenseSelector(t *testing.T) {
	p := plan{MatchKey: "kind", MatchValue: "yes", OutputKey: "url"}
	row := func(s string) []byte { return []byte(`{"kind":"yes","url":"/item/` + s + "\"}\n") }
	data := append(row("65535"), []byte("{\"kind\":\"no\",\"url\":\"/item/0\"}\n")...)

	for _, invert := range []bool{false, true} {
		p.NotEqual = invert
		d := learnSelector(data, p)

		counts := make([]uint32, 65536)
		if d == nil || !d.scan(data, counts) || (counts[0] == 1) != invert || (counts[65535] == 1) == invert {
			t.Fatal(invert)
		}

		for _, b := range [][]byte{row("01"), row("65536"), row(""), row("-1"), row("1.5"), row("1")[:15], bytes.ReplaceAll(row("1"), []byte("yes"), []byte("yeah"))} {
			if d.scan(b, counts) {
				t.Fatalf("accepted %q", b)
			}
		}
	}
}

func TestDenseFiles(t *testing.T) {
	const suffix = " | sort | uniq -c | sort -rn"

	for _, tc := range []struct{ query, row, extra, want string }{
		{"grep ' 50' | cut -d' ' -f1", "10.1.1.1 500 501\n", "10.2.1.1 500", "10.1.1.1"},
		{"cut -d' ' -f2", "x item1\nx item2\n", "x item01\n", "item2"},
		{`jq -r 'select(.kind=="yes")|.url'`, "{\"kind\":\"yes\",\"url\":\"/api/0\"}\n", "{\"kind\":\"yes\",\"url\":\"/api/x\"}\n", "/api/0"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			f, err := os.CreateTemp(t.TempDir(), "input")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = f.Close() }()

			n := (4<<20)/len(tc.row) + 1
			if _, err = f.WriteString("skip\n" + strings.Repeat(tc.row, n)); err != nil {
				t.Fatal(err)
			}

			p, err := parse(tc.query+suffix, false)
			if err != nil {
				t.Fatal(err)
			}

			for _, extra := range []string{"", tc.extra} {
				if _, err = f.WriteString(extra); err != nil {
					t.Fatal(err)
				}

				if _, err = f.Seek(5, 0); err != nil {
					t.Fatal(err)
				}

				a := accumulator{plan: p.Stages[0]}
				for _, op := range a.Ops {
					a.patterns = append(a.patterns, compileMatcher(op.Pattern))
				}

				ok, err := a.denseTop(f)
				if err != nil || ok != (extra == "") {
					t.Fatalf("dense %v %v", ok, err)
				}

				if ok {
					slices.SortFunc(a.dense, compareRank)

					if got := a.dense[len(a.dense)-1]; got.key != tc.want || got.count != uint64(n) {
						t.Fatal(got)
					}
				} else if pos, err := f.Seek(0, 1); err != nil || pos != 5 || a.dense != nil {
					t.Fatal("fallback changed state")
				}
			}
		})
	}
}
