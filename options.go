package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Translate BRE tokens explicitly. Passing an arbitrary escape to RE2 can
// change both its meaning (e.g. \d) and the interpretation of later tokens.
func basicPattern(s string) (string, error) {
	var b strings.Builder

	start, repeatable := true, false

	for len(s) > 0 {
		c := s[0]
		s = s[1:]

		switch c {
		case '[':
			class, rest, err := bracket(s)
			if err != nil {
				return "", err
			}

			b.WriteString(class)

			s = rest
		case '^':
			if start {
				b.WriteByte('^')

				start, repeatable = false, false

				continue
			}

			b.WriteString(`\^`)
		case '$':
			if s == "" || strings.HasPrefix(s, `\)`) || strings.HasPrefix(s, `\|`) {
				b.WriteByte('$')

				start, repeatable = false, false

				continue
			}

			b.WriteString(`\$`)
		case '*':
			if !repeatable {
				return "", fmt.Errorf("unexpected grep repetition *")
			}

			b.WriteByte('*')

			repeatable = false

			continue
		case '\\':
			if s == "" {
				return "", fmt.Errorf("trailing backslash in grep pattern")
			}

			c, s = s[0], s[1:]
			switch c {
			case '(', '|':
				b.WriteByte(c)

				start, repeatable = true, false

				continue
			case ')':
				b.WriteByte(c)
			case '+', '?', '{':
				if !repeatable {
					return "", fmt.Errorf("unexpected grep repetition \\%c", c)
				}

				if c == '{' {
					bounds, rest, ok := strings.Cut(s, `\}`)
					if !ok || !interval.MatchString(bounds) {
						return "", fmt.Errorf("unsupported grep interval")
					}

					if bounds[0] == ',' {
						bounds = "0" + bounds
					}

					b.WriteString("{" + bounds + "}")

					s = rest
				} else {
					b.WriteByte(c)
				}

				repeatable = false

				continue
			case 'b', 'B':
				b.WriteByte('\\')
				b.WriteByte(c)

				start, repeatable = false, false

				continue
			case 'w', 'W':
				b.WriteByte('\\')
				b.WriteByte(c)
			case 's':
				b.WriteString("[[:space:]]")
			case 'S':
				b.WriteString("[^[:space:]]")
			case '<', '>', '`', '\'', '1', '2', '3', '4', '5', '6', '7', '8', '9':
				return "", fmt.Errorf("unsupported grep escape \\%c, use --external with /usr/bin/grep", c)
			default:
				if strings.ContainsRune(`\.^$*[]}`, rune(c)) {
					b.WriteByte('\\')
				}

				b.WriteByte(c)
			}
		default:
			if strings.ContainsRune("+?|(){}", rune(c)) {
				b.WriteByte('\\')
			}

			b.WriteByte(c)
		}

		start, repeatable = false, true
	}

	return b.String(), nil
}

var interval = regexp.MustCompile(`^((0|[1-9][0-9]*)(,(0|[1-9][0-9]*)?)?|,(0|[1-9][0-9]*))$`)

// A leading ] is literal. Only a POSIX character class can contain another
// closing bracket. Backslashes in GNU grep brackets are ordinary characters.
func bracket(s string) (string, string, error) {
	var b strings.Builder

	b.WriteByte('[')

	if strings.HasPrefix(s, "^") {
		b.WriteByte('^')

		s = s[1:]
	}

	if strings.HasPrefix(s, "]") {
		b.WriteByte(']')

		s = s[1:]
	}

	for len(s) > 0 {
		switch {
		case s[0] == ']':
			b.WriteByte(']')
			return b.String(), s[1:], nil
		case strings.HasPrefix(s, "[.") || strings.HasPrefix(s, "[="):
			return "", "", fmt.Errorf("grep collating and equivalence classes require external grep")
		case strings.HasPrefix(s, "[:"):
			name, rest, ok := strings.Cut(s[2:], ":]")
			if !ok || strings.Trim(name, "abcdefghijklmnopqrstuvwxyz") != "" {
				return "", "", fmt.Errorf("invalid grep character class")
			}

			b.WriteString("[:" + name + ":]")

			s = rest

			continue
		case s[0] == '\\':
			b.WriteByte('\\')
		}

		b.WriteByte(s[0])
		s = s[1:]
	}

	return "", "", fmt.Errorf("unclosed grep bracket expression")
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

		if strings.Trim(flag[1:], "FEGvicown") != "" {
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
	op.Only, op.Word, op.Number = strings.Contains(flags, "o"), strings.Contains(flags, "w"), strings.Contains(flags, "n")

	extended := strings.Contains(flags, "E")
	if strings.Count(flags, "F")+strings.Count(flags, "E")+strings.Count(flags, "G") > 1 {
		return op, false, false, fmt.Errorf("conflicting grep matchers")
	}

	if !fixed || fold || op.Only || op.Word {
		pattern := op.Pattern
		if fixed {
			pattern = regexp.QuoteMeta(pattern)
		} else if extended {
			// RE2-specific escapes and group extensions must not change ERE semantics.
			if strings.Contains(pattern, "(?") || strings.ContainsAny(pattern, "\\") || strings.Contains(pattern, "[.") || strings.Contains(pattern, "[=") {
				return op, false, false, fmt.Errorf("unsupported extended grep pattern")
			}
		} else {
			var err error

			pattern, err = basicPattern(pattern)
			if err != nil {
				return op, false, false, err
			}
		}

		if fold {
			// Unicode simple folding includes the Kelvin sign and long s.
			// Keep ASCII literal searches consistent with grep in the C locale.
			if regexp.QuoteMeta(pattern) == pattern {
				pattern = strings.NewReplacer("k", "(?-i:[Kk])", "K", "(?-i:[Kk])", "s", "(?-i:[Ss])", "S", "(?-i:[Ss])").Replace(pattern)
			}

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

	if strings.Contains(fields, "-") {
		ranges, err := parseRanges(fields)
		op.Ranges = ranges

		return op, err == nil, err
	}

	if fields == "" {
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

	if strings.HasPrefix(value, "+") {
		return 0, false
	}

	n, err := strconv.Atoi(value)

	return n, err == nil && n >= 0
}
