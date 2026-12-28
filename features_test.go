package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPlanForms(t *testing.T) {
	for _, src := range []string{
		"grep -F x | cut -d' ' -f2 | sort | uniq -c | sort -rn | head",
		"cat | tr a-z A-Z | grep -iv ERROR | wc -l",
		"jq -r 'select(.level != \"ERROR\") | .service' | sort -u",
		"grep -E 'one|two' | tail -n 2 | uniq -d",
		"cut -f2- | sort -r | uniq", "awk '{print $3}' | wc -l",
	} {
		cmds, err := parseSource(src, nil)
		if err != nil {
			t.Fatal(err)
		}

		var args []string

		for i, a := range cmds {
			if i > 0 {
				args = append(args, "::")
			}

			args = append(args, a...)
		}

		words, err := (options{}).commands(args)
		if err != nil {
			t.Fatal(err)
		}

		a, err := planCommands(words, true)
		if err != nil {
			t.Fatal(err)
		}

		b, err := parse(src, true)
		if err != nil || !reflect.DeepEqual(a, b) {
			t.Fatalf("%s: %v\n%+v\n%+v", src, err, a, b)
		}
	}

	for _, args := range [][]string{{"::", "wc"}, {"wc", "::"}, {"wc", "::", "::", "cat"}, {"grep", "\x00"}, {"grep", "\xff"}} {
		if _, err := (options{}).commands(args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}

func TestFeatures(t *testing.T) {
	dir := t.TempDir()

	cli := filepath.Join(dir, "pipec")
	if out, err := exec.Command("go", "build", "-o", cli, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	file := filepath.Join(dir, "example.pipe")
	if err := os.WriteFile(file, []byte("#!/usr/bin/env -S pipec -f\ngrep -F $text\n| head -n $n\n"), 0600); err != nil {
		t.Fatal(err)
	}

	for i := range 2 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.txt", i)), []byte("a\nb\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name        string
		args        []string
		input, want string
		status      int
	}{
		{"param", []string{"-f", file, "--arg", "text=x | cat", "--arg", "n=1"}, "x | cat\nx\n", "x | cat\n", 0},
		{"glob", []string{"-i", filepath.Join(dir, "*.txt"), "grep", "-e", "b", "::", "wc", "--lines"}, "", "2\n", 0},
		{"operand", []string{"grep", "a", filepath.Join(dir, "0.txt"), "::", "wc", "-l"}, "", "1\n", 0},
		{"awk", []string{"awk", "{print $2}", "::", "sort", "-u"}, "x b\nx a\n", "a\nb\n", 0},
		{"grep", []string{"--native-only", "grep", "-Enow", "red|blue"}, "redder red blue\nred\n", "1:red\n1:blue\n2:red\n", 0},
		{"literal", []string{"grep -F :: | wc -l"}, "::\n", "1\n", 0},
		{"ranges", []string{"--native-only", "cut", "--fields=2-3,5-", "--delimiter=:"}, "1:2:3:4:5:6\nsolo\n", "2:3:5:6\nsolo\n", 0},
		{"numeric", []string{"--native-only", "sort", "--numeric-sort", "-r", "::", "head", "--lines=2"}, "-1\n100\n20\n4\n", "100\n20\n", 0},
		{"uniq", []string{"--native-only", "sort", "-r", "::", "uniq", "-d"}, "c\na\na\nc\nb\n", "c\na\n", 0},
		{"tail", []string{"--native-only", "tail", "-n", "2"}, "first\nsecond\nthird", "second\nthird", 0},
		{"case", []string{"--native-only", "tr", "[:lower:]", "[:upper:]"}, "ab", "AB", 0},
		{"bom", []string{"jq", "--raw-output", ".a"}, "\ufeff{\"a\":1,\"a\":2}\n", "2\n", 0},
		{"object", []string{"jq", "-rc", "{z,a}"}, `{"z":{"z":1,"a":2}}`, "{\"z\":{\"z\":1,\"a\":2},\"a\":null}\n", 0},
		{"pretty", []string{"jq", ".a"}, `{"a":[1]}`, "[\n  1\n]\n", 0},
		{"limits", []string{"--jobs", "1", "--max-memory", "128MiB", "--max-keys", "1", "sort", "-u", "::", "wc", "-l"}, "a\nb\n", "", 1},
		{"missing", []string{"pipec-nonexistent-command", "arg"}, "", "", 127},
		{"broken-pipe", []string{"yes", "::", "head", "-1"}, "", "y\n", 0},
		{"verification", []string{"verify", "--lines", "2", "sort", "-u"}, "b\na\nc\n", "Results match on 2 sampled lines (status 0)\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := execute(t, cli, tc.input, tc.status, tc.args...); got != tc.want {
				t.Fatalf("got %.120q want %.120q", got, tc.want)
			}
		})
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, cli, "--stats", "awk", "{print $1, $2}", "::", "wc", "-l")
	cmd.Stdin = strings.NewReader("a b\nc d\n")

	var stderr bytes.Buffer

	cmd.Stderr = &stderr
	if out, err := cmd.Output(); err != nil || string(out) != "2\n" || !strings.Contains(stderr.String(), "external") || strings.Contains(stderr.String(), "\x1b") {
		t.Fatalf("%v: stdout %q stderr %q", err, out, stderr.String())
	}
}

func TestParallelJSON(t *testing.T) {
	source := filepath.Join(t.TempDir(), "source")

	data := strings.Repeat("{\"a\":1}\n{\"a\":2}\n", 70000)
	if err := os.WriteFile(source, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	p, err := parse("jq -c '.a + 1'", false)
	if err != nil {
		t.Fatal(err)
	}

	input, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = input.Close() }()

	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = out.Close() }()

	if code := p.execute(input, out); code != 0 {
		t.Fatal(code)
	}

	got, err := os.ReadFile(out.Name())
	if err != nil || string(got) != strings.Repeat("2\n3\n", 70000) {
		t.Fatalf("%v: %.80q", err, got)
	}
}
