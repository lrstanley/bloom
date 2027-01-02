// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestShiftText(t *testing.T) {
	t.Parallel()
	rows := func(at, n int) shift { return shift{at: at, n: n} }
	cols := func(at, n int) shift { return shift{cols: true, at: at, n: n} }
	for _, tt := range []struct {
		by         shift
		text, want string
	}{
		{rows(2, 1), "=A2+A3+$A$3", "=A2+A4+$A$4"},
		{rows(2, 2), "=SUM(A1:A2)+SUM(A2:A3)+SUM(A3:A4)", "=SUM(A1:A2)+SUM(A2:A5)+SUM(A5:A6)"},
		{rows(2, 1), "=sum( a1 : b9 )", "=sum( A1:B10 )"},
		{rows(2, 1), "=sum( a1 : b2 )", "=sum( a1 : b2 )"},
		{rows(2, 1), `="A3"&A3`, `="A3"&A4`},
		{rows(2, 1), "A3", "A3"},
		{rows(2, 1), "=A1048576", "=#REF!"},
		{rows(2, 1), "=SUM(A1:A1048576)", "=SUM(A1:A1048576)"},
		{rows(2, 1), "=SUM(B9:A1)", "=SUM(B10:A1)"},
		{rows(2, -1), "=A2+A3+A4", "=A2+#REF!+A3"},
		{rows(2, -2), "=SUM(A1:A3)+SUM(A4:A5)+SUM(A3:A4)+SUM(A1:A9)", "=SUM(A1:A2)+SUM(A3:A3)+SUM(#REF!)+SUM(A1:A7)"},
		{rows(0, -3), "=SUM(A3:A1)+SUM(A4:A2)", "=SUM(#REF!)+SUM(A1:A1)"},
		{cols(1, 1), "=A1+B1+$B$1", "=A1+C1+$C$1"},
		{cols(1, -1), "=A1+B1+SUM(A1:C1)+Z1", "=A1+#REF!+SUM(A1:B1)+Y1"},
		{cols(1, 1), "=XFD1", "=#REF!"},
	} {
		if got := tt.by.text(tt.text); got != tt.want {
			t.Errorf("%+v of %s is %s, want %s", tt.by, tt.text, got, tt.want)
		}
	}
	if got := NewSheet().Eval(Ref{}, "=SUM(#REF!)"); got.Err == nil || got.Err.Code != "#REF!" {
		t.Errorf("a deleted range is %v", got)
	}
}

func TestInsertDelete(t *testing.T) {
	t.Parallel()
	s := sales()
	s.InsertRows(2, 1).Set(At("B3"), "1000")
	if got := s.Text(At("B7")) + " " + s.Value(At("B7")).String(); got != "=SUM(B2:B6) 46000" {
		t.Errorf("the total is %s", got)
	}
	s.DeleteRows(1, 2).InsertColumns(1, 2)
	if got := s.Text(At("D5")) + " " + s.Value(At("D5")).String(); got != "=SUM(D2:D4) 32600" {
		t.Errorf("the total is %s", got)
	}
	s.DeleteColumns(3, 1)
	if got := s.Text(At("D5")) + " " + s.Value(At("D7")).String(); got != "=SUM(D2:D4) #REF!" {
		t.Errorf("without the first quarter they're %s", got)
	}
	s.DeleteColumns(0, maxCols)
	if cols, rows := s.Size(); cols != 0 || rows != 0 {
		t.Errorf("it's %d by %d", cols, rows)
	}

	// What doesn't work changes nothing.
	s = NewSheet([]string{"1", "=A1"}).Set(Ref{0, maxRows - 1}, "2")
	was := s.Rows()
	s.InsertRows(1, 1).InsertRows(0, 0).InsertRows(-1, 1).InsertRows(0, maxRows+1).InsertColumns(5, 1).DeleteColumns(5, 3).DeleteRows(-1, 2)
	if !reflect.DeepEqual(s.Rows(), was) {
		t.Error("it changed")
	}
}

