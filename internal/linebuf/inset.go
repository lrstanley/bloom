// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"math"
	"slices"
	"sort"
)

// Inset is rows after a line that show no text. Those after line -1 are above the first
// line, and those after a line past the last are after the last.
type Inset struct{ After, Rows int }

// Insets is where insets go among the rows of the lines. It isn't changed once it's made.
// A nil set has none.
type Insets struct {
	given []Inset
	rev   uint64
	key   rowKey
	folds *Folds
	// runs are those that are shown, in order.
	runs  []insetRun
	lead  int // how many rows are above the first line
	total int
}

// insetRun is an inset that's shown. It comes after line, and starts at row, with before
// rows of other insets above it. of is its index in those given.
type insetRun struct{ line, row, rows, before, of int }

func (in *Insets) all() int {
	if in == nil {
		return 0
	}
	return in.total
}

// Inset returns the index with insets between the rows of its lines. It's done after
// [Index.Fold], since an inset after a line that's folded isn't shown.
//
// It takes any type like [Inset], since there can be one for each line of a long text, and
// each is compared with those of the last frame.
func (x Index) Inset[T ~struct{ After, Rows int }](insets []T) Index {
	x.insets = nil
	if len(insets) == 0 || x.n == 0 {
		return x
	}
	kept := &x.s.insets
	i := slices.IndexFunc(kept[:], func(in *Insets) bool { return x.insetsFit(in) && same(in.given, insets) })
	switch {
	case i < 0:
		copy(kept[1:], kept[:])
		given := make([]Inset, len(insets))
		for i := range given {
			given[i] = Inset(insets[i])
		}
		kept[0] = x.inset(given)
	case i > 0:
		kept[0], kept[i] = kept[i], kept[0]
	}
	if kept[0].total > 0 {
		x.insets = kept[0]
	}
	return x
}

// Insets returns the insets of the index, or nil if none are shown.
func (x Index) Insets() *Insets { return x.insets }

// InsetAs returns the index with insets that another has, maybe from before the text or
// the folds changed.
func (x Index) InsetAs(in *Insets) Index {
	if in == nil {
		return x
	}
	if slices.Contains(x.s.insets[:], in) && x.insetsFit(in) {
		x.insets = in // without comparing each
		return x
	}
	return x.Inset(in.given)
}

func (x Index) insetsFit(in *Insets) bool {
	return in != nil && in.rev == x.s.Rev() && in.key == x.foldKey() && in.folds == x.folds
}

func same[T ~struct{ After, Rows int }](given []Inset, insets []T) bool {
	if len(given) != len(insets) {
		return false
	}
	for i, g := range given {
		if Inset(insets[i]) != g {
			return false
		}
	}
	return true
}

func (x Index) inset(given []Inset) *Insets {
	in := &Insets{given: given, runs: make([]insetRun, 0, len(given)), rev: x.s.Rev(), key: x.foldKey(), folds: x.folds}
	for i, g := range given {
		line := min(max(g.After, -1), x.n-1)
		if g.Rows > 0 && (line < 0 || x.folds == nil || !x.folds.hides(line)) {
			in.runs = append(in.runs, insetRun{line: line, rows: g.Rows, of: i})
		}
	}
	byLine := func(a, b insetRun) int { return a.line - b.line }
	if !slices.IsSortedFunc(in.runs, byLine) {
		slices.SortStableFunc(in.runs, byLine)
	}
	for i := range in.runs {
		r := &in.runs[i]
		r.before, r.row = in.total, in.total
		if r.line < 0 {
			in.lead += r.rows
		} else {
			r.row += x.textBefore(r.line) + x.RowsOf(r.line)
		}
		in.total += r.rows
	}
	return in
}

// A row is counted in one of two ways: over what's shown, or only over the rows of text.
// The methods of an index take and return the first, unless they say otherwise.

// text returns which row of text a row is. For one of an inset, that's the row of text
// above it, or the first one, and k is the index of the inset's run. Otherwise k is -1.
func (x Index) text(row int) (t, k int) {
	if x.insets == nil {
		return row, -1
	}
	runs := x.insets.runs
	n := sort.Search(len(runs), func(i int) bool { return runs[i].row > row })
	if n == 0 {
		return row, -1
	}
	r := &runs[n-1]
	if row < r.row+r.rows {
		return max(r.row-r.before-1, 0), n - 1
	}
	return row - r.before - r.rows, -1
}

// OnInset reports whether row is one of an inset.
func (x Index) OnInset(row int) bool {
	_, k := x.text(row)
	return k >= 0
}

// shown returns the row that row t of text is.
func (x Index) shown(t int) int {
	if x.insets == nil {
		return t
	}
	runs := x.insets.runs
	n := sort.Search(len(runs), func(i int) bool { return runs[i].row-runs[i].before > t })
	if n == len(runs) {
		return t + x.insets.total
	}
	return t + runs[n].before
}

// runsOf returns the runs of the insets after line.
func (x Index) runsOf(line int) (from, to int) {
	runs := x.insets.runs
	from = sort.Search(len(runs), func(i int) bool { return runs[i].line >= line })
	for to = from; to < len(runs) && runs[to].line == line; {
		to++
	}
	return from, to
}

// RowFor returns the row that's sub rows after the first row of line, no further than the
// last of them. The rows of the insets after a line are counted as its own, after those of
// its text. Those above the first line are the first rows of that line.
func (x Index) RowFor(line, sub int) int {
	start, rows := x.textBefore(line), x.RowsOf(line)
	if x.insets != nil {
		start = x.shown(start)
		if line == 0 {
			start = 0
			rows += x.insets.lead
		}
		for from, to := x.runsOf(line); from < to; from++ {
			rows += x.insets.runs[from].rows
		}
	}
	return start + min(max(sub, 0), rows-1)
}

// LineAt returns the line that row is in, and which of the line's rows it is, counted from
// 0 as [Index.RowFor] does.
func (x Index) LineAt(row int) (line, sub int) {
	t, k := x.text(row)
	line, sub = x.lineAt(x.unfolded(t))
	if x.insets == nil {
		return line, sub
	}
	if k >= 0 {
		line = max(x.insets.runs[k].line, 0)
	}
	return line, row - x.RowFor(line, 0)
}

// RowsBefore returns the first row of the text of line i. For one that's folded, it's the
// last row of the line that stands for it.
func (x Index) RowsBefore(i int) int { return x.shown(x.textBefore(i)) }

// Move returns the row of text that's n rows of text after row, or before it for a
// negative n. It's -1 for one before the first, and [Index.Total] for one past the last.
func (x Index) Move(row, n int) int {
	t, _ := x.text(row)
	switch t += n; {
	case t < 0:
		return -1
	case t >= x.total-x.folds.all():
		return x.Total()
	}
	return x.shown(t)
}

// Skip returns row, or if an inset is there, the nearest row of text after it, or before
// it with up set. Past the last one, it's [Index.Total], and before the first, -1.
func (x Index) Skip(row int, up bool) int {
	t, k := x.text(row)
	switch {
	case k < 0:
		return row
	case !up && x.insets.runs[k].line >= 0:
		return x.Move(row, 1)
	case up && x.insets.runs[k].line < 0:
		return -1
	}
	return x.shown(t)
}

// insetEnd returns where a pointer on a row of the inset of run k puts a caret: at the end
// of the line above, or the start of the text.
func (x Index) insetEnd(k int) Pos {
	line := x.insets.runs[k].line
	if line < 0 {
		return Pos{}
	}
	return x.s.Clamp(Pos{Line: line, Col: math.MaxInt})
}
