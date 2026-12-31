// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/media/minimap"
	tea "charm.land/bubbletea/v2"
)

const scoped = `func a(
	x int,
) {
	for {
		if x {
			one()

			two()
		}
	}
}

void b()
{
	c();
}
`

func TestScopes(t *testing.T) {
	t.Parallel()
	v := New(scoped)
	for line, want := range map[int][]int{
		0: nil, 1: {0}, 2: nil, 3: {0}, 5: {0, 3, 4}, 6: {0, 3, 4}, 7: {0, 3, 4}, 8: {0, 3}, 10: nil, 11: nil,
		14: {12}, // the name is above the bracket
		99: nil,
	} {
		if got := v.Scopes(line); !slices.Equal(got, want) {
			t.Errorf("line %d is in %v, want %v", line, got, want)
		}
	}
	v.Buffer().Insert(bloom.Pos{}, "\n")
	if got := v.Scopes(6); !slices.Equal(got, []int{1, 4, 5}) {
		t.Errorf("after an edit, line 6 is in %v", got)
	}
}

func TestCaretGuide(t *testing.T) {
	t.Parallel()
	sel := bloom.Range{}
	v := New(scoped).Guides(CaretGuide).Caret(&sel, nil)
	for line, want := range map[int]block{
		0:  {from: 1, to: 1},
		3:  {from: 4, to: 8, col: 4},
		4:  {from: 5, to: 7, col: 8},
		5:  {from: 5, to: 7, col: 8},
		6:  {from: 5, to: 7, col: 8}, // a blank line
		8:  {from: 5, to: 7, col: 8}, // its end
		10: {from: 3, to: 9},
		11: {to: -1},
	} {
		sel.Head.Line, sel.Anchor.Line = line, line
		v.scope(true)
		got := v.drawn.block
		got.of = scopesOf{}
		if want.to >= 0 && got != want || want.to < 0 && got.guide(line, got.col) {
			t.Errorf("on line %d, the guide is at %+v, want %+v", line, got, want)
		}
	}
	// A line that only looks blank has text.
	for _, blank := range []string{"\f", "\u00a0", "\u3000"} {
		sel.Head.Line, sel.Anchor.Line = 2, 2
		New("if {\n  a\n"+blank+"\n}").Guides(CaretGuide).Caret(&sel, nil).scope(true)
	}
	sel.Head.Line, sel.Anchor.Line = 6, 6
	p := newPage(terminals()["nocolor"], 40, 17, scoped)
	p.v.Guides(CaretGuide).Numbers(NoNumbers).HideScrollbar(true).Caret(&sel, nil)
	for i, row := range p.rows() {
		if want := i >= 5 && i <= 7; strings.HasPrefix(row, "        │") != want {
			t.Errorf("line %d is drawn as %q", i, row)
		}
	}
}

func TestSticky(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["nocolor"], 40, 5, scoped)
	p.v.Sticky(2).HideScrollbar(true)
	for line, want := range map[int][]string{
		0: {" 1 func a(", " 2     x int,"},
		3: {" 1 func a(", " 4     for {", " 6             one()"},
		5: {" 1 func a(", " 4     for {", " 8             two()"},
		9: {" 1 func a(", "11 }"},
	} {
		p.v.ScrollTo(bloom.ViewportPos{Line: line})
		if got := p.rows(); !slices.Equal(got[:len(want)], want) {
			t.Errorf("from line %d, got %q", line, got)
		}
	}
	p.v.ScrollTo(bloom.ViewportPos{Line: 5})
	p.draw()
	p.click(8, 1, 0)
	if p.v.Pos().Line != 3 {
		t.Errorf("a click on a line goes to %v", p.v.Pos())
	}
	scrolled := 0
	p.v.OnScroll(func() tea.Cmd { scrolled++; return nil })
	for _, x := range []int{0, 8} { // over the numbers and the text
		p.run(p.ui.View(p.v).OnMouse(tea.MouseWheelMsg{X: x, Y: 0, Button: tea.MouseWheelDown}))
	}
	if p.v.Pos().Line <= 3 || scrolled != 2 {
		t.Errorf("the wheel scrolls to %v, %d times", p.v.Pos(), scrolled)
	}
	// Scrolled to a line that's folded away, the row of the fold is the first one.
	p.v.Fold(0)
	p.v.ScrollTo(bloom.ViewportPos{Line: 1})
	if got := p.rows()[0]; !strings.Contains(got, "func a(") || !strings.Contains(got, "⋯") {
		t.Errorf("scrolled into a fold, got %q", got)
	}
	if got := p.v.Sticky(0).StickyAt(7); got != 0 {
		t.Errorf("without them, %d stick", got)
	}
}