// TestUndoShift inserts and deletes at random, which undoing has to take back, and redoing to do again.
func TestUndoShift(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		s := NewSheet()
		for range 25 {
			at := Ref{r.IntN(7), r.IntN(9)}
			name := func() string { return Ref{r.IntN(9), r.IntN(11)}.String() }
			s.Set(at, []string{strconv.Itoa(r.IntN(99)), "=" + name() + "+1", "=SUM(" + name() + ":" + name() + ")", "text"}[r.IntN(4)])
		}
		v := New(s).Width(1, 5).Width(4, 20)
		type state struct {
			rows   [][]string
			widths map[int]int
		}
		now := func() state { return state{s.Rows(), maps.Clone(v.widths)} }
		states := []state{now()}
		for range 6 {
			v.Select(Range{Ref{r.IntN(8), r.IntN(10)}, Ref{r.IntN(8), r.IntN(10)}})
			n := len(v.past.done)
			[]func() tea.Cmd{v.InsertRows, v.InsertColumns, v.DeleteRows, v.DeleteColumns, v.Clear}[r.IntN(5)]()
			if len(v.past.done) > n {
				states = append(states, now())
			} else if !reflect.DeepEqual(now(), states[len(states)-1]) {
				t.Fatal("something changed that can't be undone")
			}
		}
		for i := len(states) - 2; i >= 0; i-- {
			v.Undo()
			if !reflect.DeepEqual(now(), states[i]) {
				t.Fatalf("undone it's\n%v\nwant\n%v", now(), states[i])
			}
		}
		for i := 1; i < len(states); i++ {
			v.Redo()
			if !reflect.DeepEqual(now(), states[i]) {
				t.Fatalf("done again it's\n%v\nwant\n%v", now(), states[i])
			}
		}
	}
}

func TestInsertDeleteKeys(t *testing.T) {
	t.Parallel()
	p := plainPage(sales())
	p.v.Width(2, 15).Select(Range{At("C2"), At("B3")})
	p.draw()
	p.press("alt+i")
	p.at(t, "B3:C2")
	if got := p.texts("B2", "B3", "B4", "B8"); got != "||12400|=SUM(B4:B7)" {
		t.Fatalf("they're %q", got)
	}
	if m := last[ChangeMsg](t, p); m.Range != (Range{To: At("G10")}) {
		t.Fatalf("sent %v", m)
	}
	p.press("alt+shift+i")
	if got := fmt.Sprint(p.texts("B1", "D1"), p.v.widths); got != "|Q1map[4:15]" {
		t.Fatalf("they're %q", got)
	}
	p.v.Go(At("F1"))
	p.draw()
	p.press("ctrl+z", "ctrl+z")
	p.at(t, "B2:B3")
	if !reflect.DeepEqual(p.v.Sheet().Rows(), sales().Rows()) || p.v.CanUndo() {
		t.Fatalf("undone it's %q", p.v.Sheet().Rows())
	}
	p.v.Go(At("B2"))
	p.draw()
	p.press("alt+d", "alt+shift+d")
	if got := p.texts("A2", "B1", "B2", "E2"); got != "South|Q2|9100|=SUM(B2:D2)" {
		t.Fatalf("they're %q", got)
	}

	// With whole columns selected, it would be every row.
	was := p.v.Sheet().Rows()
	p.press("ctrl+space", "alt+d", "alt+i")
	if !reflect.DeepEqual(p.v.Sheet().Rows(), was) {
		t.Fatal("all rows were deleted")
	}
	p.press("alt+shift+d")
	if got := p.texts("B1"); got != "Q3" {
		t.Fatalf("it's %q", got)
	}

	p.write("5")
	p.v.DeleteRows()
	p.v.Undo()
	if !p.v.Editing() {
		t.Fatal("the edit ended")
	}
	p.press("esc")
	p.v.ReadOnly(true)
	was = p.v.Sheet().Rows()
	p.draw()
	p.press("alt+i", "alt+d", "alt+shift+i", "alt+shift+d", "O", "D")
	if !reflect.DeepEqual(p.v.Sheet().Rows(), was) {
		t.Fatal("it changed while it's read only")
	}
}

