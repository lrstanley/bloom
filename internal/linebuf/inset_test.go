// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// modelRow is a row as a list of all rows has it: row t of text, or row sub of an inset
// (counted from 1) that comes after row t, or is above the first if that's -1.
type modelRow struct{ t, inset, sub int }

// TestInsets compares an index that has insets with one without, and a plain list of
// where they go.
func TestInsets(t *testing.T) {
	t.Parallel()
	rnd := rand.New(rand.NewPCG(5, 6)) //nolint:gosec // A test.
	texts := []string{" ", "short", "a line that wraps more than once", "\ttab and 世界 wide", "x"}
	for round := range 600 {
		n := 1 + rnd.IntN(30)
		lines := make([]string, n)
		for i := range lines {
			lines[i] = texts[rnd.IntN(len(texts))]
		}
		var folds []Fold
		for range rnd.IntN(4) {
			from := rnd.IntN(n)
			folds = append(folds, Fold{from, from + rnd.IntN(8)})
		}
		var insets []Inset
		for range rnd.IntN(8) {
			insets = append(insets, Inset{After: rnd.IntN(n+3) - 2, Rows: rnd.IntN(4)})
		}
		if round%4 == 0 {
			insets = append(insets, Inset{-1, 2}, Inset{n - 1, 1})
		}
		mode, width := []Mode{None, Words, Chars}[round%3], 5+rnd.IntN(30)
		s := newStore(strings.Join(lines, "\n"))
		want := s.Index(ansi.GraphemeWidth, mode, width).Fold(len(folds), func(i int) Fold { return folds[i] })
		x := want.Inset(insets)

		var model []modelRow
		put := func(line, t int) {
			for i, in := range insets {
				if min(max(in.After, -1), n-1) == line {
					for sub := range in.Rows {
						model = append(model, modelRow{t, i + 1, sub})
					}
				}
			}
		}
		put(-1, -1)
		for row := range want.Total() {
			line, sub := want.LineAt(row)
			model = append(model, modelRow{t: row})
			if sub == want.RowsOf(line)-1 {
				put(line, row)
			}
		}
		compareInsets(t, x, want, model)
		if t.Failed() {
			t.Fatalf("round %d: %q, mode %v, width %d, folds %v, insets %v", round, lines, mode, width, folds, insets)
		}
	}
}

