package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/itchyny/gojq"
)

type operation struct {
	Kind, Pattern string
	Delim         byte
	Field         int
}

// Recognize only simple keys and unescaped literal strings.
var selectField = regexp.MustCompile(`^\s*select\s*\(\s*\.([a-zA-Z_][a-zA-Z_0-9]*)\s*==\s*"([a-zA-Z0-9_ .-]*)"\s*\)\s*\|\s*\.([a-zA-Z_][a-zA-Z_0-9]*)\s*$`)

type pipeline struct {
	Stages                                     []plan
	JSON, Fast, Frequency, External, Text, Cut bool
}

type plan struct {
	Args                            []string
	Labels                          []string
	MatchKey, MatchValue, OutputKey string
	JSON, Raw                       bool
	Query                           string
	Ops                             []operation
	Sink                            string
}

func (p pipeline) Supervised() bool {
	return p.External || len(p.Stages) > 1
}

func (p *pipeline) appendStage(stage plan) {
	if len(stage.Labels) == 0 {
		return
	}

	p.JSON = p.JSON || stage.JSON
	p.Fast = p.Fast || stage.MatchKey != ""
	p.Frequency = p.Frequency || stage.Sink == "freq"
	p.Text = p.Text || (!stage.JSON && len(stage.Args) == 0)
	p.External = p.External || len(stage.Args) > 0
	p.Stages = append(p.Stages, stage)
}

func jsonStage(flag, query string) (plan, error) {
	q, err := gojq.Parse(query)
	if err != nil {
		return plan{}, err
	}

	if _, err := gojq.Compile(q); err != nil {
		return plan{}, err
	}

	stage := plan{JSON: true, Raw: flag == "-r", Query: query, Labels: []string{"jq (gojq)"}}
	if m := selectField.FindStringSubmatch(query); stage.Raw && m != nil {
		stage.MatchKey, stage.MatchValue, stage.OutputKey = m[1], m[2], m[3]
		stage.Labels[0] = "jq (specialized selector)"
	}

	return stage, nil
}

func isGrep(a []string) bool {
	return len(a) == 3 && a[0] == "grep" && (a[1] == "-F" || a[1] == "-vF") &&
		!strings.HasPrefix(a[2], "-") && !strings.Contains(a[2], "\n")
}

func isCut(a []string) bool {
	return len(a) == 5 && a[0] == "cut" && a[1] == "-d" && len(a[2]) == 1 &&
		a[2] != "\n" && a[3] == "-f"
}

func planCommands(cmds [][]string, external bool) (pipeline, error) {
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
		case isGrep(a):
			stage.Ops = append(stage.Ops, operation{Kind: a[1], Pattern: a[2]})
			stage.Labels = append(stage.Labels, "grep "+a[1])
		case isCut(a):
			n, err := strconv.Atoi(a[4])
			if err != nil || n < 1 || strconv.Itoa(n) != a[4] {
				return pipeline{}, fmt.Errorf("stage %d: expected a positive field number", i+1)
			}

			result.Cut = true

			stage.Ops = append(stage.Ops, operation{Kind: "cut", Delim: a[2][0], Field: n})
			stage.Labels = append(stage.Labels, "cut field "+a[4])
		case slices.Equal(a, []string{"wc", "-l"}):
			stage.Sink = "count"
			stage.Labels = append(stage.Labels, "count lines")

			flush()
		case slices.Equal(a, []string{"sort"}) && i+1 < len(cmds) && slices.Equal(cmds[i+1], []string{"uniq", "-c"}):
			stage.Sink = "freq"
			stage.Labels = append(stage.Labels, "hash counts + sort keys")

			flush()

			i++
		default:
			if !external {
				return pipeline{}, fmt.Errorf("stage %d (%q) needs --external for this command or its options", i+1, a[0])
			}

			flush()
			result.appendStage(plan{Args: a, Labels: []string{strconv.Quote(a[0])}})
		}
	}

	flush()

	return result, nil
}

func (p pipeline) UsesBytes() bool {
	for _, stage := range p.Stages {
		if stage.Raw || len(stage.Ops) > 0 {
			return true
		}
	}

	return false
}
