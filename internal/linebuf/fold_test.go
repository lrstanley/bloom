// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestFolds compares a text that has folds with one that doesn't have those lines at all.
func TestFolds(t *testing.T) {
	t.Parallel()
	rnd := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // A test.
	texts := []string{" ", "short", "a line that wraps more than once", "\ttab and 世界 wide", "x"}
	for round := range 400 {
		n := 1 + rnd.IntN(60)
		lines := make([]string, n)
		for i := range lines {
			lines[i] = texts[rnd.IntN(len(texts))]
		}

		var folds []Fold
		for range rnd.IntN(8) {
			from := rnd.IntN(n+2) - 1
			folds = append(folds, Fold{from, from + rnd.IntN(12) - 1})
		}
		hidden := make([]bool, n)
		for _, f := range folds {
			for i := f.From + 1; f.From >= 0 && i <= min(f.To, n-1); i++ {
				hidden[i] = true
			}
		}
		var kept []string
		var lineOf []int // of the lines without folds, in the text with them
		for i, s := range lines {
			if !hidden[i] {
				kept, lineOf = append(kept, s), append(lineOf, i)
			}
		}
		mode, width := []Mode{None, Words, Chars}[round%3], 5+rnd.IntN(30)
		x := newStore(strings.Join(lines, "\n")).Index(ansi.GraphemeWidth, mode, width).Fold(len(folds), func(i int) Fold { return folds[i] })
		want := newStore(strings.Join(kept, "\n")).Index(ansi.GraphemeWidth, mode, width)
		compareFolded(t, x, want, lineOf, folds)
		if t.Failed() {
			t.Fatalf("round %d: %d lines, mode %v, width %d, folds %v", round, n, mode, width, folds)
		}

		// A line that's hidden is at the end of the one before it that isn't.
		last := 0
		for i := range lines {
			if !hidden[i] {
				last = i
				continue
			}
			got, _ := x.CellOf(Pos{Line: i, Col: 1}, false, new([]int))
			at, _ := x.CellOf(Pos{Line: last, Col: len(lines[last])}, false, new([]int))
			if got != at || x.RowsBefore(i) != at || x.RowsOf(i) != 1 || x.Shown(Pos{Line: i}) != (Pos{last, len(lines[last])}) {
				t.Fatalf("round %d: the hidden line %d is on row %d, want %d", round, i, got, at)
			}
		}
	}
}

func compareFolded(t *testing.T, x, want Index, lineOf []int, folds []Fold) {
	t.Helper()
	var a, b []int
	at := func(p Pos) Pos { return Pos{Line: lineOf[p.Line], Col: p.Col} }
	if x.Total() != want.Total() || x.End() != at(want.End()) {
		t.Errorf("it has %d rows and ends at %v, want %d and %v", x.Total(), x.End(), want.Total(), at(want.End()))
		return
	}
	for row := -1; row <= want.Total(); row++ {
		for _, cell := range []int{-1, 0, 3, 6, 50} {
			if got, w := x.PosAt(row, cell, &a), at(want.PosAt(row, cell, &b)); got != w {
				t.Errorf("PosAt(%d, %d) = %v, want %v", row, cell, got, w)
			}
			if got, w := x.After(row, cell, &a), at(want.After(row, cell, &b)); got != w {
				t.Errorf("After(%d, %d) = %v, want %v", row, cell, got, w)
			}
			got, ok := x.CharAt(row, cell, &a)
			w, wok := want.CharAt(row, cell, &b)
			if ok != wok || ok && got != at(w) {
				t.Errorf("CharAt(%d, %d) = %v, %v, want %v, %v", row, cell, got, ok, w, wok)
			}
		}
		if row < 0 || row == want.Total() {
			continue
		}
		line, sub := x.LineAt(row)
		wl, ws := want.LineAt(row)
		if line != lineOf[wl] || sub != ws {
			t.Errorf("LineAt(%d) = %d, %d, want %d, %d", row, line, sub, lineOf[wl], ws)
		}
		p, wraps := x.RowEnd(row, &a)
		wp, ww := want.RowEnd(row, &b)
		if p != at(wp) || wraps != ww || x.EndsRow(p, row, &a) != want.EndsRow(wp, row, &b) {
			t.Errorf("RowEnd(%d) = %v, %v, want %v, %v", row, p, wraps, at(wp), ww)
		}
		if got, w := x.RowCells(row, new(RowMemo)), want.RowCells(row, new(RowMemo)); got != w {
			t.Errorf("RowCells(%d) = %q, want %q", row, got, w)
		}
	}
	for i, line := range lineOf {
		if x.RowsBefore(line) != want.RowsBefore(i) || x.RowsOf(line) != want.RowsOf(i) {
			t.Errorf("line %d is on row %d, want %d", line, x.RowsBefore(line), want.RowsBefore(i))
		}
	}
	for row := range want.Total() {
		line, sub := x.LineAt(row)
		wl, ws := want.LineAt(row)
		got, w := x.InSight(line, sub, 7, 0, nil), want.InSight(wl, ws, 7, 0, nil)
		for i := range w {
			w[i].Line = lineOf[w[i].Line]
		}
		if !slices.Equal(got, w) {
			t.Errorf("in sight from row %d: %v, want %v", row, got, w)
		}
	}
	if len(folds) > 0 && want.Total() > 0 {
		if got, w := x.BlockText(0, 0, 9, x.Total()-1), want.BlockText(0, 0, 9, want.Total()-1); got != w {
			t.Errorf("the block is %q, want %q", got, w)
		}
	}
}

// TestFoldsAreKept checks that the same folds are worked out once, and again after the
// text changed.
func TestFoldsAreKept(t *testing.T) {
	t.Parallel()
	s := newStore(strings.Repeat("a line\n", 50))
	fold := func() Index {
		return s.Index(ansi.GraphemeWidth, Words, 4).Fold(1, func(int) Fold { return Fold{2, 9} })
	}
	first := fold()
	if fold().Folds() != first.Folds() {
		t.Error("the same folds were worked out again")
	}
	wide := func() *Folds { return s.Index(ansi.GraphemeWidth, Words, 5).FoldAs(first.Folds()).Folds() }
	if w := wide(); fold().Folds() != first.Folds() || wide() != w {
		t.Error("those of two widths aren't both kept")
	}
	s.Edit(TextEdit{From: Pos{Line: 5}, To: Pos{Line: 5}, Text: "much longer than before "})
	if x := s.Index(ansi.GraphemeWidth, Words, 4).FoldAs(first.Folds()); x.Folds() == first.Folds() || x.RowsBefore(10) != x.RowsBefore(2)+2 {
		t.Error("the folds are still those of the text before")
	}
}

func BenchmarkFolds(b *testing.B) {
	s := newStore(strings.Repeat("a line of text that wraps\n", 200_000))
	folds := make([]Fold, 10_000)
	for i := range folds {
		folds[i] = Fold{i * 20, i*20 + 15}
	}
	var scratch []int
	b.ReportAllocs()
	for b.Loop() {
		x := s.Index(ansi.GraphemeWidth, Words, 10).Fold(len(folds), func(i int) Fold { return folds[i] })
		x.PosAt(100_000, 3, &scratch)
	}
}
