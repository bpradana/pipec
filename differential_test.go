package main

import (
	"bytes"
	"context"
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

			sink := pick(3, "wc -l", "grep -ic b", "sort -u", "sort -rn", "head -n 3", "sort | uniq -c | sort -rn | head -n 2", "grep -i a", "sort | uniq -c", "head -n 0", "sort -u | head -n 1", "sort -rn | head -n 2", "sort | uniq -c | head -n 1")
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
