package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func FuzzUnix(f *testing.F) {
	f.Setenv("LC_ALL", "C")

	exe := filepath.Join(f.TempDir(), "pipec")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		f.Fatalf("%v %s", err, out)
	}

	f.Add([]byte{0, 0, 0, 0}, []byte("a x\nb x\na y\n"))
	f.Add([]byte{1, 1, 2, 3}, []byte("A\tx\t3\nb\t\t2"))
	f.Add([]byte{2, 0, 0, 0}, []byte("1.0"))
	f.Add([]byte{3, 0, 0, 0}, []byte("1.0"))
	f.Add([]byte{0, 1, 2, 5}, []byte("a\na\nz\nz\nf\n"))
	f.Add([]byte{0, 0, 0, 12, 0}, []byte("a\na\nb\n"))
	f.Add([]byte{0, 0, 0, 5, 1}, []byte("a\na\nb\nc\n"))
	f.Add([]byte{0, 6, 0, 4}, []byte("a\\d\na123\n"))
	f.Add([]byte{0, 0, 0, 9}, bytes.Repeat([]byte("aa\nbb\n"), 24000))
	f.Fuzz(func(t *testing.T, choices, data []byte) {
		if len(choices) < 4 || len(data) > 512<<10 {
			return
		}
		// Only fixed literals enter bash. Fuzzer bytes are passed on stdin.
		pick := func(i int, options ...string) string { return options[int(choices[i])%len(options)] }

		var stages []string

		switch choices[0] % 5 {
		case 2, 3:
			value := pick(1, "1.0", "0.25", "-7.00", "true", "null", "123456789012345678901234", "2.90")

			if choices[0]%5 == 2 {
				stages = []string{"jq -c '.'"}
				data = []byte(value + "\n")
			} else {
				stages = []string{"jq -r '.value'"}
				data = []byte(fmt.Sprintf("{\"value\":%s}\n", value))
			}
		default:
			alphabet := " \\aAbBxyz+-01.23\t\n\n"

			buf := bytes.Clone(data)
			for i, c := range buf {
				if !strings.ContainsRune(alphabet, rune(c)) {
					buf[i] = alphabet[int(c)%len(alphabet)]
				}
			}

			data = buf
			// Construct patterns only from safe, single-quoted BRE fragments.
			pattern := pick(0, "^", "", "a") + pick(2, "[ab]", "[[:digit:]]", ".", "b", "[xyz]") + pick(3, "*", "", `\{1,2\}`, "$")
			prefix := pick(1, "", "grep -i a", "grep -F x", "grep -vF b", "grep '^[a-z]'", "grep -F -- -", "grep '"+pattern+"'")
			project := pick(2, "", "cut -f1,3", "cut -d' ' -f2", "cut -d' ' -f3,1", "cut -f2")

			sink := pick(3, "wc -l", "grep -ic b", "sort -u", "sort -rn", "head -n 3", "sort | uniq -c | sort -rn | head -n 2", "grep -i a", "sort | uniq -c", "head -n 0", "sort -u | head -n 1", "sort -rn | head -n 2", "sort | uniq -c | head -n 1", "sort | uniq -c | sort -rn", "sort -k2,2 | head -5", "sort -k2,2n -k1,1r | head -3")
			if len(choices) > 4 && strings.Contains(sink, "uniq -c | sort -rn") {
				sink += " | " + pick(4, "awk '{print $2}'", "wc -l", "grep -F a", "cut -c1-4", "head -1 | wc -l")
			}

			for _, s := range []string{prefix, project, sink} {
				if s != "" {
					stages = append(stages, s)
				}
			}
		}

		src := strings.Join(stages, " | ")

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		run := func(cmd *exec.Cmd) ([]byte, int) {
			cmd.Stdin = bytes.NewReader(data)

			out, err := cmd.Output()
			if ctx.Err() != nil || cmd.ProcessState == nil {
				t.Fatal(err)
			}

			return out, cmd.ProcessState.ExitCode()
		}

		requireReference(t, src)

		want, status := run(exec.CommandContext(ctx, "bash", "-c", src))
		cmd := exec.CommandContext(ctx, exe, "--native-only", src)

		cmd.Env = append(os.Environ(), "PATH=/no-go-or-tools")

		got, code := run(cmd)
		if code != status || !bytes.Equal(got, want) {
			t.Fatalf("%s input %.100q: status %d, %.100q; expected %d, %.100q", src, data, code, got, status, want)
		}
	})
}