func compareInsets(t *testing.T, x, want Index, model []modelRow) {
	t.Helper()
	var a, b []int
	if x.Total() != len(model) || x.End() != want.End() {
		t.Errorf("it has %d rows and ends at %v, want %d and %v", x.Total(), x.End(), len(model), want.End())
		return
	}
	rowOf := make([]int, want.Total()) // of each row of text
	for row, m := range model {
		if m.inset == 0 {
			rowOf[m.t] = row
		}
	}
	at := func(t int) int {
		if t < 0 {
			return -1
		}
		if t >= len(rowOf) {
			return len(model)
		}
		return rowOf[t]
	}
	shown := -1 // the last line that started
	start := 0
	for row, m := range model {
		line, sub := x.LineAt(row)
		if m.inset == 0 {
			if wl, ws := want.LineAt(m.t); wl != line {
				t.Errorf("row %d is of line %d, want %d", row, line, wl)
			} else if ws == 0 && line > 0 {
				shown, start = line, row
			}
		}
		if line != max(shown, 0) || sub != row-start || x.RowFor(line, sub) != row {
			t.Errorf("LineAt(%d) = %d, %d, want %d, %d, and it's row %d", row, line, sub, max(shown, 0), row-start, x.RowFor(line, sub))
		}
		for _, cell := range []int{0, 3, 50} {
			got, after := x.PosAt(row, cell, &a), x.After(row, cell, &a)
			_, ok := x.CharAt(row, cell, &a)
			var w, wafter Pos
			wok := false
			switch {
			case m.inset == 0:
				w, wafter = want.PosAt(m.t, cell, &b), want.After(m.t, cell, &b)
				_, wok = want.CharAt(m.t, cell, &b)
			case m.t >= 0:
				above, _ := want.LineAt(m.t)
				w = x.s.Clamp(Pos{above, math.MaxInt})
				wafter = w
			}
			if got != w || after != wafter || ok != wok {
				t.Errorf("cell %d of row %d is at %v to %v, %v, want %v to %v, %v", cell, row, got, after, ok, w, wafter, wok)
			}
		}
		if m.inset == 0 {
			p, wraps := x.RowEnd(row, &a)
			if wp, ww := want.RowEnd(m.t, &b); p != wp || wraps != ww || x.EndsRow(p, row, &a) != want.EndsRow(wp, m.t, &b) {
				t.Errorf("row %d ends at %v, %v, want %v, %v", row, p, wraps, wp, ww)
			}
			if got, w := x.RowCells(row, new(RowMemo)), want.RowCells(m.t, new(RowMemo)); got != w {
				t.Errorf("row %d has %q, want %q", row, got, w)
			}
		} else if x.RowCells(row, new(RowMemo)) != "" || x.EndsRow(x.PosAt(row, 50, &a), row, &a) {
			t.Errorf("row %d of an inset has text", row)
		}
		for _, n := range []int{-3, -1, 0, 1, 2} {
			if got, w := x.Move(row, n), at(max(m.t, 0)+n); got != w {
				t.Errorf("Move(%d, %d) = %d, want %d", row, n, got, w)
			}
		}
		down, up := row, row
		for down < len(model) && model[down].inset != 0 {
			down++
		}
		for up >= 0 && model[up].inset != 0 {
			up--
		}
		if x.Skip(row, false) != down || x.Skip(row, true) != up {
			t.Errorf("Skip(%d) = %d and %d, want %d and %d", row, x.Skip(row, false), x.Skip(row, true), down, up)
		}
		insight := x.InSight(line, sub, 6, 0, nil)
		for i, got := range insight {
			w := model[row+i]
			if got.Inset != w.inset || w.inset != 0 && (got.Sub != w.sub || got.Line != -1) {
				t.Errorf("row %d in sight from %d is %+v, want %+v", i, row, got, w)
			}
			if w.inset == 0 {
				if l, ls := want.LineAt(w.t); got.Line != l || got.Sub != ls {
					t.Errorf("row %d in sight from %d is %+v, want row %d of line %d", i, row, got, ls, l)
				}
			}
		}
		if len(insight) != min(6, len(model)-row) {
			t.Errorf("%d rows are in sight from %d", len(insight), row)
		}
	}
	for line := range x.s.Len() {
		for _, col := range []int{0, 2, 9} {
			p := Pos{line, col}
			got, cell := x.CellOf(p, false, &a)
			if w, wc := want.CellOf(p, false, &b); got != rowOf[w] || cell != wc {
				t.Errorf("CellOf(%v) = %d, %d, want %d, %d", p, got, cell, rowOf[w], wc)
			}
		}
	}
	if got, w := x.BlockText(0, 0, 9, x.Total()-1), want.BlockText(0, 0, 9, want.Total()-1); got != w {
		t.Errorf("the block is %q, want %q", got, w)
	}
}

// TestInsetsAreKept checks that the same insets are worked out once, and again after the
// text or the folds changed.
func TestInsetsAreKept(t *testing.T) {
	t.Parallel()
	s := newStore(strings.Repeat("a line\n", 50))
	index := func(folds int) Index {
		return s.Index(ansi.GraphemeWidth, Words, 4).Fold(folds, func(int) Fold { return Fold{2, 9} })
	}
	insets := []Inset{{20, 3}}
	first := index(0).Inset(insets)
	if index(0).Inset(insets).Insets() != first.Insets() || index(0).InsetAs(first.Insets()).Insets() != first.Insets() {
		t.Error("the same insets were worked out again")
	}
	if x := index(1).InsetAs(first.Insets()); x.Insets() == first.Insets() || x.Move(x.RowsBefore(20), 2) != x.RowsBefore(21) || x.RowsBefore(21) != 14*2+3 {
		t.Errorf("the insets are still those without folds: line 21 is on row %d", x.RowsBefore(21))
	}
	was := first.RowsBefore(21)
	s.Edit(TextEdit{From: Pos{Line: 5}, To: Pos{Line: 5}, Text: "much longer than before "})
	if x := index(0).InsetAs(first.Insets()); x.Insets() == first.Insets() || x.RowsBefore(21) <= was {
		t.Error("the insets are still those of the text before")
	}
}

func BenchmarkInsets(b *testing.B) {
	s := newStore(strings.Repeat("a line of text that wraps\n", 200_000))
	insets := make([]Inset, 10_000)
	for i := range insets {
		insets[i] = Inset{i * 20, 2}
	}
	var scratch []int
	b.ReportAllocs()
	for b.Loop() {
		x := s.Index(ansi.GraphemeWidth, Words, 10).Inset(insets)
		x.PosAt(100_000, 3, &scratch)
	}
}
