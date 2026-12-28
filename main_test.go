package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReject(t *testing.T) {
	for _, src := range []string{"", "echo hi", "grep -F x > out", "wc -l; wc -l", "grep -F $(id)", "grep -F $HOME", "wc -l && wc -l", "cut -d , -f 0", "jq -r '.[ '", "sort -k2.3"} {
		if _, err := parse(src, false); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

// The reference shell only receives fixed test literals.
func TestUnix(t *testing.T) {
	t.Setenv("LC_ALL", "C")

	for _, tc := range []struct{ src, input string }{
		{"grep -F api | grep -vF debug | grep -F ERROR | wc -l", "api ERROR\napi debug ERROR\napi ERROR"},
		{"cut -d ',' -f 3 | sort | uniq -c", "a,b,z\nblank\n,,z\n,,\na,b\n,,x\r\n,,a"},
		{"grep -F 'a|b' | cut -d '|' -f 1", "a|b\nxyz\na|b"},
		{"wc -l", "hello\nworld"},
		{"grep -F missing | wc -l", ""},
		{"grep -F end", strings.Repeat("a", 1<<20) + "end\n"},
		{"jq -r 'select(.level == \"ERROR\") | .user' | sort | uniq -c", "{\"level\":\"ERROR\",\"user\":\"a\"}\n{\"level\":\"INFO\"}\n"},
		{"jq -r '.[]' | grep -F bar | wc -l", `["foo\nbar","bar",42]`},
		{`jq -r 'select(.type == "ok") | .text'`, `{"type":"ok","text":"a\nb"} {"type":"ok"} {"type":"ok","text":42} {"type":"ok","text":"x"}`},
		{"jq -c '[.id, .name]'", `{"id":123,"name":"abc"}`},
	} {
		t.Run(tc.src, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "compiled")
			if err := run([]string{"build", "-o", out, tc.src}); err != nil {
				t.Fatal(err)
			}

			execute := func(cmd *exec.Cmd) []byte {
				cmd.Stdin = strings.NewReader(tc.input)

				data, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%v: %.200s", err, data)
				}

				return data
			}

			requireReference(t, tc.src)

			want := execute(exec.Command("bash", "-c", tc.src))

			got := execute(exec.Command(out))
			if !bytes.Equal(got, want) {
				t.Fatalf("got %.100q, want %.100q", got, want)
			}
		})
	}
}
