package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestBasicPatterns(t *testing.T) {
	for _, tc := range []struct{ pattern, yes, no string }{
		{`\d\D\t\n\A\z\a\f`, "dDtnAzaf", "3X\t\n"},
		{`\x41\pL\Qabc\E`, "x41pLQabcE", "ALabc"},
		{`[\d][\w][\.]`, `\\\`, "9x."},
		{`[][:digit:]\d]`, "]", "x"},
		{`a^b$c`, "a^b$c", "abc"},
		{`^^a\|b$$`, "^a", "a"},
		{`\(^a\|b$\)`, "ab", "ba"},
		{`^a\{,2\}b$`, "b", "aaab"},
		{`^\w\+\s\bfox\b`, "dog\vfox", "dog foxes"},
		{`\(INFO\|WARN\) [0-9]\{3\}`, "WARN 012", "WARN 12"},
	} {
		op, _, ok, err := grepOptions([]string{tc.pattern})
		if err != nil || !ok {
			t.Fatalf("%q: %v", tc.pattern, err)
		}

		m := compileMatcher(op.Pattern)
		if !m.match([]byte(tc.yes)) || m.match([]byte(tc.no)) {
			t.Errorf("%q translated to %q", tc.pattern, op.Pattern)
		}
	}

	for _, pattern := range []string{`\<foo\>`, `foo\>`, `\1`, `[[.a.]]`, `[[=a=]]`, `^*x`, `a**`, `\(\?i:a\)`, `a\{bad\}`} {
		if _, _, _, err := grepOptions([]string{pattern}); err == nil {
			t.Errorf("accepted %q", pattern)
		}
	}
}

func TestStreamingCLI(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "pipec")
	if out, err := exec.Command("go", "build", "-o", cli, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}

	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			cmd := exec.CommandContext(ctx, cli, "grep ready | jq -r .msg")

			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}

			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}

			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}

			defer func() {
				if cmd.ProcessState == nil {
					cancel()

					_ = cmd.Wait()
				}
			}()

			if _, err := fmt.Fprintln(in, `{"msg":"ready"}`); err != nil {
				t.Fatal(err)
			}

			if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "ready\n" {
				t.Fatalf("live output %q: %v", line, err)
			}

			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}

			if err := cmd.Wait(); cmd.ProcessState.ExitCode() != 128+int(sig) {
				t.Fatalf("signal %v: %v", sig, err)
			}
		})
	}

	var input strings.Builder
	for i := range 30000 {
		fmt.Fprintln(&input, i)
	}

	for _, src := range []string{"sort -rn", "sort -u", "sort | uniq -c", "wc -l"} {
		t.Run(src, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			cmd := exec.CommandContext(ctx, cli, src+" | head -n 0")
			cmd.Stdin = strings.NewReader(input.String())

			if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
				t.Fatalf("early close: %v %.200s", err, out)
			}
		})
	}

	if got := execute(t, cli, input.String(), 0, "sort -rn | head -1"); got != "29999\n" {
		t.Fatal(got)
	}

	cmd := exec.CommandContext(t.Context(), cli, "jq -c . | jq -c . | head -1")
	cmd.Stdin = io.MultiReader(strings.NewReader("bad\n"), strings.NewReader(input.String()))

	var stderr bytes.Buffer

	cmd.Stderr = &stderr
	if out, err := cmd.Output(); err == nil || cmd.ProcessState.ExitCode() != 1 || string(out) != "0\n" || !strings.Contains(stderr.String(), "jq:") || strings.Contains(stderr.String(), "broken pipe") {
		t.Fatalf("JSON failure: %v %.200s %s", err, out, stderr.String())
	}
}

func TestEscapedJSONCounts(t *testing.T) {
	input := `{"u":"\u00e9"} {"u":"é"} {"u":"a\/b"} {"u":"a/b"}`
	if got := execute(t, compile(t, "jq -c .u | sort | uniq -c"), input, 0); got != "      2 \"a/b\"\n      2 \"é\"\n" {
		t.Fatal(got)
	}
}
