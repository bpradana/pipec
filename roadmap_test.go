package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAddedForms(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "pipec")
	if out, e := exec.Command("go", "build", "-o", cli, ".").CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, out)
	}

	for _, tc := range []struct{ src, input, want string }{
		{"sort -t, -k2,2n -k1,1r", "a,10\nb,2\nc,02\nd,2", "d,2\nc,02\nb,2\na,10\n"},
		{"sort | uniq -c | sort -rn | awk '{print $2}'", "b\na\na\n", "a\nb\n"},
		{"sort | uniq -c | sort -nr | head -n 2 | wc -l", "b\na\na\nc\n", "2\n"},
		{"sort | uniq -c | sort -rn | head -1 | cut -c9- | grep -F a", "b\na\na\n", "a\n"},
		{"grep -wE '^.?'", "ab\n b\n1!\n\n!a\n", " b\n1!\n\n!a\n"},
		{"grep -wE 'a.|a'", "a.b\nabx\n", "a.b\n"},
		{"sort -t, -k2,2n -k1,1r | head -2", "a,10\nb,2\nc,02\nd,2", "d,2\nc,02\n"},
		{"sort -k2,2n | head -n 2 | awk '{print $1}'", "x 10\ny 2\nz -3", "z\ny\n"},
		{"sort -k2,2r | head -1", "z x\na x\na a", "a x\n"},
		{"sort -r -k2,2 | head -1", "z x\na x\na a", "z x\n"},
		{"sort -k2,2 | head -0 | wc -l", "x 1\ny 2", "0\n"},
		{"sort -k2,2 | head -5", "z b\na a\nmissing", "missing\na a\nz b\n"},
		{"sort -k2,2n", "x 10\ny 2\nz -3", "z -3\ny 2\nx 10\n"},
		{"awk '{print $2}'", " a\tx  c\nblank\n", "x\n\n"},
		{"cut -s -d, -f2 | wc -l", "a,b\nblank\n", "1\n"},
		{"cut -c2-3,3", "abcd\ne", "bc\n\n"},
		{"sed 's/ab/x/g'", "abab\nba", "xx\nba"},
		{"tr -d 0-9", "a123b\n2x", "ab\nx"},
		{"wc -w", "ab cd\n ef", "3\n"},
		{"wc -c", "ab cd\n ef", "9\n"},
		{"grep -C1 hit", "a\nhit\nb\nc\nd\nhit\ne", "a\nhit\nb\n--\nd\nhit\ne\n"},
		{"grep -m 1 hit", "hit\nhit\n", "hit\n"},
		{"grep -q hit", "yes hit\n", ""},
		{"jq -c '{b,a}'", `{"a":"y","b":1} {"a":"x\ny","b":2}`, "{\"b\":1,\"a\":\"y\"}\n{\"b\":2,\"a\":\"x\\ny\"}\n"},
	} {
		if got := execute(t, cli, tc.input, 0, "--native-only", tc.src); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.src, got, tc.want)
		}
	}

	ranking := "sort | uniq -c | sort -rn"
	if got := execute(t, cli, "a\na\nb\n", 1, "--native-only", ranking+" | head -1 | grep -F missing"); got != "" {
		t.Fatalf("unexpected grep output %q", got)
	}

	if got := execute(t, cli, "a\na\nb\n", 0, ranking+" | awk '{print $2, $1}'"); got != "a 2\nb 1\n" {
		t.Fatalf("external stage after ranking: %q", got)
	}

	t.Run("fallback locale", func(t *testing.T) {
		locale := "C.UTF-8"
		if runtime.GOOS == "darwin" {
			locale = "en_US.UTF-8"
		}

		t.Setenv("LC_ALL", locale)

		if got := execute(t, cli, "café\n", 0, "sed", "s/./X/g"); got != "XXXX\n" {
			t.Fatalf("sed: %q", got)
		}

		if got := execute(t, cli, "x\n", 0, "awk", `{print ENVIRON["LC_ALL"]}`); got != locale+"\n" {
			t.Fatalf("awk: %q", got)
		}

		if got := execute(t, cli, "café\n", 0, "verify", "sed", "s/./X/g"); !strings.Contains(got, "Results match") {
			t.Fatal(got)
		}
	})

	var buf bytes.Buffer

	z := gzip.NewWriter(&buf)
	if _, e := z.Write([]byte("a\nb\n")); e != nil {
		t.Fatal(e)
	}

	if e := z.Close(); e != nil {
		t.Fatal(e)
	}

	if got := execute(t, cli, buf.String(), 0, "--gzip", "wc -l"); got != "2\n" {
		t.Fatal(got)
	}

	name := filepath.Join(t.TempDir(), "two words")
	if err := os.WriteFile(name, []byte("hi\nthere"), 0600); err != nil {
		t.Fatal(err)
	}

	if got := execute(t, cli, "", 0, "--native-only", "wc", "-l", name); got != "1 "+name+"\n" {
		t.Fatal(got)
	}

	if got := execute(t, cli, "", 0, "verify", "--lines", "1", "wc", "-l", name); !strings.Contains(got, "Results match") {
		t.Fatal(got)
	}

	if got := execute(t, cli, "", 0, "-i", name, "wc -l"); got != "1\n" {
		t.Fatal(got)
	}

	if got := execute(t, cli, "a\n", 0, "wc", "-l", "-"); got != "1 -\n" {
		t.Fatal(got)
	}

	for _, pattern := range []string{"ab+?", "b{,}", "a{,1}", "a{1,2}*", "b**"} {
		if _, err := parse("grep -E '"+pattern+"'", false); err == nil {
			t.Fatal(pattern)
		}
	}

	cmd := exec.Command(cli, "--warn-external", "printf", "secret")

	var stderr bytes.Buffer

	cmd.Stderr = &stderr
	if out, e := cmd.Output(); e != nil || string(out) != "secret" || !strings.Contains(stderr.String(), "external") || strings.Contains(stderr.String(), "secret") {
		t.Fatalf("%v %q %s", e, out, stderr.String())
	}
}