// lookAt returns the look of what's drawn at p.
func lookAt(v *View, p bloom.Pos) over {
	v.marks(p.Line, v.buf.Text(p.Line))
	return v.drawn.marks.overs[p.Col]
}

func TestHighlightWord(t *testing.T) {
	t.Parallel()
	sel := bloom.Range{}
	p := newPage(terminals()["truecolor"], 60, 10, "id := ids[id] + id_x + x.id\nid return\nreturn 12 12 \"id\"\n")
	p.v.HighlightWord(true).Caret(&sel, nil)
	marked := func() (out []string) {
		p.draw()
		for l := range p.v.buf.Len() {
			for c := range p.v.buf.Text(l) {
				if lookAt(p.v, bloom.Pos{Line: l, Col: c})&isSame != 0 {
					out = append(out, fmt.Sprint(l, ":", c))
				}
			}
		}
		return out
	}
	if got, want := marked(), []string{"0:10", "0:11", "0:25", "0:26", "1:0", "1:1", "2:14", "2:15"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for _, at := range []bloom.Pos{{Line: 0, Col: 3}, {Line: 1, Col: 5}, {Line: 2, Col: 8}, {Line: 2, Col: 15}} {
		sel = bloom.Range{Anchor: at, Head: at}
		if got := marked(); got != nil {
			t.Errorf("at %v, got %v", at, got)
		}
	}
}

func TestSwatches(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"#ff8800":            "0-7 ff8800",
		"a: #F80; #12345678": "3-7 ff8800, 9-18 123456",
		"#abcd":              "0-5 aabbcc",
		"x#fff #ffff0 #ggg ##fff &#123; #12 #1234567 #fffz #": "",
		"#ffé (#000)": "7-11 000000",
	} {
		var got []string
		for _, s := range swatches(text, nil) {
			got = append(got, fmt.Sprintf("%d-%d %02x%02x%02x", s.from, s.to, s.color.R, s.color.G, s.color.B))
		}
		if s := strings.Join(got, ", "); s != want {
			t.Errorf("%q has %q, want %q", text, s, want)
		}
	}
	p := newPage(terminals()["truecolor"], 40, 3, "a #ff8800")
	if on, off := p.v.Swatches(true), New("a #ff8800"); !strings.Contains(p.draw(), "48;2;255;136;0") {
		t.Error("the color isn't drawn", on, off)
	}
}

func TestNames(t *testing.T) {
	t.Parallel()
	v := New("one two three\nfour\nfive")
	rev := v.Buffer().Rev()
	names := func() [][]syntax.Token {
		return [][]syntax.Token{
			{{Start: 0, End: 3, Kind: syntax.Type}, {Start: 4, End: 7, Kind: syntax.Function}, {Start: 8, End: 13, Kind: syntax.Type}},
			nil,
			{{Start: 0, End: 4, Kind: syntax.Tag}},
		}
	}
	got := func() string {
		v.sync()
		var out []string
		for i := range v.buf.Len() {
			for _, t := range v.colors.meaning(i) {
				out = append(out, v.buf.Text(i)[t.Start:t.End]+" "+t.Kind.String())
			}
		}
		return strings.Join(out, ", ")
	}
	want := func(what, want string) {
		t.Helper()
		if g := got(); g != want {
			t.Errorf("%s: got %q, want %q", what, g, want)
		}
	}
	v.Names(rev, names())
	want("at first", "one type, two function, three type, five tag")
	v.Buffer().Insert(bloom.Pos{Col: 5}, "xy")
	want("after typing in one", "one type, three type, five tag")
	v.Buffer().Insert(bloom.Pos{Col: 3}, "\n\n")
	want("after a new line", "three type, five tag")
	// Tokens of the text as it was go to where it is now.
	v.Names(rev, names())
	want("late", "three type, five tag")
	v.Buffer().Delete(bloom.Pos{Line: 2}, bloom.Pos{Line: 4})
	want("after lines are gone", "")
	v.Names(v.Buffer().Rev(), nil)
	if got() != "" {
		t.Error("they're still there")
	}
}

