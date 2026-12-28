package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInputCompatibility(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	dir := t.TempDir()

	cli := filepath.Join(dir, "pipec")
	if out, err := exec.Command("go", "build", "-o", cli, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}

	write := func(name, text string) string {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}

		return file
	}
	a, b, c := write("a.log", "pear"), write("b.log", "apple\n"), write("c.log", "melon")

	empty := write("empty", "")
	for _, tc := range []struct {
		args   []string
		want   string
		status int
	}{
		{[]string{"sort", a, b}, "apple\npear\n", 0},
		{[]string{"sort", c, empty, a}, "melon\npear\n", 0},
		{[]string{"cat", a, b, "::", "sort"}, "pearapple\n", 0},
		{[]string{"-i", a, "-i", b, "cat"}, "pearapple\n", 0},
		{[]string{"-i", a, "-i", c, "cut", "-c1-"}, "pear\nmelon\n", 0},
		{[]string{"-i", filepath.Join(dir, "*.log"), "sort"}, "apple\nmelon\npear\n", 0},
		{[]string{"-i", a, "-i", c, "wc", "-c"}, "9\n", 0},
		{[]string{"-i", write("[x].txt", "ok"), "cat"}, "ok", 0},
		{[]string{"sort", os.DevNull}, "", 0},
		{[]string{"sort", dir}, "", 1},
	} {
		if got := execute(t, cli, "", tc.status, tc.args...); got != tc.want {
			t.Errorf("%v got %q", tc.args, got)
		}
	}

	for _, bad := range []string{dir, filepath.Join(dir, "missing")} {
		if got := execute(t, cli, "", 1, "cat", a, bad, b); got != "pearapple\n" {
			t.Errorf("cat %q", got)
		}

		for cmd, code := range map[string]int{"sort": 1, "verify sort": 2} {
			if got := execute(t, cli, "", code, append(strings.Fields(cmd), a, bad, b)...); got != "" {
				t.Errorf("%s: %q", cmd, got)
			}
		}
	}

	if got := execute(t, cli, "", 0, "verify", "sort", a, b); !strings.Contains(got, "2 sampled lines") {
		t.Error(got)
	}

	p, err := planCommands([][]string{{"sort", a, b}}, false)
	if err != nil {
		t.Fatal(err)
	}

	p.Records = false // Reproduce the historical join on the native side only.
	if verify([][]string{{"sort", a, b}}, p, 10) == nil {
		t.Fatal("verification missed merged lines")
	}

	exe := filepath.Join(dir, "saved")
	buildCmd := exec.CommandContext(t.Context(), cli, "build", "-i", "a.log", "-o", exe, "sort")

	buildCmd.Dir = dir
	if out, e := buildCmd.CombinedOutput(); e != nil {
		t.Fatalf("%s %v", out, e)
	}

	if got := execute(t, exe, "", 0); got != "pear\n" {
		t.Error(got)
	}

	t.Setenv("LC_ALL", "en_US.UTF-8")

	if got := execute(t, cli, "", 0, "explain", "sort | uniq -c | sort -rn"); strings.Count(got, "external") != 2 {
		t.Error(got)
	}

	execute(t, cli, "", 2, "--native-only", "sort")

	if got := execute(t, exe, "", 0); got != "pear\n" {
		t.Error(got)
	}
}

func TestOrderedQueriesAndFusion(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "pipec")
	if out, err := exec.Command("go", "build", "-o", cli, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}

	row := `{"ts":1,"level":"error","z":{"b":"雪\n","a":2}}`
	for _, tc := range []struct{ src, in, want string }{
		{"jq -c .", row, row + "\n"},
		{"jq -c .", `{"z":1,"a":2,"\u007a":3}`, `{"z":3,"a":2}` + "\n"},
		{`jq -c 'select(.level=="error")'`, row, row + "\n"},
		{`jq -c .z`, row, `{"b":"雪\n","a":2}` + "\n"},
		{`jq -c '{z,ts}'`, row, `{"z":{"b":"雪\n","a":2},"ts":1}` + "\n"},
		{"grep -w 'a a'", "ba a a", "ba a a\n"},
		{"grep -wo 'a a'", "ba a a", "a a\n"},
		{`grep -E '\.log$'`, "a.log\naXlog", "a.log\n"},
		{`grep -E '[.]|[=]'`, ".\n=\nx", ".\n=\n"},
		{"sed s/a/b/ | tr -d x | sed s/b/c/", "xa\nxa", "c\nc"},
		{"sed s/a/b/ | wc -l", "xa\nxa", "1\n"},
		{"tr -d x | grep a", "xa", "a\n"},
		{"tr -d x | tail -1", "abc\nx", "abc\n"},
		{"tr -d x | cut -c1", "x", ""},
	} {
		if got := execute(t, cli, tc.in, 0, "--native-only", tc.src); got != tc.want {
			t.Errorf("%s got %q want %q", tc.src, got, tc.want)
		}
	}

	for _, src := range []string{"tail +2", "jq -c '. + {active:true}'", `grep -E '\d'`, `grep -E '[[.a.]]'`} {
		if plan := execute(t, cli, "", 0, "explain", src); !strings.Contains(plan, "external") {
			t.Error(plan)
		}
	}

	for _, src := range []string{"tr -d x", "gzip -dc"} {
		t.Run(src, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			cmd := exec.CommandContext(ctx, cli, src)

			in, e := cmd.StdinPipe()
			if e != nil {
				t.Fatal(e)
			}

			out, e := cmd.StdoutPipe()
			if e != nil {
				t.Fatal(e)
			}

			if e = cmd.Start(); e != nil {
				t.Fatal(e)
			}

			defer func() { _ = in.Close(); _ = cmd.Wait() }()

			if src == "tr -d x" {
				_, e = in.Write([]byte("xready\n"))
			} else {
				z := gzip.NewWriter(in)

				_, e = z.Write([]byte("ready\n"))
				if e == nil {
					e = z.Flush()
				}
			}

			if e != nil {
				t.Fatal(e)
			}

			if got, e := bufio.NewReader(out).ReadString('\n'); e != nil || got != "ready\n" {
				t.Fatalf("live %q %v", got, e)
			}
		})
	}
}

func TestFullFieldFile(t *testing.T) {
	t.Setenv("LC_ALL", "C")

	for _, tc := range []struct{ flags, text string }{
		{"-k2,2", "a prefix123z\nb prefix123a\nc prefix123a\n"},
		{"-k2,2r", "a z\nb a\nc z\n"},
		{"-k2,2n", "a 92233720368547758081234\nb 3.14159\nc 3.14\nd -1\n"},
		{"-k2,2nr", "a -20\nb 1234\nc 0003\nd 3\n"},
	} {
		file := filepath.Join(t.TempDir(), "input")
		if err := os.WriteFile(file, []byte(strings.TrimSuffix(strings.Repeat(tc.text, 25000), "\n")), 0600); err != nil {
			t.Fatal(err)
		}

		want, err := exec.CommandContext(t.Context(), "sort", tc.flags, file).Output()
		if err != nil {
			t.Fatal(err)
		}

		p, err := planCommands([][]string{{"sort", tc.flags, file}}, false)
		if err != nil {
			t.Fatal(err)
		}

		out, err := os.CreateTemp(t.TempDir(), "result")
		if err != nil {
			t.Fatal(err)
		}

		if p.runInputs(out) != 0 {
			t.Fatal("sort failed")
		}

		if err = out.Close(); err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(out.Name())
		if err != nil || string(got) != string(want) {
			t.Errorf("%s got %.80q want %.80q: %v", tc.flags, got, want, err)
		}
	}
}
