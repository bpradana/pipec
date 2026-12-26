package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Exercise the installed CLI outside the checkout, including embedded templates
// and module files used to compile the user's pipeline.
func TestInstalledCLI(t *testing.T) {
	bin := t.TempDir()
	install := exec.CommandContext(t.Context(), "go", "install", ".")

	install.Env = append(os.Environ(), "GOBIN="+bin)
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("go install: %v\n%s", err, out)
	}

	t.Chdir(t.TempDir())

	cli := filepath.Join(bin, "pipec")

	for _, tc := range []struct {
		name        string
		args        []string
		input, want string
		status      int
	}{
		{"implicit", []string{"grep -F ERROR | wc -l"}, "ERROR\nINFO\n", "1\n", 0},
		{"explicit", []string{"run", "grep -F ERROR | wc -l"}, "ERROR\nERROR\n", "2\n", 0},
		{"json", []string{"jq -r '.name'"}, `{"name":"bob"}`, "bob\n", 0},
		{"external", []string{"--external", "printf hello | wc -l"}, "", "0\n", 0},
		{"failed stage", []string{"--external", "false | wc -l"}, "", "0\n", 1},
		{"missing permission", []string{"printf hello"}, "", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := execute(t, cli, tc.input, tc.status, tc.args...); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
