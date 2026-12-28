package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/fang/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

type options struct {
	gzip, warn, native, stats bool
	prepared                  string
	file, output, memory      string
	args, inputs              []string
	jobs, keys, lines         int
}

type exitStatus int

func (s exitStatus) Error() string { return fmt.Sprintf("exit status %d", s) }

func main() {
	if err := run(os.Args[1:]); err != nil {
		var code exitStatus
		if errors.As(err, &code) {
			os.Exit(int(code))
		}

		fmt.Fprintln(os.Stderr, style(os.Stderr, "196", "pipec:"), err)
		os.Exit(2)
	}
}

func style(f *os.File, color, text string) string {
	if _, off := os.LookupEnv("NO_COLOR"); off || !term.IsTerminal(f.Fd()) {
		return text
	}

	return lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(text)
}

var releaseVersion string

func run(args []string) error {
	version := "dev"
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		version = bi.Main.Version
	}

	if releaseVersion != "" {
		version = releaseVersion
	}

	makeCmd := func(action, desc string) *cobra.Command {
		var opts options

		c := &cobra.Command{Use: action + " COMMAND [:: COMMAND]...", Short: desc, Args: cobra.ArbitraryArgs,
			RunE: func(_ *cobra.Command, args []string) error { return opts.execute(action, args) },
			ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
				if len(args) == 0 || args[len(args)-1] == "::" {
					return nativeNames, cobra.ShellCompDirectiveNoFileComp
				}

				return nil, cobra.ShellCompDirectiveDefault
			}}
		f := c.Flags()
		f.SetInterspersed(false)

		if action == "pipec" || action == "run" {
			f.StringVar(&opts.prepared, "prepared", "", "Read an immutable snapshot (native only)")
		}

		if action != "verify" {
			f.BoolVar(&opts.gzip, "gzip", false, "Decompress gzip input before the pipeline")
		}

		f.BoolVar(&opts.warn, "warn-external", false, "Report external stages on stderr when started")
		f.BoolVar(&opts.native, "native-only", false, "Reject stages that require installed programs")
		f.Bool("external", false, "Allow installed programs (default)")
		f.BoolVar(&opts.stats, "stats", false, "Report stage statistics to stderr")
		f.StringArrayVarP(&opts.inputs, "input", "i", nil, "Input file or quoted glob (repeatable)")
		f.StringVarP(&opts.file, "file", "f", "", "Read pipeline from a file")
		f.StringArrayVar(&opts.args, "arg", nil, "Set a literal file parameter NAME=VALUE")
		f.IntVar(&opts.jobs, "jobs", 0, "Go worker limit")
		f.IntVar(&opts.keys, "max-keys", 0, "Maximum distinct keys per aggregation")
		f.StringVar(&opts.memory, "max-memory", "", "Soft Go memory limit, e.g. 512MiB")

		if action == "build" {
			f.StringVarP(&opts.output, "output", "o", "", "Executable path (required)")
		}

		if action == "verify" {
			f.IntVar(&opts.lines, "lines", 100000, "Number of input lines to compare")
		}

		return c
	}
	root := makeCmd("pipec", "Run Unix pipelines in one process")
	root.Long = `Run a quoted pipeline or separate commands with ::. Put pipec flags first.
Installed programs run by default. Use --native-only to disable them.`
	root.Example = "  pipec grep ERROR :: wc -l < app.log\n  pipec explain 'sort | uniq -c'"
	root.AddCommand(makeCmd("run", "Execute a pipeline"), makeCmd("build", "Compile a pipeline into a standalone program"), makeCmd("explain", "Show stages and resource use"), makeCmd("emit", "Print standalone Go source"), makeCmd("verify", "Compare sample output and status with system tools"))
	root.AddCommand(&cobra.Command{Use: "version", Short: "Show version", Run: func(*cobra.Command, []string) { fmt.Println("pipec", version, runtime.Version()) }})
	addPreparedCommands(root)
	root.SetArgs(append([]string{}, args...))

	return fang.Execute(context.Background(), root, fang.WithVersion(version), fang.WithErrorHandler(func(io.Writer, fang.Styles, error) {}))
}

