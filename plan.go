package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/itchyny/gojq"
)

// Recognize only simple keys and unescaped literal strings.
var selectField = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^\s*select\s*\(\s*\.([a-zA-Z_][a-zA-Z_0-9]*)\s*([!=]=)\s*"([a-zA-Z0-9_ .-]*)"\s*\)\s*(?:\|\s*\.([a-zA-Z_][a-zA-Z_0-9]*)\s*)?$`)
})

func (p *pipeline) appendStage(stage plan) {
	if len(stage.Labels) == 0 {
		return
	}

	p.Stages = append(p.Stages, stage)
}

var arrayProjection = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^\[\s*\.[a-zA-Z_][a-zA-Z_0-9]*(?:\s*,\s*\.[a-zA-Z_][a-zA-Z_0-9]*)*\s*\]$`)
})

var objectProjection = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^\{\s*[a-zA-Z_][a-zA-Z_0-9]*(?:\s*,\s*[a-zA-Z_][a-zA-Z_0-9]*)*\s*\}$`)
})

var scalarQuery = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^(?:length|type|\.[A-Za-z_][A-Za-z_0-9]*\s*\+\s*[0-9]+)$`)
})

func jsonStage(flag, query string) (plan, error) {
	q, err := gojq.Parse(query)
	if err != nil {
		return plan{}, err
	}

	if _, err := gojq.Compile(q); err != nil {
		return plan{}, err
	}

	stage := plan{JSON: true, Raw: flag == "-r" || flag == "-rc", Pretty: flag == "-pretty" || flag == "-r", Query: query, Labels: []string{"jq (gojq)"}}
	// Ignore redundant grouping only when it encloses the entire expression.
	for q.Term != nil && q.Term.Type == gojq.TermTypeQuery && len(q.Term.SuffixList) == 0 && len(q.FuncDefs) == 0 && len(q.Imports) == 0 && q.Meta == nil {
		q = q.Term.Query
		query = q.String()
	}

	query = strings.TrimSpace(query)
	if objectProjection().MatchString(query) {
		for _, field := range strings.Split(strings.Trim(query, "{}"), ",") {
			name := strings.TrimSpace(field)
			if !slices.Contains(stage.ObjectFields, name) {
				stage.ObjectFields = append(stage.ObjectFields, name)
			}
		}

		stage.Labels[0] = "jq (object projection)"
	}

	if arrayProjection().MatchString(query) {
		for _, field := range strings.Split(strings.Trim(query, "[]"), ",") {
			stage.ArrayFields = append(stage.ArrayFields, strings.TrimSpace(field)[1:])
		}

		stage.Labels[0] = "jq (array projection)"
	}

	if m := selectField().FindStringSubmatch(query); m != nil {
		stage.MatchKey, stage.MatchValue, stage.OutputKey = m[1], m[3], m[4]

		stage.NotEqual = m[2] == "!="
		stage.Labels[0] = "jq (specialized selector)"
	}

	if stage.MatchKey == "" && len(stage.ObjectFields)+len(stage.ArrayFields) == 0 && !projection().MatchString(query) && !simpleIterator().MatchString(query) && !scalarQuery().MatchString(query) {
		return plan{}, fmt.Errorf("jq query requires installed jq to preserve object order")
	}

	stage.Query = query

	return stage, nil
}

func fallbackReason(args []string) string {
	if strings.Contains(args[0], "/") {
		return "explicit executable path"
	}

	if !nativeName(args[0]) {
		return "no native implementation"
	}

	if args[0] == "jq" {
		return "unsupported jq query or options"
	}

	if len(args) > 1 && strings.HasPrefix(args[1], "-") && len(args[1]) > 1 && args[1][1] != '-' {
		c := args[1][1]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			return "unsupported option combination starting with " + args[1][:2]
		}
	}

	return "unsupported arguments"
}

func planCommands(cmds [][]string, external bool) (pipeline, error) {
	return planLocale(cmds, external, byteOrder())
}

