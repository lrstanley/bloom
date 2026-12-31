// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package syntax

import (
	"context"
	"image/color"
	"iter"
	"slices"
	"testing"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestKindOf(t *testing.T) { //nolint:paralleltest // Counts allocations.
	for name, want := range map[string]Kind{
		// chroma
		"Keyword": Keyword, "KeywordType": Type, "KeywordConstant": Constant, "NameFunction": Function,
		"NameTag": Tag, "NameAttribute": Attribute, "NameOther": Plain, "LiteralStringEscape": Escape,
		"LiteralStringDouble": String, "LiteralNumberInteger": Number, "CommentMultiline": Comment,
		"CommentPreproc": Keyword, "GenericInserted": Inserted, "Error": Invalid, "Text": Plain, "TextWhitespace": Plain,
		// tree-sitter and TextMate
		"string.escape": Escape, "string.special": Escape, "constant.builtin": Constant, "constant.numeric.decimal": Number,
		"variable.parameter": Variable, "variable.other.member": Attribute, "punctuation.bracket": Punctuation,
		"markup.heading.1": Heading, "entity.name.function": Function, "keyword.operator": Operator,
		// semantic tokens
		"enumMember": Constant, "typeParameter": Type, "property": Attribute, "namespace": Type, "regexp": String,
		"": Plain, "nothing": Plain,
	} {
		if got := KindOf(name); got != want {
			t.Errorf("%q is %v, want %v", name, got, want)
		}
	}
	for _, k := range Kinds()[1:] {
		if got := KindOf(k.String()); got != k && k != Heading && k != Strong && k != Emphasis && k != Link && k != Inserted && k != Deleted {
			t.Errorf("the name of %v is that of %v", k, got)
		}
	}
	if s := Kind(200).String(); s != "kind(200)" {
		t.Errorf("an unknown kind is %q", s)
	}
	name := "LiteralStringEscape"
	if n := testing.AllocsPerRun(100, func() { KindOf(name) }); n > 0 {
		t.Errorf("KindOf allocates %v times", n)
	}
}

func pieces(ps ...string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for i := 0; i < len(ps); i += 2 {
			if !yield(ps[i], ps[i+1]) {
				return
			}
		}
	}
}

func TestSplit(t *testing.T) {
	t.Parallel()
	got := Split(pieces(
		"Keyword", "if", "Text", " x ", "Comment", "/* a\nb */", "Comment", "// c", "Text", "\n", "Text", "\n",
		"String", "`\n`", "Number", "",
	))
	want := [][]Token{
		{{0, 2, Keyword}, {5, 9, Comment}},
		{{0, 8, Comment}},
		nil,
		{{0, 1, String}},
		{{0, 1, String}},
	}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got = Split(pieces()); len(got) != 1 {
		t.Errorf("an empty text has %d lines", len(got))
	}
}

func TestWholeLine(t *testing.T) {
	t.Parallel()
	w := Whole(func(_ context.Context, s string) [][]Token { return [][]Token{{{0, len(s), String}}} })
	got, open := w.Line(5, "abc", []Token{{0, 0, Tag}})
	if want := []Token{{0, 0, Tag}, {0, 3, String}}; !slices.Equal(got, want) || open != 0 {
		t.Errorf("got %v and %v", got, open)
	}
	if got, _ = w.Line(0, "", nil); got != nil {
		t.Errorf("an empty line has %v", got)
	}
}

func TestStylesOn(t *testing.T) {
	t.Parallel()
	ink := func(s string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(s)) }
	s := Styles{ink("#888888"), ink("#ffffff"), lipgloss.NewStyle().Bold(true), lipgloss.NewStyle().Foreground(ansi.Blue)}
	got := s.On(lipgloss.Color("#444444"))
	if c := got[0].GetForeground(); c == s[0].GetForeground() {
		t.Error("gray on gray stayed as it was")
	}
	for i := 1; i < len(s); i++ {
		if got[i].GetForeground() != s[i].GetForeground() || got[i].GetBold() != s[i].GetBold() {
			t.Errorf("style %d was changed", i)
		}
	}
	if st := s.Of(200); st.GetBold() {
		t.Error("a kind without a style has one")
	}
}

// TestKindsDiffer checks that the kinds that are next to each other in code look
// different, however many colors there are.
func TestKindsDiffer(t *testing.T) {
	t.Parallel()
	for _, depth := range []style.Depth{style.DepthTrue, style.Depth256, style.Depth16, style.DepthNone} {
		sc := style.New(style.Derive(style.Colors{}, depth)).Scope
		s := StylesFor(sc)
		looks := func(k Kind) (color.Color, bool, bool, bool) {
			st := s.Of(k)
			return st.GetForeground(), st.GetBold(), st.GetFaint(), st.GetItalic()
		}
		pairs := [][2]Kind{{Keyword, Plain}, {Comment, Plain}, {Comment, Keyword}}
		if depth != style.DepthNone {
			pairs = append(pairs, [2]Kind{String, Escape}, [2]Kind{Type, Keyword}, [2]Kind{Function, Type}, [2]Kind{Number, String})
		}
		for _, p := range pairs {
			ac, ab, af, ai := looks(p[0])
			bc, bb, bf, bi := looks(p[1])
			if ac == bc && ab == bb && af == bf && ai == bi {
				t.Errorf("%v: %v looks like %v", depth, p[0], p[1])
			}
		}
	}
}
