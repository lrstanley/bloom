// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"context"
	"maps"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/input/editor"
)

// rulesText is in a language that only this program has, for the alerts of a server.
const rulesText = `// Who is told, and when. This program checks the names as they're typed.

let ops = "#ops-alerts"
let owners = "@payments"

alert disk-almost-full {
  when disk.used > 90%
  for 5m
  notify ops
  color #e0af68
}

alert payments-slow {
  when http.latency > 700ms
  for 2m
  notify owners
  color #f7768e
}

alert queue-stuck {
  when queue.lenght > 1000
  for 10m
  notify opps
  color #7dcfff
}
`

// rulesLanguage is how the language is written, which is all it takes to highlight it.
var rulesLanguage = &lang.Language{
	Name: "rules", Files: []string{"*.rules"},
	LineComment: "//", NameChars: "-.", Indent: "  ",
	Strings:  []lang.String{{Open: `"`, Close: `"`}},
	Keywords: "let alert when for notify color", NameTypes: "alert",
}

// metrics are what the rules can be about.
var metrics = map[string]string{
	"disk.used":    "How much of the disk is full, in percent.",
	"disk.reads":   "How often the disk is read, per second.",
	"http.latency": "How long the slowest of 100 requests takes.",
	"http.errors":  "How many requests fail, in percent.",
	"queue.length": "How many jobs wait for a worker.",
	"queue.age":    "How long the oldest job has been waiting.",
}

// rulesAssist knows the language. It runs in this program, so it needs no server.
func rulesAssist() editor.Assist {
	return editor.Assist{Check: checkRules, Tokens: ruleTokens, Complete: completeRules, Hover: explainRules, Definition: findRule, Triggers: "."}
}

// ruleNames returns where each name that's set with let is.
func ruleNames(d editor.Doc) map[string]bloom.Pos {
	names := map[string]bloom.Pos{}
	for i, line := range d.Text.Lines() {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "let" {
			names[f[1]] = bloom.Pos{Line: i, Col: strings.Index(line, f[1])}
		}
	}
	return names
}

func checkRules(_ context.Context, d editor.Doc) (out []code.Diagnostic, _ error) {
	names := ruleNames(d)
	for i, line := range d.Text.Lines() {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		var problem string
		switch _, metric := metrics[f[1]]; {
		case f[0] == "when" && !metric:
			problem = "there's no metric " + f[1]
		case f[0] == "notify" && names[f[1]] == bloom.Pos{}:
			problem = f[1] + " isn't set with let"
		default:
			continue
		}
		at := strings.Index(line, f[1])
		out = append(out, code.Diagnostic{
			From: bloom.Pos{Line: i, Col: at}, To: bloom.Pos{Line: i, Col: at + len(f[1])},
			Tone: style.Danger, Message: problem, Source: "rules",
		})
	}
	return out, nil
}

// ruleTokens says which words are metrics, which the language's own words don't tell.
func ruleTokens(_ context.Context, d editor.Doc) ([][]syntax.Token, error) {
	out := make([][]syntax.Token, d.Text.Len())
	for i, line := range d.Text.Lines() {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "when" && metrics[f[1]] != "" {
			at := strings.Index(line, f[1])
			out[i] = []syntax.Token{{Start: at, End: at + len(f[1]), Kind: syntax.Function}}
		}
	}
	return out, nil
}

func completeRules(_ context.Context, d editor.Doc, _ string) (out []editor.Completion, _ error) {
	before, _ := d.Line()
	f := strings.Fields(before)
	switch {
	case len(f) == 0 || len(f) == 1 && !strings.HasSuffix(before, " "):
		for word := range strings.FieldsSeq(rulesLanguage.Keywords) {
			out = append(out, editor.Completion{Label: word, Kind: syntax.Keyword})
		}
	case f[0] == "when":
		// The names have a dot in them, so what's typed of one is more than a word.
		from := bloom.Pos{Line: d.At.Line, Col: strings.LastIndex(before, " ") + 1}
		group, _, dotted := strings.Cut(before[from.Col:], ".")
		for _, name := range slices.Sorted(maps.Keys(metrics)) {
			c := editor.Completion{Label: name, Doc: metrics[name], Kind: syntax.Function, Insert: name, From: from, To: d.At}
			if rest, ok := strings.CutPrefix(name, group+"."); dotted && ok {
				c.Label = rest
			} else if dotted {
				continue
			}
			out = append(out, c)
		}
	case f[0] == "notify":
		for name := range ruleNames(d) {
			out = append(out, editor.Completion{Label: name, Kind: syntax.Variable, Sort: name})
		}
	}
	return out, nil
}

// wordAt returns the name at the caret.
func wordAt(d editor.Doc) string {
	before, after := d.Line()
	other := func(r rune) bool { return strings.ContainsRune(" \t\"{}", r) }
	from := strings.LastIndexFunc(before, other) + 1
	to := strings.IndexFunc(after, other)
	if to < 0 {
		to = len(after)
	}
	return before[from:] + after[:to]
}

func explainRules(_ context.Context, d editor.Doc) (string, error) {
	return metrics[wordAt(d)], nil
}

func findRule(_ context.Context, d editor.Doc) ([]editor.Location, error) {
	if at, ok := ruleNames(d)[wordAt(d)]; ok {
		return []editor.Location{{At: at}}, nil
	}
	return nil, nil
}
