package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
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
					if !ok || !interval().MatchString(bounds) {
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

var interval = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^((0|[1-9][0-9]*)(,(0|[1-9][0-9]*)?)?|,(0|[1-9][0-9]*))$`)
})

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

// GNU ERE repetition can be a literal or a lazy quantifier in Go.
var ereInterval = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^\{([0-9]+(,[0-9]*)?|,[0-9]*)\}`) })

func checkERE(s string) error {
	previous := false

	for len(s) > 0 {
		c := s[0]

		repeat := strings.ContainsRune("*?+", rune(c))
		switch c {
		case '[':
			_, rest, err := bracket(s[1:])
			if err != nil {
				return err
			}

			s = rest
		case '{':
			token := ereInterval().FindString(s)
			if token == "" {
				s = s[1:]
				break
			}

			if token[1] == ',' || !interval().MatchString(token[1:len(token)-1]) {
				return fmt.Errorf("unsupported ERE interval")
			}

			repeat = true
			s = s[len(token):]
		default:
			s = s[1:]
		}

		if repeat && previous {
			return fmt.Errorf("stacked ERE quantifiers")
		}

		previous = repeat
	}

	return nil
}

// For alternatives made of word characters, no shorter match can end at
// a word boundary inside the longest match. Keep native -wo extraction.
var wordAlternatives = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^\w+(\|\w+)*$`)
})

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
			if err := checkERE(pattern); err != nil {
				return op, false, false, err
			}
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

		// A longer match may fail the word boundary where a shorter one
		// succeeds. Check both boundaries during matching, before RE2
		// commits to a span. Extracting only the match needs system grep
		// for regexes because the wrapper consumes adjacent separators.
		if op.Word && !fixed && regexp.QuoteMeta(pattern) != pattern && !wordAlternatives().MatchString(pattern) {
			if op.Only && !strings.Contains(flags, "c") {
				return op, false, false, nil
			}

			pattern = `(?:^|[^[:alnum:]_])(?:` + pattern + `)(?:$|[^[:alnum:]_])`
			op.Word = false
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

		if flag == "-s" {
			op.Suppress = true
			continue
		}

		if strings.HasPrefix(flag, "-c") && len(args) <= 1 && fields == "" && !op.Suppress && op.Delim == '\t' {
			spec := flag[2:]
			if spec == "" && len(args) == 1 {
				spec = args[0]
			} else if len(args) != 0 {
				return op, false, nil
			}

			ranges, err := parseRanges(spec)

			return operation{Kind: "chars", Ranges: ranges}, err == nil, nil
		}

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

var keySpec = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^([1-9][0-9]*)([nr]*)(?:,([1-9][0-9]*)([nr]*))?$`) })
var printField = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^\s*\{\s*print\s*\$(0|[1-9][0-9]*)\s*;?\s*\}\s*$`) })

func sortOptions(args []string) (plan, bool) {
	p := plan{Sink: "keysort"}
	flags := ""

	var specs []string

	for len(args) > 0 {
		arg := args[0]
		args = args[1:]

		if len(arg) < 2 || arg[0] != '-' {
			return plan{}, false
		}

		if strings.Trim(arg[1:], "nr") == "" {
			flags += arg[1:]
			continue
		}

		value := arg[2:]
		if value == "" && len(args) > 0 {
			value, args = args[0], args[1:]
		}

		switch arg[1] {
		case 't':
			if len(value) != 1 || p.Separator != "" || value == "\n" {
				return plan{}, false
			}

			p.Separator = value
		case 'k':
			specs = append(specs, value)
		default:
			return plan{}, false
		}
	}

	for _, spec := range specs {
		m := keySpec().FindStringSubmatch(spec)
		if m == nil {
			return plan{}, false
		}

		first, err := strconv.Atoi(m[1])
		if err != nil {
			return plan{}, false
		}

		last := 0
		if m[3] != "" {
			last, err = strconv.Atoi(m[3])
			if err != nil || last < first {
				return plan{}, false
			}
		}

		mods := m[2] + m[4]
		if mods == "" {
			mods = flags
		}

		p.SortKeys = append(p.SortKeys, sortKey{first, last, strings.Contains(mods, "n"), strings.Contains(mods, "r")})
	}

	if strings.Contains(flags, "r") {
		p.Mode = "-r"
	}

	return p, len(specs) > 0
}

func streamStage(a []string) (plan, bool) {
	p := plan{Labels: []string{a[0]}}
	switch {
	case slices.Equal(a, []string{"zcat"}) || slices.Equal(a, []string{"gzip", "-dc"}) || slices.Equal(a, []string{"gzip", "-cd"}):
		p.Sink = "gzip"
	case a[0] == "wc" && len(a) > 1:
		p.Sink = "wc"

		for _, arg := range a[1:] {
			if len(arg) < 2 || arg[0] != '-' || strings.Trim(arg[1:], "lwc") != "" {
				return plan{}, false
			}

			for _, r := range arg[1:] {
				if !strings.ContainsRune(p.Mode, r) {
					p.Mode += string(r)
				}
			}
		}
	case a[0] == "tr" && len(a) == 3 && a[1] == "-d":
		p.Sink = "delete"

		s := a[2]
		switch s {
		case "[:digit:]":
			s = "0-9"
		case "[:lower:]":
			s = "a-z"
		case "[:upper:]":
			s = "A-Z"
		case "[:alpha:]":
			s = "a-zA-Z"
		case "[:alnum:]":
			s = "a-zA-Z0-9"
		case "[:blank:]":
			s = " \t"
		case "[:space:]":
			s = " \t\n\v\f\r"
		}

		if strings.ContainsAny(s, "[]\\") || strings.HasPrefix(s, "-") {
			return plan{}, false
		}

		for i := 0; i < len(s); i++ {
			if s[i] >= 128 {
				return plan{}, false
			}

			end := s[i]
			if i+2 < len(s) && s[i+1] == '-' {
				end = s[i+2]
				if end < s[i] || end >= 128 {
					return plan{}, false
				}
			}

			for c := s[i]; c <= end; c++ {
				p.Mode += string(c)
			}

			if i+2 < len(s) && s[i+1] == '-' {
				i += 2
			}
		}
	case a[0] == "sed" && len(a) == 2:
		parts := strings.Split(a[1], "/")
		if len(parts) != 4 || parts[0] != "s" || parts[1] == "" || strings.ContainsAny(parts[1], ".[]^$*\\\n") || strings.ContainsAny(parts[2], "&\\\n") || (parts[3] != "" && parts[3] != "g") {
			return plan{}, false
		}

		p.Sink, p.Mode, p.Separator, p.N = "sed", parts[1], parts[2], 1
		if parts[3] == "g" {
			p.N = -1
		}
	case a[0] == "grep" && len(a) >= 3:
		arg := a[1]
		if len(arg) < 2 || arg[0] != '-' || !strings.ContainsRune("qmABC", rune(arg[1])) {
			return plan{}, false
		}

		p.Sink, p.N = "context", -1
		args := a[2:]

		if arg == "-q" {
			p.Mode = "quiet"
		} else {
			value := arg[2:]
			if value == "" {
				value, args = args[0], args[1:]
			}

			n, e := strconv.Atoi(value)
			if e != nil || n < 0 || n > 1000000 {
				return plan{}, false
			}

			switch arg[1] {
			case 'm':
				p.N = n
			case 'A':
				p.After, p.Mode = n, "context"
			case 'B':
				p.Before, p.Mode = n, "context"
			case 'C':
				p.Before, p.After, p.Mode = n, n, "context"
			default:
				return plan{}, false
			}
		}

		op, count, ok, err := grepOptions(args)
		if !ok || err != nil || count || op.Number || op.Word || op.Only {
			return plan{}, false
		}

		p.Ops = []operation{op}
	default:
		return plan{}, false
	}

	return p, true
}
