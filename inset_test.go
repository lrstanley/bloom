// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// insetPage is a viewport with insets, which show a letter each and the number of the row.
type insetPage struct {
	r      *Root
	n      ViewportNode
	w, h   int
	insets []Inset
	pos    ViewportPos
	sel    Range
	built  []int // the insets that were built for the last frame
}

func newInsetPage(h int, text string, insets ...Inset) *insetPage {
	return &insetPage{r: New(), n: Viewport(NewBuffer(text)).ID("v"), w: 6, h: h, insets: insets}
}

func (p *insetPage) show(i int) Child {
	p.built = append(p.built, i)
	rows := make([]string, p.insets[i].Rows)
	for k := range rows {
		rows[k] = string(rune('a'+i)) + strconv.Itoa(k)
	}
	return Text(strings.Join(rows, "\n"))
}

func (p *insetPage) draw() string {
	p.built = nil
	p.r.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	view := p.r.View(p.n.At(p.pos).Insets(p.insets, p.show).Caret(&p.sel)).Content
	return strings.Join(strings.Fields(ansi.Strip(view)), " ")
}

func (p *insetPage) want(t *testing.T, what, want string) {
	t.Helper()
	if got := p.draw(); got != want {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func (p *insetPage) vp() ViewportView { v, _ := p.r.Frame().Viewport("v"); return v }

func TestInsetsScroll(t *testing.T) {
	t.Parallel()
	p := newInsetPage(4, "0\n1\n2\n3\n4\n5", Inset{After: 2, Rows: 3}, Inset{After: -1, Rows: 2}, Inset{After: 5, Rows: 1}, Inset{After: 2, Rows: 1}, Inset{After: 3})
	all := strings.Fields("b0 b1 0 1 2 a0 a1 a2 d0 3 4 5 c0")
	p.draw()
	if v := p.vp(); v.TotalRows != len(all) || v.Lines != 6 {
		t.Fatalf("it has %d rows of %d lines, want %d of 6", v.TotalRows, v.Lines, len(all))
	}
	for row := range len(all) + 2 {
		p.pos = p.vp().AtRow(row)
		from := min(row, len(all)-p.h)
		p.want(t, fmt.Sprintf("from row %d", row), strings.Join(all[from:from+p.h], " "))
		if v := p.vp(); v.Row != from || v.Pos != p.pos {
			t.Errorf("row %d is at %v, on row %d", row, v.Pos, v.Row)
		}
	}
	p.pos = p.vp().Top()
	p.draw()
	if slices.Contains(p.built, 0) || !slices.Contains(p.built, 1) {
		t.Errorf("%v were built, want only the one in sight", p.built)
	}
	// Each can be found at the cells it's drawn at, and a position above it too.
	for row, s := range all {
		p.pos = p.vp().AtRow(row)
		p.draw()
		if s[0] > '9' {
			continue
		}
		line, _ := strconv.Atoi(s)
		at, ok := p.vp().CellOf(Pos{Line: line})
		if !ok || p.vp().PosAt(at).Line != line {
			t.Errorf("line %d is at %v, %v, where line %d is", line, at, ok, p.vp().PosAt(at).Line)
		}
	}
	p.pos = ViewportPos{}
	p.draw()
	p.pos = p.vp().Reveal(3)
	p.want(t, "line 3 in sight", "a1 a2 d0 3")
	p.pos = p.vp().Reveal(0)
	p.want(t, "line 0 in sight", "0 1 2 a0")
}

func TestInsetsCaret(t *testing.T) {
	t.Parallel()
	p := newInsetPage(4, "0\n1\n2\n3\n4\n5", Inset{After: -1, Rows: 1}, Inset{After: 1, Rows: 9}, Inset{After: 5, Rows: 2})
	p.draw()
	var lines []int
	for range 7 {
		p.sel = p.vp().MoveRows(p.sel, 1, 0)
		p.pos = p.vp().Show(p.sel)
		p.draw()
		if _, ok := p.vp().CaretCell(p.sel); !ok {
			t.Errorf("the caret is out of sight on line %d", p.sel.Head.Line)
		}
		lines = append(lines, p.sel.Head.Line)
	}
	if want := []int{1, 2, 3, 4, 5, 5, 5}; !slices.Equal(lines, want) {
		t.Errorf("down goes through %v, want %v", lines, want)
	}
	// Pages get past one that's taller than the viewport.
	for _, tt := range []struct {
		n, from, want int
	}{{4, 0, 5}, {-4, 5, 0}} {
		p.sel = Range{Head: Pos{Line: tt.from}}
		p.pos = p.vp().Show(p.sel)
		p.draw()
		for range 6 {
			p.sel, p.pos = p.vp().ScrollRows(p.sel, tt.n, 0)
			p.draw()
			if _, ok := p.vp().CaretCell(p.sel); !ok {
				t.Errorf("the caret is out of sight on line %d", p.sel.Head.Line)
			}
		}
		if p.sel.Head.Line != tt.want {
			t.Errorf("pages of %d go to line %d, want %d", tt.n, p.sel.Head.Line, tt.want)
		}
	}
}

// TestInsetsMouse checks that an inset takes the mouse, and what it leaves goes to the
// viewport.
func TestInsetsMouse(t *testing.T) {
	t.Parallel()
	clicked, scrolled := 0, 0
	buf := NewBuffer("zero\none\ntwo\nthree\nfour")
	var sel Range
	var pos ViewportPos
	r := New()
	draw := func() {
		r.Update(tea.WindowSizeMsg{Width: 10, Height: 4})
		r.View(Viewport(buf).ID("v").At(pos).Caret(&sel).Gutter(2, func(GutterRow) string { return "" }).
			OnScroll(func(p ViewportPos) tea.Cmd { scrolled++; pos = p; return nil }).
			Insets([]Inset{{After: 0, Rows: 1}, {After: 1, Rows: 1}}, func(i int) Child {
				if i == 1 {
					return Text("only text")
				}
				return Box(lipgloss.NewStyle(), Text("button")).ID("button").On(on.Click(func() tea.Cmd { clicked++; return nil }))
			}))
	}
	do := func(msgs ...tea.Msg) {
		for _, msg := range msgs {
			r.Update(msg)
			draw()
		}
	}
	draw()
	if got, _ := r.Frame().Rect("button"); got != image.Rect(0, 1, 10, 2) {
		t.Errorf("the inset is at %v, want all of its row", got)
	}
	do(tea.MouseClickMsg{X: 3, Y: 1, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: 3, Y: 1, Button: tea.MouseLeft})
	if clicked != 1 || sel != (Range{}) {
		t.Errorf("it was clicked %d times, and the caret is at %v", clicked, sel)
	}
	do(tea.MouseClickMsg{X: 3, Y: 3, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: 3, Y: 3, Button: tea.MouseLeft})
	if sel != (Range{}) {
		t.Errorf("a click on a text that isn't in the buffer puts the caret at %v", sel.Head)
	}
	do(tea.MouseWheelMsg{X: 3, Y: 1, Button: tea.MouseWheelDown})
	if scrolled != 1 || pos == (ViewportPos{}) {
		t.Errorf("the wheel over an inset scrolled %d times, to %v", scrolled, pos)
	}

	// A drag over an inset selects only the lines around it.
	pos = ViewportPos{}
	draw()
	do(tea.MouseClickMsg{X: 2, Y: 0, Button: tea.MouseLeft}, tea.MouseMotionMsg{X: 5, Y: 2, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: 5, Y: 2, Button: tea.MouseLeft})
	if got := buf.TextIn(sel.From(), sel.To()); got != "zero\none" {
		t.Errorf("the drag selected %q", got)
	}
	if got, _ := r.Selection(); got != "zero\none" {
		t.Errorf("the selection is %q", got)
	}
}

// TestInsetsWrapped checks insets beside lines that wrap, and that are folded.
func TestInsetsWrapped(t *testing.T) {
	t.Parallel()
	p := newInsetPage(9, "aaaa bbbb\ncc\ndd\nee", Inset{After: 0, Rows: 1}, Inset{After: 2, Rows: 1})
	p.n = p.n.Wrap(WrapWords)
	p.want(t, "wrapped", "aaaa bbbb a0 cc dd b0 ee")
	p.n = p.n.Folds([]Fold{{From: 1, To: 2}})
	p.want(t, "folded", "aaaa bbbb a0 cc ee")
	if got, want := p.vp().WithFolds(nil).TotalRows, 7; got != want {
		t.Errorf("without folds it has %d rows, want %d", got, want)
	}
	if got, want := p.vp().WithInsets([]Inset{{After: 1, Rows: 5}}).TotalRows, 9; got != want {
		t.Errorf("with another inset it has %d rows, want %d", got, want)
	}
	rows := strings.Split(ansi.Strip(New().Render(6, 20, Column(Auto(p.n.Insets(p.insets, p.show)), Auto(Text("end"))))), "\n")
	if at := slices.IndexFunc(rows, func(s string) bool { return strings.TrimSpace(s) == "end" }); at != 5 {
		t.Errorf("it takes %d rows, want 5", at)
	}
}

// TestInsetsEdited checks that a view from before an edit counts the rows as they are.
func TestInsetsEdited(t *testing.T) {
	t.Parallel()
	p := newInsetPage(4, "0\n1\n2\n3", Inset{After: 3, Rows: 2})
	p.draw()
	p.n.buf.Insert(Pos{}, "x\ny\n")
	if at := p.vp().Bottom(); at != (ViewportPos{Line: 3, Row: 1}) { // the inset is still after line 3
		t.Errorf("the end is at %v", at)
	}
	p.n.buf.SetContent("")
	p.draw()
	p.n.buf = &Buffer{}
	p.draw()
	p.w, p.h = 0, 0
	p.draw()
}

// RowsOf has to agree with the viewport, since a program uses it to put things beside the
// lines that wrap.
func TestRowsOf(t *testing.T) {
	t.Parallel()
	for _, method := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
		for _, literal := range []bool{false, true} {
			b := &Buffer{}
			b.SetLiteral(literal)
			b.SetLines("short", "", "a line that is too long for a row", "\ttabs\tand\tmore", "👩‍👩‍👧‍👦👩‍👩‍👧‍👦👩‍👩‍👧‍👦👩‍👩‍👧‍👦", "averyveryverylongword")
			for _, mode := range []WrapMode{WrapNone, WrapWords, WrapChars} {
				for w := 1; w < 30; w++ {
					r := New(WithWidthMethod(method))
					r.Render(w, 4, Viewport(b).ID("v").Wrap(mode))
					v, _ := r.Frame().Viewport("v")
					rows := 0
					for i := range b.Len() {
						rows += b.RowsOf(i, v.Width, mode, method)
					}
					if rows != v.TotalRows {
						t.Errorf("literal %v, %v in %d columns: %d rows, but the viewport has %d", literal, mode, w, rows, v.TotalRows)
					}
				}
			}
			if b.RowsOf(-1, 9, WrapWords, method) != 0 || b.RowsOf(b.Len(), 9, WrapWords, method) != 0 {
				t.Error("a line that isn't there has rows")
			}
		}
	}
}
