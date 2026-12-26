package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func compile(t *testing.T, src string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "worker")
	if err := run([]string{"build", "--external", "-o", path, src}); err != nil {
		t.Fatal(err)
	}

	return path
}

func execute(t *testing.T, path, input string, status int, args ...string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = strings.NewReader(input)

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != status {
		t.Fatalf("expected status %d: %v, stderr %s", status, err, stderr.String())
	}

	return string(out)
}

func TestDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/events" {
			http.NotFound(w, r)
			return
		}

		_, _ = fmt.Fprintln(w, `[{"user":"alice"},{"user":"bob"},{"user":"alice"}]`)
	}))
	defer server.Close()

	for _, cmd := range []string{"curl -fsS", "wget -qO-"} {
		t.Run(cmd, func(t *testing.T) {
			path := compile(t, cmd+" "+server.URL+"/events | jq -r '.[] | .user' | sort | uniq -c")
			if got := execute(t, path, "", 0); got != "      2 alice\n      1 bob\n" {
				t.Fatal(got)
			}
		})
	}

	execute(t, compile(t, "curl -fsS "+server.URL+"/missing | wc -l"), "", 22)
}

func TestHybrid(t *testing.T) {
	for _, tc := range []struct {
		src, input, want string
		status           int
	}{
		{"grep -F foo | tr a-z A-Z | grep -F FOO | wc -l", strings.Repeat("foo\nbar\n", 100000), "100000\n", 0},
		{"printf '%s' '$(echo danger); *'", "", "$(echo danger); *", 0},
		{"pipec-no-such-command | wc -l", "", "", 127},
		{"false | wc -l", "", "0\n", 1},
		{"grep -F user | jq -r '.user' | wc -l", `{"user":"a"}`, "1\n", 0},
		{"jq -c '.items[]' | jq -r '.id' | wc -l", `{"items":[{"id":1},{"id":2}]}`, "2\n", 0},
		{"jq -c '.'", "{", "", 1},
	} {
		t.Run(tc.src, func(t *testing.T) {
			if got := execute(t, compile(t, tc.src), tc.input, tc.status); got != tc.want {
				t.Fatalf("got %.100q", got)
			}
		})
	}
}

func TestLimit(t *testing.T) {
	t.Setenv("PIPEC_MAX_KEYS", "1")
	path := compile(t, "sort | uniq -c")
	execute(t, path, "a\na\n", 0)
	execute(t, path, "a\nb\n", 1)
}

func TestRejectShell(t *testing.T) {
	for _, src := range []string{"echo $(whoami)", "echo *", "echo $PATH", "sleep 1 &", "foo > out", "cat <(id)", "echo foo && id", "echo foo; id", "FOO=1 cmd"} {
		if _, err := parse(src, true); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

func TestJSONRecovery(t *testing.T) {
	for _, tc := range []struct{ src, input, want string }{
		{"jq -c '.'", "1.0\nbad\n2.00\n{", "1.0\n2.00\n"},
		{"jq -r '.id'", "{\"id\":1}\n{\n{\"id\":3}\n", "1\n3\n"},
		{"jq -r '.id' | wc -l", "{\"id\":1}\n!\n{\"id\":3}\n", "2\n"},
		{"jq -r '.id'", "{\"id\":1}\n42\n{\"id\":3}\n", "1\n3\n"},
	} {
		if got := execute(t, compile(t, tc.src), tc.input, 1); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
