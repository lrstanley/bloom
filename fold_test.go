// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestViewportFolds(t *testing.T) {
	t.Parallel()
	buf := NewBuffer("0\n1\n2\n3\n4\n5\n6\n7\n8\n9")
	r := New()
	var sel Range
	var pos ViewportPos
	folds := []Fold{{From: 6, To: 7}, {From: 1, To: 4}}
	draw := func() string {
		r.Update(tea.WindowSizeMsg{Width: 5, Height: 4})
		view := r.View(Viewport(buf).ID("v").At(pos).Folds(folds).Caret(&sel).LineEnd(func(line, _ int) string {
			for _, f := range folds {
				if f.From == line {
					return "…"
				}
			}
			return ""
		})).Content
		return strings.Join(strings.Fields(ansi.Strip(view)), " ")
	}
	vp := func() ViewportView { v, _ := r.Frame().Viewport("v"); return v }

	if got, want := draw(), "0 1… 5 6…"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if v := vp(); v.TotalRows != 6 || v.Lines != 10 {
		t.Errorf("it has %d rows of %d lines", v.TotalRows, v.Lines)
	}
	pos = vp().Bottom()
	if got, want := draw(), "5 6… 8 9"; got != want {
		t.Errorf("at the end: got %q, want %q", got, want)
	}
	if got := vp().PosAt(image.Pt(0, 2)); got != (Pos{Line: 8}) {
		t.Errorf("the third row is of %v", got)
	}
	pos = ViewportPos{}
	draw()
	if sel = vp().MoveRows(Range{Head: Pos{Line: 1}}, 1, 0); sel.Head != (Pos{Line: 5}) {
		t.Errorf("down from the fold goes to %v", sel.Head)
	}
	if sel = vp().MoveRows(sel, -1, 0); sel.Head != (Pos{Line: 1}) {
		t.Errorf("up goes to %v", sel.Head)
	}
	// A caret in a fold is at the end of the line that stands for it.
	if at, ok := vp().CaretCell(Range{Head: Pos{Line: 3}}); !ok || at != image.Pt(1, 1) {
		t.Errorf("the caret in the fold is at %v, %v", at, ok)
	}
	if got := vp().Reveal(3); got != (ViewportPos{}) {
		t.Errorf("a line in the fold is revealed at %v", got)
	}

	// The mouse goes by what's drawn, and copies what's hidden too.
	r.Update(tea.MouseClickMsg{X: 0, Y: 1, Button: tea.MouseLeft})
	draw()
	r.Update(tea.MouseMotionMsg{X: 0, Y: 2, Button: tea.MouseLeft})
	draw()
	r.Update(tea.MouseReleaseMsg{X: 0, Y: 2, Button: tea.MouseLeft})
	if from, to := sel.From(), sel.To(); from != (Pos{Line: 1}) || to.Line != 5 {
		t.Errorf("the mouse selected %v", sel)
	}

	folds = nil
	if got, want := draw(), "0 1 2 3"; got != want {
		t.Errorf("without folds: got %q, want %q", got, want)
	}
}

// TestFoldsMeasure checks how tall a viewport with folds is.
func TestFoldsMeasure(t *testing.T) {
	t.Parallel()
	buf := NewBuffer("aaa bbb\n1\n2\n3\nccc ddd")
	for _, tc := range []struct {
		wrap  WrapMode
		width int
		want  int
	}{{WrapNone, 20, 2}, {WrapWords, 20, 2}, {WrapWords, 4, 4}} {
		n := Viewport(buf).Wrap(tc.wrap).Folds([]Fold{{From: 0, To: 3}})
		rows := strings.Split(ansi.Strip(New().Render(tc.width, 20, Column(Auto(n), Auto(Text("end"))))), "\n")
		at := -1
		for i, l := range rows {
			if strings.TrimSpace(l) == "end" {
				at = i
			}
		}
		if at != tc.want {
			t.Errorf("wrapped %v at %d it takes %d rows, want %d", tc.wrap, tc.width, at, tc.want)
		}
	}
}

// TestWithFolds checks where a view scrolls to with folds that aren't on screen yet.
func TestWithFolds(t *testing.T) {
	t.Parallel()
	var lines []string
	for i := range 20 {
		lines = append(lines, strconv.Itoa(i))
	}
	r := New()
	r.Render(5, 4, Viewport(NewBuffer(strings.Join(lines, "\n"))).ID("v").At(ViewportPos{Line: 10}))
	vp, ok := r.Frame().Viewport("v")
	if !ok {
		t.Fatal("there's no viewport")
	}
	got := vp.WithFolds([]Fold{{From: 2, To: 7}})
	if got.Row != 5 || got.TotalRows != 15 || got.First != 10 {
		t.Errorf("it's at row %d of %d, line %d; want row 5 of 15, line 10", got.Row, got.TotalRows, got.First)
	}
	if at := got.Up(4); at != (ViewportPos{Line: 1}) {
		t.Errorf("four rows up is %v, want line 1", at)
	}
	if got = got.WithFolds(nil); got != vp {
		t.Errorf("without them it's %+v, want %+v", got, vp)
	}
	if got = (ViewportView{}).WithFolds([]Fold{{From: 0, To: 1}}); got != (ViewportView{}) {
		t.Errorf("a view of nothing became %+v", got)
	}
}
