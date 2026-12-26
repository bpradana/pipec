package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/itchyny/gojq"
)

// Recognize only simple keys and unescaped literal strings.
var selectField = regexp.MustCompile(`^\s*select\s*\(\s*\.([a-zA-Z_][a-zA-Z_0-9]*)\s*==\s*"([a-zA-Z0-9_ .-]*)"\s*\)\s*\|\s*\.([a-zA-Z_][a-zA-Z_0-9]*)\s*$`)

func (p *pipeline) appendStage(stage plan) {
	if len(stage.Labels) == 0 {
		return
	}

	p.Stages = append(p.Stages, stage)
}

var arrayProjection = regexp.MustCompile(`^\[\s*\.[a-zA-Z_][a-zA-Z_0-9]*(?:\s*,\s*\.[a-zA-Z_][a-zA-Z_0-9]*)*\s*\]$`)

func jsonStage(flag, query string) (plan, error) {
	q, err := gojq.Parse(query)
	if err != nil {
		return plan{}, err
	}

	if _, err := gojq.Compile(q); err != nil {
		return plan{}, err
	}

	stage := plan{JSON: true, Raw: flag == "-r", Query: query, Labels: []string{"jq (gojq)"}}
	// Ignore redundant grouping only when it encloses the entire expression.
	for q.Term != nil && q.Term.Type == gojq.TermTypeQuery && len(q.Term.SuffixList) == 0 && len(q.FuncDefs) == 0 && len(q.Imports) == 0 && q.Meta == nil {
		q = q.Term.Query
		query = q.String()
	}

	if arrayProjection.MatchString(query) {
		for _, field := range strings.Split(strings.Trim(query, "[]"), ",") {
			stage.ArrayFields = append(stage.ArrayFields, strings.TrimSpace(field)[1:])
		}

		stage.Labels[0] = "jq (array projection)"
	}

	if m := selectField.FindStringSubmatch(query); stage.Raw && m != nil {
		stage.MatchKey, stage.MatchValue, stage.OutputKey = m[1], m[2], m[3]
		stage.Labels[0] = "jq (specialized selector)"
	}

	return stage, nil
}

func planCommands(cmds [][]string, external bool) (pipeline, error) {
	// Remove identity stages before matching adjacent operators.
	if len(cmds) > 1 {
		cmds = slices.DeleteFunc(cmds, func(args []string) bool { return slices.Equal(args, []string{"cat"}) })
		if len(cmds) == 0 {
			cmds = [][]string{{"cat"}}
		}
	}

	var (
		result pipeline
		stage  plan
	)

	flush := func() {
		result.appendStage(stage)
		stage = plan{}
	}

	for i := 0; i < len(cmds); i++ {
		a := cmds[i]

		limit, isHead := headLimit(a)
		switch {
		case a[0] == "":
			return pipeline{}, fmt.Errorf("empty command at stage %d", i+1)
		case len(a) == 3 && a[0] == "jq" && (a[1] == "-r" || a[1] == "-c"):
			flush()

			next, err := jsonStage(a[1], a[2])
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
			op, count, ok, err := grepOptions(a[1:])
			if err != nil {
				return pipeline{}, fmt.Errorf("stage %d: %w", i+1, err)
			}

			if !ok {
				break
			}

			stage.Ops = append(stage.Ops, op)
			stage.Labels = append(stage.Labels, "grep")

			stage.CheckMatches = i == len(cmds)-1
			if count {
				stage.Sink = "count"
				stage.Labels = append(stage.Labels, "count matches")

				flush()
			}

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
			stage.Labels = append(stage.Labels, fmt.Sprintf("cut %v", op.Fields))

			continue
		case isHead:
			stage.Sink = "head"
			stage.N = limit
			stage.Labels = append(stage.Labels, fmt.Sprintf("head %d", limit))

			flush()

			continue
		case slices.Equal(a, []string{"wc", "-l"}):
			stage.Sink = "count"
			stage.Labels = append(stage.Labels, "count lines")

			flush()

			continue
		case slices.Equal(a, []string{"sort"}) && i+1 < len(cmds) && slices.Equal(cmds[i+1], []string{"uniq", "-c"}):
			if n, ok := topLimit(cmds[i:]); ok {
				stage.Sink = "top"
				stage.N = n
				stage.Labels = append(stage.Labels, fmt.Sprintf("hash counts + top %d (bounded heap)", n))
				i += 2
			} else {
				stage.Sink = "freq"
				stage.Labels = append(stage.Labels, "hash counts + sort keys")
			}

			flush()

			i++

			continue
		case slices.Equal(a, []string{"sort", "-u"}):
			stage.Sink = "unique"
			stage.Labels = append(stage.Labels, "sort unique")

			flush()

			continue
		case slices.Equal(a, []string{"sort", "-rn"}) || slices.Equal(a, []string{"sort", "-nr"}):
			stage.Sink = "numeric"
			stage.Labels = append(stage.Labels, "numeric sort descending")

			flush()

			continue
		}

		if !external {
			return pipeline{}, fmt.Errorf("stage %d (%q) needs --external for this command or its options", i+1, a[0])
		}

		flush()
		result.appendStage(plan{Args: a, Labels: []string{strconv.Quote(a[0])}})
	}

	flush()

	return result, nil
}

func topLimit(cmds [][]string) (int, bool) {
	if len(cmds) < 4 || (!slices.Equal(cmds[2], []string{"sort", "-rn"}) && !slices.Equal(cmds[2], []string{"sort", "-nr"})) {
		return 0, false
	}

	return headLimit(cmds[3])
}