func planLocale(cmds [][]string, external, byteSort bool) (pipeline, error) {
	if len(cmds) == 0 {
		return pipeline{}, fmt.Errorf("empty pipeline")
	}

	original := make([][]string, len(cmds))
	copy(original, cmds)

	for i, a := range cmds {
		cmds[i] = canonical(a)
	}

	source := cmds[0][0]

	var inputs []string

	var countOperand string

	{
		first, files := splitFiles(cmds[0])
		if len(files) > 0 {
			// Only take file operands when the remaining command is native.
			if _, err := planLocale([][]string{first}, false, true); err == nil && (len(files) == 1 || first[0] == "cat" || first[0] == "sort" || first[0] == "jq") {
				cmds[0], inputs = first, files
				if first[0] == "wc" {
					countOperand = files[0]
				}

				if first[0] == "cat" || first[0] == "sort" && !byteSort {
					original[0] = first
				}
			}
		}
	}
	// A trailing cat still determines whether grep is the final command.
	finalGrep := len(cmds) > 0 && cmds[len(cmds)-1][0] == "grep"

	// Remove identity stages before matching adjacent operators.
	if len(cmds) > 1 {
		original = slices.DeleteFunc(original, func(args []string) bool { return slices.Equal(args, []string{"cat"}) })

		cmds = slices.DeleteFunc(cmds, func(args []string) bool { return slices.Equal(args, []string{"cat"}) })
		if len(cmds) == 0 {
			cmds = [][]string{{"cat"}}
			original = cmds
		}
	}

	var (
		result pipeline
		stage  plan
	)

	result.Inputs = inputs
	result.SortInput = source == "sort"
	result.CatInput = source == "cat"

	result.Records = slices.Contains([]string{"sort", "uniq", "grep", "cut", "awk", "sed", "head", "tail", "jq"}, source) || source == "wc" && slices.Equal(cmds[0], []string{"wc", "-l"})
	if (source == "head" || source == "tail") && len(cmds[0]) > 1 && (strings.HasPrefix(cmds[0][1], "-c") || strings.HasPrefix(cmds[0][1], "--bytes")) {
		result.Records = false
	}

	flush := func() {
		result.appendStage(stage)
		stage = plan{}
	}

	for i := 0; i < len(cmds); i++ {
		a := cmds[i]

		if !slices.Equal(a, []string{"wc", "-l"}) {
			if direct, ok := streamStage(a); ok {
				if direct.Sink == "sed" || (direct.Sink == "delete" && !strings.Contains(direct.Mode, "\n") && (len(stage.Ops) > 0 || i+1 < len(cmds))) {
					op := operation{Kind: direct.Sink, Pattern: direct.Mode, Replacement: direct.Separator, Global: direct.N < 0}
					// Repeating an idempotent substitution cannot introduce another match.
					if len(stage.Ops) > 0 && op.Kind == "sed" && op.Global && len(op.Pattern) == 1 && !strings.Contains(op.Replacement, op.Pattern) {
						last := stage.Ops[len(stage.Ops)-1]
						if last.Kind == op.Kind && last.Global && last.Pattern == op.Pattern && last.Replacement == op.Replacement {
							continue
						}
					}

					stage.Ops = append(stage.Ops, op)
					stage.Labels = append(stage.Labels, a[0])

					continue
				}

				flush()

				if i == 0 && a[0] == "wc" {
					direct.CountName = countOperand
				}

				direct.CheckMatches = finalGrep && i == len(cmds)-1
				result.appendStage(direct)

				continue
			}
		}

		reason := fallbackReason(original[i])

		limit, isHead := headLimit(a)
		switch {
		case a[0] == "sort" && !byteSort:
			reason = "sort requires caller locale"
		case a[0] == "":
			return pipeline{}, fmt.Errorf("empty command at stage %d", i+1)
		case len(a) == 3 && a[0] == "jq" && (a[1] == "-r" || a[1] == "-c" || a[1] == "-pretty" || a[1] == "-rc"):
			flush()

			next, err := jsonStage(a[1], a[2])
			if external && err != nil {
				if strings.Contains(err.Error(), "object order") {
					reason = err.Error()
				}

				break
			}

			if err != nil {
				return pipeline{}, fmt.Errorf("stage %d: %w", i+1, err)
			}

			stage = next

			continue
		case slices.Equal(a, []string{"cat"}):
			// A bare stdin-to-stdout copy is the identity, including for binary input.
			if len(cmds) == 1 {
				stage.Labels = []string{"copy"}
			}

			continue
		case slices.Equal(a, []string{"tr", "a-z", "A-Z"}) || slices.Equal(a, []string{"tr", "A-Z", "a-z"}):
			stage.Ops = append(stage.Ops, operation{Kind: "tr", Delim: a[2][0]})
			stage.Labels = append(stage.Labels, "tr ASCII "+a[2])

			continue
		case a[0] == "grep":
			if len(a) == 1 {
				return pipeline{}, fmt.Errorf("stage %d: grep needs a pattern", i+1)
			}

			op, count, ok, err := grepOptions(a[1:])
			if err != nil && external {
				if err.Error() == "unsupported ERE interval" || err.Error() == "stacked ERE quantifiers" || err.Error() == "unsupported extended grep pattern" {
					reason = err.Error()
				}

				break
			}

			if err != nil {
				return pipeline{}, fmt.Errorf("stage %d: %w", i+1, err)
			}

			if !ok {
				break
			}

			if count {
				op.Only, op.Number = false, false
			}

			if op.Only || op.Number {
				flush()
			}

			stage.Ops = append(stage.Ops, op)
			stage.Labels = append(stage.Labels, "grep")

			stage.CheckMatches = finalGrep && i == len(cmds)-1

			if op.Only || op.Number {
				flush()
			}

			if count {
				stage.Sink = "count"
				stage.Labels = append(stage.Labels, "count matches")

				flush()
			}

			continue
		case a[0] == "awk" && len(a) == 2:
			m := printField().FindStringSubmatch(a[1])
			if m == nil {
				break
			}

			n, e := strconv.Atoi(m[1])
			if e != nil || n > 1000000 {
				break
			}

			stage.Ops = append(stage.Ops, operation{Kind: "awk", Fields: []int{n}})
			stage.Labels = append(stage.Labels, "awk field "+m[1])

			continue
		case a[0] == "cut":
			op, ok, err := cutOptions(a[1:])
			if err != nil {
				return pipeline{}, fmt.Errorf("stage %d: %w", i+1, err)
			}

			if !ok {
				break
			}

			stage.Ops = append(stage.Ops, op)
			stage.Labels = append(stage.Labels, "cut "+strings.Join(a[1:], " "))

			continue
		case a[0] == "tail":
			n, ok := headLimit(append([]string{"head"}, a[1:]...))
			if !ok {
				break
			}

			stage.Sink, stage.N = "tail", n
			stage.Labels = append(stage.Labels, fmt.Sprintf("tail %d", n))

			flush()

			continue
		case isHead:
			stage.Sink = "head"
			stage.N = limit
			stage.Labels = append(stage.Labels, fmt.Sprintf("head %d", limit))

			flush()

			continue
		case slices.Equal(a, []string{"wc", "-l"}):
			if i == 0 {
				stage.CountName = countOperand
			}
			// Record projections and ASCII translation preserve cardinality.
			// Unlike wc, cut and sort terminate a partial last record.
			for len(stage.Ops) > 0 {
				last := stage.Ops[len(stage.Ops)-1]
				if last.Suppress || last.Kind != "cut" && last.Kind != "tr" {
					break
				}

				stage.CountRecords = stage.CountRecords || last.Kind == "cut"
				stage.Ops = stage.Ops[:len(stage.Ops)-1]
				stage.Labels = stage.Labels[:len(stage.Labels)-1]
			}

			stage.Sink = "count"
			if stage.CountRecords {
				stage.Labels = append(stage.Labels, "count records without ordering or projection")
			} else {
				stage.Labels = append(stage.Labels, "count lines")
			}

			flush()

			continue
		case slices.Equal(a, []string{"sort"}) && i+1 < len(cmds) && slices.Equal(cmds[i+1], []string{"uniq", "-c"}):
			if len(cmds) > i+2 && (slices.Equal(cmds[i+2], []string{"sort", "-rn"}) || slices.Equal(cmds[i+2], []string{"sort", "-nr"})) {
				stage.Sink = "top"
				stage.AllRanks = true

				i += 2
				if i+1 < len(cmds) {
					if n, ok := headLimit(cmds[i+1]); ok {
						stage.AllRanks = false
						stage.N = n
						i++
					}
				}

				if stage.AllRanks {
					stage.Labels = append(stage.Labels, "hash counts + rank distinct keys")
				} else {
					stage.Labels = append(stage.Labels, fmt.Sprintf("hash counts + top %d (bounded heap)", stage.N))
				}
			} else {
				stage.Sink = "freq"
				stage.Labels = append(stage.Labels, "hash counts + sort keys")
				i++
			}

			flush()

			continue
		case slices.Equal(a, []string{"sort", "-u"}):
			stage.Sink = "unique"
			stage.Labels = append(stage.Labels, "sort unique")

			flush()

			continue
		case a[0] == "uniq" && (len(a) == 1 || len(a) == 2 && slices.Contains([]string{"-c", "-d", "-u"}, a[1])):
			stage.Sink = "uniq"
			if len(a) > 1 {
				stage.Mode = a[1]
			}

			stage.Labels = append(stage.Labels, strings.Join(a, " "))

			flush()

			continue
		case a[0] == "sort" && (len(a) == 1 || len(a) == 2 && slices.Contains([]string{"-r", "-n", "-rn", "-nr"}, a[1])):
			if i+1 < len(cmds) && slices.Equal(cmds[i+1], []string{"wc", "-l"}) {
				stage.CountRecords = true

				continue
			}

			stage.Sink = "sort"
			if len(a) > 1 {
				stage.Mode = a[1]
			}

			if strings.Contains(stage.Mode, "n") {
				stage.Sink = "numeric"
			}

			stage.Labels = append(stage.Labels, strings.Join(a, " "))

			if i+1 < len(cmds) && len(cmds[i+1]) > 0 {
				next := cmds[i+1]

				tail := next[0] == "tail"
				if tail {
					next = append([]string{"head"}, next[1:]...)
				}

				if n, ok := headLimit(next); ok {
					if stage.Sink == "numeric" {
						stage.Sink = "numericTop"
					} else {
						stage.Sink = "lexTop"
					}

					stage.N, stage.LastK = n, tail
					stage.Labels = append(stage.Labels, fmt.Sprintf("%s %d (bounded heap)", cmds[i+1][0], n))
					i++
				}
			}

			flush()

			continue
		case a[0] == "sort":
			keyed, ok := sortOptions(a[1:])
			if !ok {
				break
			}

			stage.Sink, stage.SortKeys, stage.Separator, stage.Mode = keyed.Sink, keyed.SortKeys, keyed.Separator, keyed.Mode
			stage.Labels = append(stage.Labels, "sort by field")

			if i+1 < len(cmds) {
				if n, ok := headLimit(cmds[i+1]); ok {
					stage.Sink, stage.N = "keyTop", n
					stage.Labels = append(stage.Labels, fmt.Sprintf("head %d (bounded heap)", n))
					i++
				}
			}

			flush()

			continue
		}

		if !external {
			return pipeline{}, fmt.Errorf("stage %d: unsupported native command or arguments %q", i+1, original[i])
		}

		flush()
		result.appendStage(plan{Reason: reason, Args: original[i], CLocale: useCLocale(a[0]), Labels: []string{strconv.Quote(a[0])}})
	}

	flush()

	return result, nil
}
