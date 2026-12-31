// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"math"
	"slices"
	"sort"
)

// Fold hides the lines after From, up to and with To. From stays, and stands for them.
type Fold struct{ From, To int }

// Folds is which lines are hidden, and how many rows they'd take. It isn't changed once
// it's made. A nil set hides nothing.
type Folds struct {
	given []Fold
	rev   uint64
	key   rowKey
	// Each is a run of hidden lines, from a up to b. before is how many rows the runs
	// before it hide, and row is the row that comes after the line it's folded into,
	// not counting those that are hidden.
	runs  []foldRun
	total int // how many rows are hidden
}

type foldRun struct{ a, b, before, row int }

// all returns how many rows are hidden.
func (f *Folds) all() int {
	if f == nil {
		return 0
	}
	return f.total
}

// find returns how many runs start at line or before it, and whether the last of them
// hides it.
func (f *Folds) find(line int) (n int, hidden bool) {
	n = sort.Search(len(f.runs), func(i int) bool { return f.runs[i].a > line })
	return n, n > 0 && line < f.runs[n-1].b
}

func (f *Folds) hides(line int) bool {
	_, hidden := f.find(line)
	return hidden
}

// Fold returns the index without the rows of the lines that n folds hide, which at
// returns. Folds can be inside each other and in any order.
func (x Index) Fold(n int, at func(i int) Fold) Index {
	x.folds = nil
	if n == 0 {
		return x
	}
	kept := &x.s.fold
	i := slices.IndexFunc(kept[:], func(f *Folds) bool { return x.fits(f) && f.same(n, at) })
	switch {
	case i < 0:
		copy(kept[1:], kept[:])
		kept[0] = x.hide(n, at, x.foldKey())
	case i > 0:
		kept[0], kept[i] = kept[i], kept[0]
	}
	if kept[0].total > 0 {
		x.folds = kept[0]
	}
	return x
}

// foldKey returns how the rows are made that folds hide. Lines that take a row each do so
// however wide it is.
func (x Index) foldKey() rowKey {
	if x.uniform {
		return rowKey{}
	}
	return x.key
}

// fits reports whether f was made for this index and the text as it is.
func (x Index) fits(f *Folds) bool { return f != nil && f.rev == x.s.Rev() && f.key == x.foldKey() }

// Folds returns the folds of the index, or nil if they hide nothing.
func (x Index) Folds() *Folds { return x.folds }

// FoldAs returns the index with folds that another has, maybe from before the text
// changed.
func (x Index) FoldAs(f *Folds) Index {
	if f == nil {
		return x
	}
	if slices.Contains(x.s.fold[:], f) && x.fits(f) {
		x.folds = f // without comparing each
		return x
	}
	return x.Fold(len(f.given), func(i int) Fold { return f.given[i] })
}

func (f *Folds) same(n int, at func(i int) Fold) bool {
	if len(f.given) != n {
		return false
	}
	for i, g := range f.given {
		if at(i) != g {
			return false
		}
	}
	return true
}

func (x Index) hide(n int, at func(i int) Fold, key rowKey) *Folds {
	f := &Folds{given: make([]Fold, n), runs: make([]foldRun, 0, n), rev: x.s.Rev(), key: key}
	for i := range f.given {
		f.given[i] = at(i)
	}
	folds := f.given
	byStart := func(a, b Fold) int { return a.From - b.From }
	if !slices.IsSortedFunc(folds, byStart) {
		folds = slices.Clone(folds)
		slices.SortFunc(folds, byStart)
	}
	for _, g := range folds {
		a, b := g.From+1, min(g.To, x.n-1)+1
		if g.From < 0 || a >= b {
			continue
		}
		if k := len(f.runs) - 1; k >= 0 && a <= f.runs[k].b {
			// It starts at a line that's hidden, or at one right before the run.
			f.runs[k].b = max(f.runs[k].b, b)
			continue
		}
		f.runs = append(f.runs, foldRun{a: a, b: b})
	}
	for i := range f.runs {
		r := &f.runs[i]
		start := x.rowsBefore(r.a)
		r.before, r.row = f.total, start-f.total
		if x.uniform {
			f.total += r.b - r.a
		} else {
			f.total += x.rowsBefore(r.b) - start
		}
	}
	return f
}

// RowsBefore returns how many rows the lines before line i take. For one that's folded,
// it's the last row of the line that stands for it.
func (x Index) RowsBefore(i int) int {
	if x.folds == nil {
		return x.rowsBefore(i)
	}
	n, hidden := x.folds.find(i)
	switch {
	case hidden:
		return x.folds.runs[n-1].row - 1
	case n == len(x.folds.runs):
		return x.rowsBefore(i) - x.folds.total
	}
	return x.rowsBefore(i) - x.folds.runs[n].before
}

// LineAt returns the line that row is in, and which of the line's rows it is, counted
// from 0. row is counted over all of the lines that aren't folded.
func (x Index) LineAt(row int) (line, sub int) { return x.lineAt(x.unfolded(row)) }

// unfolded returns which row it is, counted with those that are folded.
func (x Index) unfolded(row int) int {
	if x.folds == nil {
		return row
	}
	runs := x.folds.runs
	n := sort.Search(len(runs), func(i int) bool { return runs[i].row > row })
	if n == len(runs) {
		return row + x.folds.total
	}
	return row + runs[n].before
}

// Shown returns where p is shown. That's p, or the end of the line that stands for its
// line if that's folded.
func (x Index) Shown(p Pos) Pos {
	if x.folds == nil {
		return p
	}
	if n, hidden := x.folds.find(p.Line); hidden {
		return x.s.Clamp(Pos{Line: x.folds.runs[n-1].a - 1, Col: math.MaxInt})
	}
	return p
}

// End returns the end of the last line that's shown.
func (x Index) End() Pos { return x.Shown(x.s.End()) }

// after returns the line that's shown after line.
func (x Index) after(line int) int {
	line++
	if x.folds != nil {
		if n, hidden := x.folds.find(line); hidden {
			return x.folds.runs[n-1].b
		}
	}
	return line
}
