package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Translate the common BRE operators whose escaping differs from RE2.
func basicPattern(s string) (string, error) {
	var b strings.Builder

	class := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '[' {
			class = true
		}

		if c == ']' {
			class = false
		}

		if !class && c == '\\' && i+1 < len(s) {
			i++

			next := s[i]
			if next >= '1' && next <= '9' {
				return "", fmt.Errorf("grep backreferences require external grep")
			}

			if !strings.ContainsRune("+?|(){}", rune(next)) {
				b.WriteByte('\\')
			}

			b.WriteByte(next)

			continue
		}

		if !class && strings.ContainsRune("+?|(){}", rune(c)) {
			b.WriteByte('\\')
		}

		b.WriteByte(c)
	}

	return b.String(), nil
}

func grepOptions(args []string) (operation, bool, bool, error) {
	op := operation{Kind: "grep"}

	var flags string

	for len(args) > 0 && strings.HasPrefix(args[0], "-") && args[0] != "-" {
		flag := args[0]
		args = args[1:]

		if flag == "--" {
			break
		}

		if strings.Trim(flag[1:], "Fvic") != "" {
			return op, false, false, nil
		}

		flags += flag[1:]
	}

	if len(args) != 1 || strings.Contains(args[0], "\n") {
		return op, false, false, nil
	}

	op.Invert = strings.Contains(flags, "v")
	op.Pattern = args[0]
	fixed := strings.Contains(flags, "F")

	fold := strings.Contains(flags, "i")
	if !fixed || fold {
		pattern := op.Pattern
		if fixed {
			pattern = regexp.QuoteMeta(pattern)
		} else {
			var err error

			pattern, err = basicPattern(pattern)
			if err != nil {
				return op, false, false, err
			}
		}

		if fold {
			pattern = "(?i)" + pattern
		}

		if _, err := regexp.Compile(pattern); err != nil {
			return op, false, false, err
		}

		op.Regex = true
		op.Pattern = pattern
	}

	return op, strings.Contains(flags, "c"), true, nil
}

func cutOptions(args []string) (operation, bool, error) {
	op := operation{Kind: "cut", Delim: '\t'}

	var fields string

	for len(args) > 0 {
		flag := args[0]
		args = args[1:]

		if len(flag) < 2 || flag[0] != '-' || !strings.ContainsRune("df", rune(flag[1])) {
			return op, false, nil
		}

		value := flag[2:]
		if value == "" && len(args) > 0 {
			value, args = args[0], args[1:]
		}

		if flag[1] == 'd' {
			if len(value) != 1 || value == "\n" {
				return op, false, nil
			}

			op.Delim = value[0]
		} else {
			if fields != "" {
				return op, false, nil
			}

			fields = value
		}
	}

	if fields == "" || strings.Contains(fields, "-") {
		return op, false, nil
	}

	for _, part := range strings.Split(fields, ",") {
		n, err := strconv.Atoi(part)
		if err != nil || n <= 0 {
			return op, false, fmt.Errorf("expected a positive field number")
		}

		op.Fields = append(op.Fields, n)
	}

	slices.Sort(op.Fields)
	op.Fields = slices.Compact(op.Fields)

	return op, true, nil
}

func headLimit(a []string) (int, bool) {
	if len(a) == 0 || a[0] != "head" {
		return 0, false
	}

	var value string

	switch {
	case len(a) == 1:
		return 10, true
	case len(a) == 3 && a[1] == "-n":
		value = a[2]
	case len(a) == 2 && strings.HasPrefix(a[1], "-n"):
		value = a[1][2:]
	case len(a) == 2 && strings.HasPrefix(a[1], "-"):
		value = a[1][1:]
	default:
		return 0, false
	}

	n, err := strconv.Atoi(value)

	return n, err == nil && n >= 0
}