// Reference commands must be native, literal, stdin-only pipelines. Only the
// fixed jq expressions in these tests are allowed to reach the system jq.
func requireReference(t *testing.T, src string) {
	t.Helper()

	p, err := parse(src, false)
	if err != nil || len(p.Inputs) != 0 {
		t.Fatalf("unsafe reference %q: %v", src, err)
	}

	for _, s := range p.Stages {
		if s.JSON {
			switch s.Query {
			case ".", ".value", ".[]", "[.id, .name]", `select(.level == "ERROR") | .user`, `select(.type == "ok") | .text`:
			default:
				t.Fatalf("unapproved reference query %q", s.Query)
			}
		}
	}
}

// The reference receives only fixed programs and a test-owned filename.
// Exercise delegated expressions separately from the native-only oracle.
func FuzzCompatibility(f *testing.F) {
	f.Setenv("LC_ALL", "C")

	exe := filepath.Join(f.TempDir(), "pipec")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		f.Fatalf("%v %s", err, out)
	}

	for i := range 15 {
		f.Add(byte(i), []byte("color\ncolour\na\nab\n\\\""))
	}

	f.Fuzz(func(t *testing.T, kind byte, data []byte) {
		if len(data) > 65536 {
			return
		}

		args := []string{"grep", "-E"}
		native := true

		switch k := kind % 15; k {
		case 0, 1, 2, 3, 4, 5, 9, 10, 11, 12, 13, 14:
			pattern := []string{"colou{,1}r", "^ab+?$", "a{1,2}?", "a**", "[?+*]+", "^(ab|a){1,2}$"}[k%6]
			switch k {
			case 12, 13, 14:
				args[1] = []string{"-w", "-wo", "-wF"}[k-12]
				pattern = "a a"

				data = append([]byte("ba a a\n"), data...)
			case 10:
				pattern = "b{,}"
			case 11:
				args[1] = "-wE"
				pattern = "^.?"
			case 9:
				atom := []string{"a", "(a|b)", "[[:digit:]]", "[a-z]"}[kind/12%4]
				repeat := []string{"?", "+", "{1,3}", "*", "{,2}", "+?", "{1,2}?"}[len(data)%7]
				pattern = "^" + atom + repeat + "$"
			}

			args = append(args, pattern)
			native = k >= 11 || k == 4 || k == 5 || k == 9 && len(data)%7 < 4

			for i, c := range data {
				if c >= 128 || c == 0 {
					data = bytes.Clone(data)
					for j := i; j < len(data); j++ {
						if data[j] >= 128 || data[j] == 0 {
							data[j] = 'a'
						}
					}

					break
				}
			}
		case 6:
			args = []string{"jq", "-c", "{b,a}"}
			value, _ := json.Marshal(string(data))
			data = []byte(fmt.Sprintf("{\"a\":0,\"b\":1}\n{\"a\":%s,\"b\":\"x\\ny\"}\n", value))
		case 7, 8:
			path := filepath.Join(t.TempDir(), "two words")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}

			args = []string{"wc", []string{"-l", "--lines"}[k-7], path}
			data = nil
		}

		p, err := planCommands([][]string{args}, true)
		if err != nil || (p.Stages[0].Args == nil) != native {
			t.Fatalf("routing %q: %v", args, err)
		}

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		run := func(cmd *exec.Cmd) ([]byte, int) {
			cmd.Stdin = bytes.NewReader(data)

			out, err := cmd.Output()
			if cmd.ProcessState == nil || ctx.Err() != nil {
				t.Fatal(err)
			}

			return out, cmd.ProcessState.ExitCode()
		}

		want, status := run(exec.CommandContext(ctx, args[0], args[1:]...))
		if native {
			args = append([]string{"--native-only"}, args...)
		}

		got, code := run(exec.CommandContext(ctx, exe, args...))
		if status != code || !bytes.Equal(want, got) {
			t.Fatalf("%q got %d %.150q want %d %.150q", args, code, got, status, want)
		}
	})
}