func (o options) commands(args []string) ([][]string, error) {
	if o.file != "" {
		if len(args) > 0 {
			return nil, fmt.Errorf("supply either -f or a pipeline")
		}

		data, err := os.ReadFile(o.file)
		if err != nil {
			return nil, err
		}

		params := map[string]string{}

		for _, arg := range o.args {
			k, v, ok := strings.Cut(arg, "=")
			if !ok || k == "" || !utf8.ValidString(arg) {
				return nil, fmt.Errorf("expected --arg NAME=VALUE")
			}

			params[k] = v
		}

		var src strings.Builder

		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}

			if strings.HasPrefix(line, "|") {
				src.WriteByte(' ')
			} else if src.Len() > 0 {
				src.WriteByte('\n')
			}

			src.WriteString(line)
		}

		return parseSource(src.String(), params)
	}

	if len(o.args) > 0 {
		return nil, fmt.Errorf("--arg requires -f")
	}

	if len(args) == 0 {
		return nil, fmt.Errorf("missing pipeline, see pipec --help")
	}

	if len(args) == 1 && args[0] != "::" {
		return parseSource(args[0], nil)
	}

	cmds := [][]string{nil}

	for _, arg := range args {
		if !utf8.ValidString(arg) || strings.ContainsRune(arg, 0) {
			return nil, fmt.Errorf("expected UTF-8 arguments without NUL")
		}

		if arg == "::" {
			cmds = append(cmds, nil)
		} else {
			cmds[len(cmds)-1] = append(cmds[len(cmds)-1], arg)
		}
	}

	if len(cmds) > 256 {
		return nil, fmt.Errorf("maximum 256 commands per pipeline")
	}

	for i, a := range cmds {
		if len(a) == 0 {
			return nil, fmt.Errorf("empty stage %d", i+1)
		}
	}

	return cmds, nil
}

func memoryBytes(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}

	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}

	n, err := strconv.ParseInt(s[:i], 10, 64)

	scale := map[string]int64{"": 1, "B": 1, "K": 1024, "M": 1 << 20, "G": 1 << 30, "KIB": 1024, "MIB": 1 << 20, "GIB": 1 << 30, "KB": 1000, "MB": 1000000, "GB": 1000000000}[strings.ToUpper(s[i:])]
	if err != nil || scale == 0 || n < 1 || n > (1<<63-1)/scale {
		return 0, fmt.Errorf("invalid --max-memory %q", s)
	}

	return n * scale, nil
}

func (o options) execute(action string, args []string) error {
	if action == "build" && o.output == "" {
		return fmt.Errorf("build requires -o FILE")
	}

	if o.keys < 0 || o.jobs < 0 || action == "verify" && o.lines <= 0 {
		return fmt.Errorf("invalid resource limit or line count")
	}

	cmds, err := o.commands(args)
	if err != nil {
		return err
	}

	p, err := planCommands(slices.Clone(cmds), !o.native && o.prepared == "")
	if err != nil {
		return err
	}

	if o.gzip {
		p.Records, p.SortInput = false, false
		p.Stages = append([]plan{{Sink: "gzip", Labels: []string{"gzip input"}}}, p.Stages...)
	}

	p.WarnExternal = o.warn
	p.Jobs, p.MaxKeys, p.Stats = o.jobs, o.keys, o.stats

	p.Memory, err = memoryBytes(o.memory)
	if err != nil {
		return err
	}

	if len(o.inputs) > 0 && len(p.Inputs) > 0 {
		return fmt.Errorf("use -i or file operands separately")
	}

	for _, path := range o.inputs {
		if _, e := os.Stat(path); e == nil || !strings.ContainsAny(path, "*?[") {
			p.Inputs = append(p.Inputs, path)
			continue
		}

		paths, err := filepath.Glob(path)
		if err != nil || len(paths) == 0 {
			return fmt.Errorf("no input matches %q", path)
		}

		p.Inputs = append(p.Inputs, paths...)
	}

	if o.prepared != "" {
		s, e := openSnapshot(o.prepared, false)
		if e != nil {
			return e
		}
		defer func() { _ = s.file.Close() }()

		return s.run(p, os.Stdout)
	}

	if action == "explain" {
		explain(p)
		return nil
	}

	if action == "verify" {
		if o.native {
			return fmt.Errorf("verify requires executing reference programs, remove --native-only")
		}

		return verify(cmds, p, o.lines)
	}

	if action == "pipec" || action == "run" {
		for i, a := range cmds {
			if !nativeName(a[0]) {
				if _, err := exec.LookPath(a[0]); errors.Is(err, exec.ErrNotFound) {
					return missingCommand(cmds, i)
				}
			}
		}

		if status := executePlan(p); status != 0 {
			return exitStatus(status)
		}

		return nil
	}

	if len(o.inputs) > 0 {
		for i, path := range p.Inputs {
			if path != "-" {
				p.Inputs[i], err = filepath.Abs(path)
				if err != nil {
					return err
				}
			}
		}
	}

	if byteOrder() && slices.ContainsFunc(cmds, func(a []string) bool { return a[0] == "sort" }) {
		p.RequireByteOrder = true

		if !o.native {
			alt, e := planLocale(slices.Clone(cmds), true, false)
			if e != nil {
				return e
			}

			if o.gzip {
				alt.Stages = append([]plan{p.Stages[0]}, alt.Stages...)
			}

			fallback := p
			fallback.RequireByteOrder = false
			fallback.Stages = alt.Stages
			p.LocaleFallback = &fallback
		}
	}

	code, err := generate(p)
	if err == nil {
		if action == "emit" {
			_, err = os.Stdout.Write(code)
		} else {
			err = build(code, o.output)
		}
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "pipec:", err)
		return exitStatus(1)
	}

	if action == "build" {
		if p.LocaleFallback != nil {
			fmt.Fprintln(os.Stderr, "Requires sort in locales with non-byte collation or numeric formatting")
		}

		for _, s := range p.Stages {
			if len(s.Args) > 0 {
				fmt.Fprintln(os.Stderr, "Requires", s.Args[0])
			}
		}
	}

	return nil
}

