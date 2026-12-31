// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chroma

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"bloomfx.dev/petals/content/code/syntax"
	"github.com/alecthomas/chroma/v2/styles"
)

func TestHighlight(t *testing.T) {
	t.Parallel()

	const text = "package x // c\n\n/* a\nb */ var s = \"é\\n\"\n"
	want := [][]syntax.Token{
		{{Start: 0, End: 7, Kind: syntax.Keyword}, {Start: 10, End: 14, Kind: syntax.Comment}},
		nil,
		{{Start: 0, End: 4, Kind: syntax.Comment}},
		{{Start: 0, End: 4, Kind: syntax.Comment}, {Start: 5, End: 8, Kind: syntax.Keyword}},
	}
	for name, h := range map[string]syntax.Highlighter{
		"file": For("src/main.go"), "language": Find("go"), "detected": Detect("main.go", text),
	} {
		got := h.(syntax.Whole)(context.Background(), text)
		if len(got) != 5 {
			t.Fatalf("%s: there are %d lines", name, len(got))
		}
		for i := range want {
			line := got[i][:min(len(got[i]), len(want[i]))]
			if !slices.Equal(line, want[i]) {
				t.Errorf("%s: line %d is %v, want %v", name, i, got[i], want[i])
			}
		}
	}
	for name, h := range map[string]syntax.Highlighter{"file": For("x.unknown"), "language": Find("nothing"), "nil": New(nil)} {
		for i, line := range h.(syntax.Whole)(context.Background(), text) {
			if len(line) > 0 {
				t.Errorf("%s: line %d is %v, want nothing", name, i, line)
			}
		}
	}
}

func TestStyles(t *testing.T) {
	t.Parallel()

	if len(types) != len(syntax.Kinds())-1 { // plain has none
		t.Errorf("%d kinds have a type, of %d", len(types), len(syntax.Kinds()))
	}
	s := Styles(styles.Get("dracula"))
	if fg := s.Of(syntax.Keyword).GetForeground(); fg == nil || reflect.DeepEqual(fg, s.Of(syntax.String).GetForeground()) {
		t.Errorf("a keyword looks like a string: %v", fg)
	}
	if !s.Of(syntax.Link).GetUnderline() {
		t.Error("a link has no underline")
	}
}
