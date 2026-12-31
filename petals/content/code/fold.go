// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
)

// Folding shows a sign beside each line that starts a block. A click on it folds the
// block away, so that only its first line is left, and another opens it again. The keys
// for it only work with this on.
//
// By default, a block is a line and those after it that are indented more. [View.FoldBy]
// changes that.
//
// A fold opens when something in it is gone to, such as a match of the search.
func (v *View) Folding(enabled bool) *View {
	v.folding = enabled
	if !enabled {
		v.UnfoldAll()
	}
	return v
}

// Folds reports whether [View.Folding] is on.
func (v *View) Folds() bool { return v.folding }

// FoldBy sets fn to say what the blocks are, for example from a language server. It
// returns the last line of the block that starts at line, which is after line, or false
// if none does. It runs for each line in sight whenever the view is drawn. nil restores
// the default.
func (v *View) FoldBy(fn func(line int) (to int, ok bool)) *View { v.foldBy = fn; return v }

// foldStart reports whether a block starts at line.
func (v *View) foldStart(line int) bool {
	if v.foldBy != nil {
		to, ok := v.foldBy(line)
		return ok && to > line
	}
	n, ok := v.indentAt(line)
	if !ok {
		return false
	}
	const near = 20 // blank lines
	for i := line + 1; i < min(v.buf.Len(), line+near); i++ {
		if m, text := v.indentAt(i); text {
			return m > n
		}
	}
	return false
}

// foldEnd returns the last line of the block that starts at line, or line if none does.
func (v *View) foldEnd(line int) int {
	if !v.foldStart(line) {
		return line
	}
	if v.foldBy != nil {
		to, _ := v.foldBy(line)
		return min(to, v.buf.Len()-1)
	}
	n, _ := v.indentAt(line)
	end := line
	for i := line + 1; i < v.buf.Len(); i++ {
		m, ok := v.indentAt(i)
		if ok && m <= n {
			break
		}
		if ok {
			end = i // the blank lines after a block aren't a part of it
		}
	}
	return end
}

// FoldedAt returns the fold that line is in, or that it stands for, and whether there's
// one. Of folds inside each other, it's the outer one.
func (v *View) FoldedAt(line int) (bloom.Fold, bool) {
	v.sync()
	i, _ := slices.BinarySearchFunc(v.closed, line, func(f bloom.Fold, line int) int { return f.To - line })
	if i < len(v.closed) && v.closed[i].From <= line {
		return v.closed[i], true
	}
	return bloom.Fold{}, false
}

// setFolds sets the folds, which are in order.
func (v *View) setFolds(folds []bloom.Fold) {
	v.folds, v.closed = folds, v.closed[:0]
	for _, f := range folds {
		if n := len(v.closed); n > 0 && f.From <= v.closed[n-1].To {
			v.closed[n-1].To = max(v.closed[n-1].To, f.To)
			continue
		}
		v.closed = append(v.closed, f)
	}
}

// hidden reports whether line is folded away.
func (v *View) hidden(line int) bool {
	f, ok := v.FoldedAt(line)
	return ok && line > f.From
}

// Fold folds the block away that starts at line, or else the closest one that it's in,
// and reports whether there was one to fold.
func (v *View) Fold(line int) bool {
	v.sync()
	if f, ok := v.FoldedAt(line); ok {
		line = f.From // what's around it is next
	}
	if _, closed := v.FoldedAt(line); !closed && v.foldStart(line) {
		return v.FoldLines(line, v.foldEnd(line))
	}
	for i := line - 1; i >= max(line-far, 0); i-- {
		if v.foldStart(i) {
			if to := v.foldEnd(i); to >= line {
				return v.FoldLines(i, to)
			}
		}
	}
	return false
}

// FoldLines folds the lines after from away, up to and with to, whether they are a block
// or not.
func (v *View) FoldLines(from, to int) bool {
	v.sync()
	f := bloom.Fold{From: max(from, 0), To: min(to, v.buf.Len()-1)}
	if f.To <= f.From || slices.Contains(v.folds, f) {
		return false
	}
	// The outer ones come first among those that start at the same line.
	i, _ := slices.BinarySearchFunc(v.folds, f, compareFolds)
	v.setFolds(slices.Insert(v.folds, i, f))
	return true
}

func compareFolds(a, b bloom.Fold) int {
	if a.From != b.From {
		return a.From - b.From
	}
	return b.To - a.To
}

// Unfold opens the fold that line is in, or that it stands for, and reports whether there
// was one. The folds inside it stay as they are, unless line is in one of them.
func (v *View) Unfold(line int) bool {
	v.sync()
	n := len(v.folds)
	v.setFolds(slices.DeleteFunc(v.folds, func(f bloom.Fold) bool { return f.From <= line && line <= f.To }))
	return len(v.folds) != n
}

// ToggleFold opens the fold at line, or folds its block away.
func (v *View) ToggleFold(line int) bool { return v.Unfold(line) || v.Fold(line) }

// FoldAll folds all blocks away, with those inside each other.
func (v *View) FoldAll() *View {
	v.sync()
	var out []bloom.Fold
	if v.foldBy != nil {
		for i := range v.buf.Len() {
			if to := v.foldEnd(i); to > i {
				out = append(out, bloom.Fold{From: i, To: to})
			}
		}
		slices.SortFunc(out, compareFolds)
		v.setFolds(out)
		return v
	}
	type block struct{ line, indent int }
	var open []block
	last := -1 // the last line that isn't blank
	closeTo := func(indent int) {
		for k := len(open) - 1; k >= 0 && open[k].indent >= indent; k-- {
			if last > open[k].line {
				out = append(out, bloom.Fold{From: open[k].line, To: last})
			}
			open = open[:k]
		}
	}
	for i := range v.buf.Len() {
		n, ok := v.indentAt(i)
		if !ok {
			continue
		}
		closeTo(n)
		open = append(open, block{i, n})
		last = i
	}
	closeTo(0)
	slices.SortFunc(out, compareFolds)
	v.setFolds(out)
	return v
}

// UnfoldAll opens all folds.
func (v *View) UnfoldAll() *View { v.sync(); v.setFolds(nil); return v }

// moveFolds moves the folds with the text. One whose first line was removed opens.
func (v *View) moveFolds(c bloom.Change) {
	if from, to, end := c.Span(); len(v.folds) == 0 || from.Line == to.Line && to.Line == end.Line {
		return
	}
	line := func(i int) int { return c.MapAfter(bloom.Pos{Line: i}).Line }
	folds := v.folds[:0]
	for _, f := range v.folds {
		from, to := line(f.From), line(f.To)
		if to > from && line(f.From+1) > from {
			folds = append(folds, bloom.Fold{From: from, To: to})
		}
	}
	slices.SortFunc(folds, compareFolds)
	v.setFolds(slices.Compact(folds))
}

// foldSign returns the sign beside line.
func (v *View) foldSign(line int) (sign string, closed bool) {
	st := v.drawn.st
	if f, ok := v.FoldedAt(line); ok && f.From == line {
		return st.FoldClosed, true
	}
	if v.foldStart(line) {
		return st.FoldOpen, false
	}
	return "", false
}

// foldText returns what's said after a line that stands for a fold.
func (v *View) foldText(line int) string {
	f, ok := v.FoldedAt(line)
	if !ok || f.From != line {
		return ""
	}
	n := f.To - f.From
	s := " " + v.drawn.st.FoldMore + " " + strconv.Itoa(n) + " line"
	return s + strings.Repeat("s", min(n-1, 1))
}
