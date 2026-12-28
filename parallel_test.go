package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestParallel(t *testing.T) {
	old := runtime.GOMAXPROCS(4)
	defer runtime.GOMAXPROCS(old)

	f, err := os.CreateTemp(t.TempDir(), "large")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = f.Close() }()

	const prefix = "skip\n"

	rows := strings.Repeat("a x\nb y\nc x\n", 700000)
	if _, err = f.WriteString(prefix + rows + strings.Repeat("z", chunkBytes+5) + " y\n" + rows + "b x"); err != nil {
		t.Fatal(err)
	}

	for src, want := range map[string]string{
		"cut -d' ' -f2 | sort | uniq -c | sort -rn | head -1": "2800001 x\n",
		"grep -F 'b x' | cut -d' ' -f2":                       "x\n",
		"grep -F 'c x' | cut -d' ' -f1":                       strings.Repeat("c\n", 1400000),
		"grep -c '^a'":                                        "1400000\n",
		"wc -l":                                               "4200001\n",
		"grep -F a | wc -l":                                   "1400000\n",
	} {
		if _, err = f.Seek(int64(len(prefix)), io.SeekStart); err != nil {
			t.Fatal(err)
		}

		p, e := parse(src, false)
		if e != nil {
			t.Fatal(e)
		}

		out, err := os.CreateTemp(t.TempDir(), "out")
		if err != nil {
			t.Fatal(err)
		}

		if status := p.Stages[0].run(f, out); status != 0 {
			t.Fatal(fmt.Sprint(status))
		}

		if err := out.Close(); err != nil {
			t.Fatal(err)
		}

		data, err := os.ReadFile(out.Name())
		if err != nil || string(data) != want {
			t.Fatalf("%s: %q, %v", src, data, err)
		}
	}
}