func missingCommand(cmds [][]string, i int) error {
	var parts []string
	for _, a := range cmds {
		parts = append(parts, strings.Join(a, " "))
	}

	name := cmds[i][0]

	start := len(strings.Join(parts[:i], " :: "))
	if i > 0 {
		start += 4
	}

	fmt.Fprintf(os.Stderr, "pipec: stage %d: command not found: %s\n\n  %s\n  %s%s\n", i+1, style(os.Stderr, "196", name), strings.Join(parts, " :: "), strings.Repeat(" ", start), strings.Repeat("^", len(name)))

	for _, candidate := range nativeNames {
		if len(candidate) != len(name) {
			continue
		}

		diff := 0

		for j := range candidate {
			if name[j] != candidate[j] {
				diff++
			}
		}

		if diff <= 2 {
			fmt.Fprintln(os.Stderr, "Did you mean", style(os.Stderr, "42", candidate)+"?")
			break
		}
	}

	return exitStatus(127)
}

func explain(p pipeline) {
	fmt.Println(style(os.Stdout, "39", "STAGE  RUNS AS   WHAT                      NOTE"))

	for i, s := range p.Stages {
		kind, note := "native", ""
		if s.Args != nil {
			kind = "external"

			path, err := exec.LookPath(s.Args[0])
			if err != nil {
				note = "not found"
			} else {
				note = "runs " + path
			}

			note = s.Reason + ", " + note
			if s.CLocale {
				note += " (LC_ALL=C)"
			}
		} else {
			if s.JSON && s.MatchKey == "" && !simpleIterator().MatchString(s.Query) && len(s.ArrayFields) == 0 && len(s.ObjectFields) == 0 && !projection().MatchString(s.Query) {
				note = "general jq, parallel on large regular files"
			}

			switch s.Sink {
			case "freq", "unique", "top":
				note += " memory grows with distinct keys"
			case "numeric", "sort", "keysort":
				note += " buffers all rows"
			}

			if slices.Contains([]string{"freq", "unique", "sort", "numeric", "top"}, s.Sink) {
				note += " (byte order)"

				for _, v := range []string{"LC_ALL", "LC_COLLATE", "LANG"} {
					if locale := os.Getenv(v); locale != "" {
						if locale != "C" && locale != "POSIX" {
							note += ", shell locale " + locale
						}

						break
					}
				}
			}
		}

		color := "42"
		if kind == "external" {
			color = "39"
		} else if note != "" {
			color = "214"
		}

		fmt.Printf("%5d  %s  %-25s %s\n", i+1, style(os.Stdout, color, fmt.Sprintf("%-8s", kind)), strings.Join(s.Labels, " -> "), strings.TrimSpace(note))
	}

	fmt.Printf("%d internal pipe(s)\n", len(p.Stages)-1)
}
