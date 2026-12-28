package main

import (
	"strings"
	"testing"
)

func TestOperators(t *testing.T) {
	for _, tc := range []struct {
		query, input, want string
		status             int
	}{
		{"cut -d' ' -f2", "one two three\nsolo\n", "two\nsolo\n", 0},
		{"cut -f1,3", "a\tb\tc\n\tb\tc\nsolo\n", "a\tc\n\tc\nsolo\n", 0},
		{"grep -ic '^foo[0-9]'", "Foo1\nFOO9\nfoo\n", "2\n", 0},
		{"grep -c none", "abc\n", "0\n", 1},
		{"grep -i 'a.b'", "AXb\nabc\n", "AXb\n", 0},
		{"grep 'a+b'", "a+b\naaab\n", "a+b\n", 0},
		{"sort -rn", "9 a\n9 z\n1.2\n100000000000000000009\n-1\n", "100000000000000000009\n9 z\n9 a\n1.2\n-1\n", 0},
		{"head -n 2", "one\ntwo", "one\ntwo", 0},
		{"head", "a\n" + strings.Repeat("x\n", 11), "a\n" + strings.Repeat("x\n", 9), 0},
		{"sort -u", "b\na\nb\n", "a\nb\n", 0},
	} {
		t.Run(tc.query, func(t *testing.T) {
			if got := execute(t, compile(t, tc.query), tc.input, tc.status); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTop(t *testing.T) {
	const query = "sort | uniq -c | sort -rn | head -n 2"

	p, err := parse(query, false)
	if err != nil || len(p.Stages) != 1 || p.Stages[0].Sink != "top" {
		t.Fatalf("unfused: %v %v", p, err)
	}

	got := execute(t, compile(t, query), "z\nx\ny\nz\n", 0)
	if got != "      2 z\n      1 y\n" {
		t.Fatalf("wrong ranking: %q", got)
	}
}

func TestFullRanking(t *testing.T) {
	const query = "sort | uniq -c | sort -rn"

	p, err := parse(query, false)
	if err != nil || len(p.Stages) != 1 || !p.Stages[0].AllRanks {
		t.Fatalf("expected one full ranking stage: %v %v", p, err)
	}

	got := execute(t, compile(t, query), "z\nx\ny\nz\n", 0)
	if got != "      2 z\n      1 y\n      1 x\n" {
		t.Fatalf("wrong ranking: %q", got)
	}
}
