package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var nativeNames = []string{"gzip", "zcat", "sed", "awk", "cat", "cut", "grep", "head", "jq", "sort", "tail", "tr", "uniq", "wc"}

func nativeName(name string) bool { return slices.Contains(nativeNames, name) }

// awk and sed scripts can depend on the caller's character encoding.
func useCLocale(name string) bool {
	return name != "sort" && name != "awk" && name != "sed" && nativeName(name)
}

// Normalize only recognized combinations. Preserve the original argv for fallback.
func canonical(a []string) []string {
	name := a[0]
	args := a[1:]

	switch name {
	case "tr":
		if len(args) == 2 {
			x, y := args[0], args[1]
			if x == "[:lower:]" && y == "[:upper:]" {
				return []string{name, "a-z", "A-Z"}
			}

			if y == "[:lower:]" && x == "[:upper:]" {
				return []string{name, "A-Z", "a-z"}
			}
		}
	case "head", "tail":
		if len(args) == 1 && strings.HasPrefix(args[0], "--lines=") {
			return []string{name, "-n", args[0][8:]}
		}

		if len(args) == 2 && args[0] == "--lines" {
			return []string{name, "-n", args[1]}
		}
	case "wc":
		if len(args) > 0 && args[0] == "--lines" {
			return append([]string{name, "-l"}, args[1:]...)
		}
	case "cut":
		out := []string{name}

		for i := 0; i < len(args); i++ {
			flag, v, eq := strings.Cut(args[i], "=")
			switch flag {
			case "--delimiter":
				flag = "-d"
			case "--fields":
				flag = "-f"
			case "-d", "-f":
				if eq {
					return a
				}
			default:
				out = append(out, args[i])
				continue
			}

			if !eq {
				i++
				if i >= len(args) {
					return a
				}

				v = args[i]
			}

			out = append(out, flag, v)
		}

		return out
	case "sort", "uniq", "jq", "grep":
		long := map[string]string{"--unique": "u", "--reverse": "r", "--numeric-sort": "n"}
		valid := "nru"

		switch name {
		case "uniq":
			long = map[string]string{"--count": "c", "--repeated": "d", "--unique": "u"}
			valid = "cdu"
		case "jq":
			long = map[string]string{"--raw-output": "r", "--compact-output": "c"}
			valid = "rc"
		case "grep":
			long = map[string]string{"--fixed-strings": "F", "--extended-regexp": "E", "--basic-regexp": "G", "--invert-match": "v", "--ignore-case": "i", "--count": "c", "--only-matching": "o", "--word-regexp": "w", "--line-number": "n", "--regexp": "e"}
			valid = "FEGvicowne"
		}

		flags := ""

		var pattern []string

		for len(args) > 0 && strings.HasPrefix(args[0], "-") && args[0] != "-" {
			opt := args[0]
			args = args[1:]

			if opt == "--" {
				break
			}

			if name == "grep" && strings.HasPrefix(opt, "--regexp=") {
				opt = "-e" + opt[9:]
			}

			f := opt[1:]
			if strings.HasPrefix(opt, "--") {
				f = long[opt]
				if f == "" {
					return a
				}
			}

			for i, c := range f {
				if !strings.ContainsRune(valid, c) {
					return a
				}

				if c == 'e' {
					if pattern != nil {
						return a
					}

					if i+1 < len(f) {
						pattern = []string{f[i+1:]}
					} else if len(args) > 0 {
						pattern, args = args[:1], args[1:]
					} else {
						return a
					}

					break
				}

				if !strings.ContainsRune(flags, c) {
					flags += string(c)
				}
			}
		}

		if pattern != nil {
			args = append(slices.Clone(pattern), args...)
		}

		switch name {
		case "grep":
			if len(args) == 0 {
				return []string{name}
			}

			out := []string{name}
			if flags != "" {
				out = append(out, "-"+flags)
			}

			return append(append(out, "--"), args...)
		case "jq":
			if len(args) == 0 {
				return a
			}

			if strings.Contains(flags, "r") && strings.Contains(flags, "c") {
				flags = "rc"
			} else if strings.Contains(flags, "r") {
				flags = "r"
			} else if flags == "" {
				flags = "pretty"
			}

			return append([]string{name, "-" + flags}, args...)
		default:
			if len(args) != 0 {
				return a
			}

			if flags == "" {
				return []string{name}
			}

			return []string{name, "-" + flags}
		}
	}

	return a
}

func splitFiles(a []string) ([]string, []string) {
	if a[0] == "tail" && len(a) > 1 && strings.HasPrefix(a[1], "+") {
		return a, nil
	}

	n := len(a)
	switch a[0] {
	case "grep":
		if i := slices.Index(a, "--"); i > 0 {
			n = i + 2
		} else if len(a) > 3 && len(a[1]) >= 2 && a[1][0] == '-' && strings.ContainsRune("qmABC", rune(a[1][1])) {
			// Only split a file after an otherwise complete context or limit query.
			if _, ok := streamStage(a[:len(a)-1]); ok {
				n = len(a) - 1
			}
		}
	case "zcat":
		n = 1
	case "gzip", "sed", "awk":
		n = 2
	case "jq":
		n = 3
	case "cat", "sort", "wc", "tail", "head", "cut":
		n = 1
		for n < len(a) && strings.HasPrefix(a[n], "-") && a[n] != "-" {
			flag := a[n]
			n++

			if flag == "--" {
				break
			}

			if a[0] == "sort" && (flag == "-t" || flag == "-k") || a[0] == "cut" && flag == "-c" || flag == "-n" && (a[0] == "head" || a[0] == "tail") || a[0] == "cut" && (flag == "-d" || flag == "-f") {
				n++
			}
		}
	default:
		return a, nil
	}

	if n >= len(a) {
		return a, nil
	}

	for _, v := range a[n:] {
		if strings.HasPrefix(v, "-") && v != "-" {
			return a, nil
		}
	}

	return a[:n], a[n:]
}

func parseRanges(spec string) ([][2]int, error) {
	var ranges [][2]int

	for _, pair := range strings.Split(spec, ",") {
		lo, hi, dash := strings.Cut(pair, "-")
		if !dash {
			hi = lo
		}

		if lo == "" && hi == "" {
			return nil, fmt.Errorf("empty field range")
		}

		if lo == "" {
			lo = "1"
		}

		l, e := strconv.Atoi(lo)
		h := int(^uint(0) >> 1)

		if hi != "" {
			var err error

			h, err = strconv.Atoi(hi)
			if err != nil {
				return nil, err
			}
		}

		if e != nil || l < 1 || h < l {
			return nil, fmt.Errorf("invalid field range %q", pair)
		}

		ranges = append(ranges, [2]int{l, h})
	}

	return ranges, nil
}