// TestPasteAfterInsert copies a row, and pastes it into one that's inserted then.
func TestPasteAfterInsert(t *testing.T) {
	t.Parallel()
	p := plainPage(NewSheet([]string{"1", "=A1*$A$3"}, []string{"2", "=A2*$A$3"}, []string{"10"}))
	p.v.Select(Range{At("A2"), At("B2")})
	p.draw()
	p.press("ctrl+c", "alt+i")
	p.take(tea.PasteMsg{Content: p.clip[0]})
	if got := p.texts("A2", "B2", "B3"); got != "2|=A2*$A$4|=A3*$A$4" {
		t.Fatalf("they're %q", got)
	}
	// Once what was copied is gone, its values are left.
	p.v.Go(At("A3"))
	p.draw()
	p.press("alt+d")
	p.v.Go(At("A7"))
	p.draw()
	p.take(tea.PasteMsg{Content: p.clip[0]})
	if got := p.texts("A7", "B7"); got != "2|20" {
		t.Fatalf("they're %q", got)
	}
}

// TestCopyFollows pastes what was copied after the sheet has changed around it.
func TestCopyFollows(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		formula string
		do      func(v *View)
		want    string // at B9, and the formula was at B1
	}{
		"nothing":                         {"=A1", func(*View) {}, "=A9"},
		"an insertion":                    {"=$A$5", func(v *View) { v.Go(At("A3")).InsertRows() }, "=$A$6"},
		"one that's undone":               {"=$A$5", func(v *View) { v.Go(At("A3")).InsertRows(); v.Undo() }, "=$A$5"},
		"one below the cells":             {"=SUM($A$1:$A$30)", func(v *View) { v.Go(At("A20")).InsertRows() }, "=SUM($A$1:$A$31)"},
		"a deletion":                      {"=$A$5", func(v *View) { v.Go(At("A3")).DeleteRows() }, "=$A$4"},
		"a deletion of what it refers to": {"=$A$5", func(v *View) { v.Go(At("A5")).DeleteRows(); v.Undo() }, "7"},
		"a deletion in a range":           {"=SUM($A$1:$A$5)", func(v *View) { v.Go(At("A5")).DeleteRows(); v.Undo() }, "8"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := New(NewSheet([]string{"1", tt.formula}).Set(At("A5"), "7"))
			v.Go(At("B1")).Copy()
			tt.do(v)
			v.Go(At("B9")).PasteText(v.clip.text)
			if got := v.Sheet().Text(At("B9")); got != tt.want {
				t.Fatalf("it's %q, want %q", got, tt.want)
			}
		})
	}
	t.Run("cut from a row that's deleted", func(t *testing.T) {
		t.Parallel()
		v := New(NewSheet([]string{"1"}, []string{"=A1*2"}))
		v.Go(At("A2")).Cut()
		v.DeleteRows()
		v.Go(At("C3")).PasteText(v.clip.text)
		if got := v.Sheet().Text(At("C3")); got != "=A1*2" {
			t.Fatalf("it's %q", got)
		}
	})
}

// TestUndoKeepsWidths sets a width after what's undone.
func TestUndoKeepsWidths(t *testing.T) {
	t.Parallel()
	v := New(sales()).Width(1, 9).Width(2, 10)
	v.Go(At("B2")).DeleteColumns()
	v.Width(4, 20)
	v.Undo()
	if want := map[int]int{1: 9, 2: 10, 5: 20}; !maps.Equal(v.widths, want) {
		t.Fatalf("they're %v, want %v", v.widths, want)
	}
}