func TestDiagnosticsOf(t *testing.T) {
	t.Parallel()
	v := New("a\nb\nc")
	d := func(line int, s string) Diagnostic {
		return Diagnostic{From: bloom.Pos{Line: line}, To: bloom.Pos{Line: line, Col: 1}, Message: s, Tone: style.Danger}
	}
	got := func() string {
		var s strings.Builder
		for _, d := range v.Problems() {
			s.WriteString(d.Message)
		}
		return s.String()
	}
	v.DiagnosticsOf("x", d(2, "x2"), d(0, "x0")).DiagnosticsOf("y", d(1, "y1"))
	if got() != "x0y1x2" {
		t.Errorf("got %s", got())
	}
	v.DiagnosticsOf("x", d(1, "x1"))
	if got() != "y1x1" {
		t.Errorf("got %s", got())
	}
	v.Diagnostics(d(0, "z"))
	if got() != "z" {
		t.Errorf("got %s", got())
	}
}

func TestBlame(t *testing.T) {
	t.Parallel()
	sel := bloom.Range{Anchor: bloom.Pos{Line: 1}, Head: bloom.Pos{Line: 1}}
	p := newPage(terminals()["nocolor"], 40, 4, "one\ntwo\nthree\n"+strings.Repeat("x", 30))
	p.v.HideScrollbar(true).Caret(&sel, nil).Blame(func(line int) string { return "\x1b[31m by " + strings.Repeat("x", line) })
	if got := p.rows(); got[0] != " 1 one" || !strings.HasPrefix(got[1], " 2 two") || !strings.HasSuffix(got[1], "    ^[[31m by x") && !strings.HasSuffix(got[1], "by x") {
		t.Errorf("got %q", got)
	}
	for i, row := range p.rows() {
		if strings.Contains(row, "by") != (i == 1) {
			t.Errorf("line %d is %q", i, row)
		}
	}
	p.v.BlameAt(LineBlame)
	for i, row := range p.rows() {
		if strings.Contains(row, "by") != (i < 3) { // there's no room on the last one
			t.Errorf("line %d is %q", i, row)
		}
	}
	p.v.Blame(nil)
	if strings.Contains(p.draw(), "by") {
		t.Error("it's still there")
	}
}

func TestMarksOnlyMap(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["nocolor"], 80, 6, strings.Repeat("x\n", 50))
	p.v.Minimap(MinimapBeside).Map().Look(minimap.MarksOnly)
	for _, boxed := range []bool{false, true} {
		p.v.Boxed(boxed)
		p.draw()
		m, ok := p.ui.Frame().Rect(p.v.Map().ID())
		if !ok || m.Dx() != 1 || m.Max.X != 80 {
			t.Errorf("boxed %v: the map is at %v", boxed, m)
		}
	}
}

func TestTabWidth(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["nocolor"], 40, 3, "a\n\tb\n\t\tc")
	p.v.Guides(AllGuides).Numbers(NoNumbers).HideScrollbar(true).TabWidth(2)
	if got, want := p.rows(), []string{"a", "│ b", "│ │ c"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFlash(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 40, 3, "one two")
	before := p.draw()
	first := p.v.Flash(bloom.Range{Head: bloom.Pos{Col: 3}})
	last := p.v.Flash(bloom.Range{Head: bloom.Pos{Col: 2}})
	during := p.draw()
	p.run(first)
	if p.draw() != during || during == before {
		t.Error("an earlier flash ends a later one, or none is drawn")
	}
	p.run(last)
	if p.draw() != before {
		t.Error("the flash doesn't end")
	}
}

// TestDragNumbers selects the lines whose numbers the pointer is dragged over.
func TestDragNumbers(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["nocolor"], 40, 10, src)
	p.draw()
	for _, msg := range []tea.MouseMsg{
		tea.MouseClickMsg{X: 1, Y: 1, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 1, Y: 3, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 1, Y: 3, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: 1, Y: 3, Button: tea.MouseLeft},
	} {
		p.run(p.ui.View(p.v).OnMouse(msg))
	}
	if want := []tea.Msg{LinesMsg{p.v.ID(), 1, 1}, LinesMsg{p.v.ID(), 1, 3}}; !slices.Equal(p.got, want) {
		t.Errorf("got %v, want %v", p.got, want)
	}
	if from, to := p.v.Selection().From(), p.v.Selection().To(); from.Line != 1 || to != (bloom.Pos{Line: 4}) {
		t.Errorf("selected %v to %v", from, to)
	}
}
