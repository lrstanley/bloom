// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glint

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/petals/content/code/syntax"
	"tuios.dev/glint"
)

func TestHighlight(t *testing.T) {
	t.Parallel()

	lines := strings.Split("package x // c\n\n/* a\nb */ var s = \"é\\n\"\n", "\n")
	want := [][]syntax.Token{
		{{Start: 0, End: 7, Kind: syntax.Keyword}, {Start: 10, End: 14, Kind: syntax.Comment}},
		nil,
		{{Start: 0, End: 4, Kind: syntax.Comment}},
		{{Start: 0, End: 4, Kind: syntax.Comment}, {Start: 5, End: 8, Kind: syntax.Keyword}},
	}
	for name, h := range map[string]syntax.Highlighter{
		"file": For("src/main.go"), "language": Find("go"), "detected": Detect("main.go", ""),
	} {
		var state syntax.State
		var got []syntax.Token
		for i := range want {
			got, state = h.Line(state, lines[i], nil)
			has := func(w syntax.Token) bool { return slices.Contains(got, w) }
			if missing := slices.IndexFunc(want[i], func(w syntax.Token) bool { return !has(w) }); missing >= 0 {
				t.Errorf("%s: line %d is %v, want %v in it", name, i, got, want[i][missing])
			}
		}
	}
	script, _ := Detect("run", "#!/usr/bin/env python3\nimport os").Line(0, "import os", nil)
	if len(script) == 0 || script[0].Kind != syntax.Keyword {
		t.Errorf("a script isn't told by its first line: %v", script)
	}
	for name, h := range map[string]syntax.Highlighter{"file": For("x.unknown"), "language": Find("nothing"), "none": New(0)} {
		if got, state := h.Line(0, lines[0], nil); len(got) > 0 || state != 0 {
			t.Errorf("%s: it has %v and state %d, want nothing", name, got, state)
		}
	}
}

func TestKinds(t *testing.T) {
	t.Parallel()

	for i := range 256 {
		c := glint.Class(i)
		if c.CSS() == "" || c.Category() == glint.Name || c.Category() == glint.Generic || c.Category() == glint.Other {
			continue // most names are plain
		}
		if kindOf(c) == syntax.Plain {
			t.Errorf("%s has no kind", c.CSS())
		}
	}
}

// TestLanguages reads files of every kind twice. The tokens are in order and in the line, and
// the second time, the lines leave the same states, so nothing is read again after an edit.
func TestLanguages(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("../../lang/testdata/samples/*")
	if err != nil || len(files) == 0 {
		t.Fatal("there are no files:", err)
	}
	var names []string
	for l := range glint.Langs() {
		names = append(names, l.Name())
	}
	for _, file := range files {
		data, failed := os.ReadFile(file)
		if failed != nil {
			t.Fatal(failed)
		}
		lines := strings.Split(string(data), "\n")
		highlighters := map[string]syntax.Highlighter{file: For(file)}
		if filepath.Base(file) == "main.go" {
			for _, name := range names {
				highlighters[name] = Find(name)
			}
		}
		for name, h := range highlighters {
			var first, second []syntax.State
			for _, states := range []*[]syntax.State{&first, &second} {
				var state syntax.State
				var tokens []syntax.Token
				for i, line := range lines {
					tokens, state = h.Line(state, line, tokens[:0])
					at := 0
					for _, tok := range tokens {
						if tok.Start < at || tok.End <= tok.Start || tok.End > len(line) {
							t.Fatalf("%s: line %d has %v", name, i, tokens)
						}
						at = tok.End
					}
					*states = append(*states, state)
				}
			}
			if !slices.Equal(first, second) {
				t.Errorf("%s: the states are %v, and then %v", name, first, second)
			}
		}
	}
}
