// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"math"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// RowAt returns the line that row y shows, and the cells of the line that
// the row takes, from a up to end. For the last row of a line, end is
// [math.MaxInt]. The starts of wrapped rows are computed in scratch. A row
// of an inset gives the row of text above it, or the first one.
func (r Index) RowAt(y int, scratch *[]int) (line, a, end int) {
	t, _ := r.text(y)
	line, sub := r.lineAt(r.unfolded(t))
	if r.Uniform() || r.RowsOf(line) == 1 {
		return line, 0, math.MaxInt
	}
	starts := r.s.RowStarts(line, r.key.method, r.key.width, r.key.mode, scratch)
	a, end = starts[sub], math.MaxInt
	if sub+1 < len(starts) {
		end = starts[sub+1]
	}
	return line, a, end
}

// PosAt returns the position in the text of the character drawn at cell of
// row. A cell past the row's text gives the end of the row. On a row that
// its line wraps after, that is where the next row starts. A row before the
// first gives the start of the text, and one past the last gives its end. A
// row of an inset gives the end of the line above it.
func (r Index) PosAt(row, cell int, scratch *[]int) Pos {
	switch {
	case r.s.Len() == 0 || row < 0:
		return Pos{}
	case row >= r.Total():
		return r.End()
	}
	if _, k := r.text(row); k >= 0 {
		return r.insetEnd(k)
	}
	line, a, end := r.RowAt(row, scratch)
	return r.s.Clamp(Pos{Line: line, Col: r.s.ByteAt(line, r.key.method, r.rowCell(a, end, cell))})
}

// rowCell converts cell of a row to a cell of its line, where the row takes
// the line's cells from a up to end. On a row that the line wraps after, a
// cell past the row's text gives end, where the next row starts. Such a cell
// is at or past end, or past the wrap width, among the spaces that hang off
// a row wrapped at words.
func (r Index) rowCell(a, end, cell int) int {
	c := a + max(cell, 0)
	if end != math.MaxInt && (c >= end || cell >= r.key.width) {
		return end
	}
	return c
}

// After returns the position after the character drawn at cell of row, for
// the same cell as [Index.PosAt]. That is where the next character starts,
// or the end of the row. For a cell past the text of the row, it returns
// what PosAt does.
func (r Index) After(row, cell int, scratch *[]int) Pos {
	p := r.PosAt(row, cell, scratch)
	if _, k := r.text(row); k >= 0 || row < 0 || row >= r.Total() {
		return p
	}
	line, a, end := r.RowAt(row, scratch)
	last := r.s.Measure(r.key.method).Width(line)
	if end != math.MaxInt {
		last = min(last, end)
	}
	for c := r.rowCell(a, end, cell) + 1; c <= last; c++ {
		if q := r.s.Clamp(Pos{Line: line, Col: r.s.ByteAt(line, r.key.method, c)}); q != p {
			return q
		}
	}
	return p
}

// CharAt returns the position of the character drawn at cell of row. It
// returns false when there is none, for example for a cell past the text of
// the row.
func (r Index) CharAt(row, cell int, scratch *[]int) (Pos, bool) {
	if r.s.Len() == 0 || cell < 0 || row < 0 || row >= r.Total() {
		return Pos{}, false
	}
	if _, k := r.text(row); k >= 0 {
		return Pos{}, false
	}
	line, a, end := r.RowAt(row, scratch)
	last := r.s.Measure(r.key.method).Width(line)
	if end != math.MaxInt {
		last = min(end, a+r.key.width)
	}
	if a+cell >= last {
		return Pos{}, false
	}
	return r.s.Clamp(Pos{Line: line, Col: r.s.ByteAt(line, r.key.method, a+cell)}), true
}

// CellOf returns the row, and the cell of the row, that position p is drawn
// at. p is clamped to the text first. A position where a line wraps is at
// the start of the row after the wrap. With end set, it is past the cells of
// the row before the wrap instead, like a caret at the end of a row.
func (r Index) CellOf(p Pos, end bool, scratch *[]int) (row, cell int) {
	if r.s.Len() == 0 {
		return 0, 0
	}
	if p = r.s.Clamp(p); r.folds != nil {
		p = r.Shown(p)
	}
	c := r.s.CellOf(p.Line, r.key.method, p.Col)
	row = r.RowsBefore(p.Line)
	if r.Uniform() || r.RowsOf(p.Line) == 1 {
		return row, c
	}
	starts := r.s.RowStarts(p.Line, r.key.method, r.key.width, r.key.mode, scratch)
	k, found := slices.BinarySearch(starts, c)
	if !found {
		k--
	}
	k = max(k, 0)
	if end && k > 0 && c == starts[k] {
		return row + k - 1, c - starts[k-1]
	}
	return row + k, c - starts[k]
}

// CaretIn is [Index.CellOf] for drawing a caret. On a wrapped row, the
// spaces that hang off the row put some positions past its width. CaretIn
// returns the first column past the width for all of them.
func (r Index) CaretIn(p Pos, end bool, scratch *[]int) (row, cell int) {
	row, cell = r.CellOf(p, end, scratch)
	if !r.Uniform() {
		cell = min(cell, r.key.width)
	}
	return row, cell
}

// RowEnd returns the end of row, where the end key moves a caret to. On the
// last row of a line, that is the end of the line. On a row that the line
// wraps after, it is the place the line wraps, where the next row starts.
// That is after any spaces that hang off a row wrapped at words.
//
// wraps reports whether p is the place that the line wraps after the row. A
// tab that the line wraps inside has no position there. The row then ends
// before the tab, and wraps is false.
func (r Index) RowEnd(row int, scratch *[]int) (p Pos, wraps bool) {
	line, _, end := r.RowAt(row, scratch)
	if end == math.MaxInt {
		return r.s.Clamp(Pos{Line: line, Col: math.MaxInt}), false
	}
	p = r.s.Clamp(Pos{Line: line, Col: r.s.ByteAt(line, r.key.method, end)})
	return p, r.s.CellOf(line, r.key.method, p.Col) == end
}

// EndsRow reports whether p, which must be clamped, is the end of row and
// the place that row's line wraps after it. A caret at the end of such a row
// is at that place.
func (r Index) EndsRow(p Pos, row int, scratch *[]int) bool {
	if _, k := r.text(row); k >= 0 || row < 0 || row >= r.Total() {
		return false
	}
	line, _, end := r.RowAt(row, scratch)
	return end != math.MaxInt && p.Line == line && r.s.CellOf(line, r.key.method, p.Col) == end
}

// AtColumn returns the position on row at the character boundary nearest to
// column. The position is never inside a wide character or a tab. For a
// column at or past the row's cells, it is the end of the row, as
// [Index.RowEnd] returns it. The bool reports whether the position is the
// place that the line wraps after the row.
func (r Index) AtColumn(row, column int, scratch *[]int) (Pos, bool) {
	line, a, end := r.RowAt(row, scratch)
	last := r.s.Measure(r.key.method).Width(line)
	if end != math.MaxInt {
		// The cells that the row shows, without the spaces that hang off it.
		last = min(end, a+r.key.width)
	}
	c := a + max(column, 0)
	if c >= last {
		return r.RowEnd(row, scratch)
	}
	// p is the character that the column falls in. Look for the next one.
	p := r.s.Clamp(Pos{Line: line, Col: r.s.ByteAt(line, r.key.method, c)})
	pc := r.s.CellOf(line, r.key.method, p.Col)
	if pc >= c {
		return p, false
	}
	for k := c + 1; k <= last; k++ {
		q := r.s.Clamp(Pos{Line: line, Col: r.s.ByteAt(line, r.key.method, k)})
		if q == p {
			continue
		}
		qc := r.s.CellOf(line, r.key.method, q.Col)
		if qc-c >= c-pc {
			break
		}
		if qc >= last {
			return r.RowEnd(row, scratch)
		}
		return q, false
	}
	return p, false
}

// BlockText returns the text of the cells from x0 to x1 of each row from y0
// to y1, all inclusive, with one line for each row as laid out. The spaces
// at the end of each row, and the empty rows at the end, are left out. The
// rows up to y1 must be rows of r. Those of insets are skipped.
func (r Index) BlockText(x0, y0, x1, y1 int) string {
	var b strings.Builder
	var scratch []int
	first := true
	for y := max(y0, 0); y <= y1; y++ {
		if _, k := r.text(y); k >= 0 {
			continue
		}
		if !first {
			b.WriteByte('\n')
		}
		first = false
		line, a, end := r.RowAt(y, &scratch)
		lo, hi := a+x0, min(a+x1, end-1)
		b.WriteString(strings.TrimRight(r.s.CellText(line, r.key.method, lo, hi), " "))
	}
	return strings.TrimRight(b.String(), "\n")
}

// RowMemo keeps the cells of the row that [Index.RowCells] last cut.
type RowMemo struct {
	s     *Store
	rev   uint64
	key   rowKey
	y     int
	cells string
}

// RowCells returns the cells of row y, from its first cell to its end. The
// result is kept in m for the next call, because reading the cells of a
// selection asks for each cell of a row in turn. A row of an inset has none.
func (r Index) RowCells(y int, m *RowMemo) string {
	y, k := r.text(y)
	if k >= 0 {
		return ""
	}
	y = r.unfolded(y)
	if m.s == r.s && m.rev == r.s.Rev() && m.key == r.key && m.y == y {
		return m.cells
	}
	r.folds, r.insets = nil, nil // y is counted with the lines that are folded
	var scratch []int
	line, a, b := r.RowAt(y, &scratch)
	*m = RowMemo{s: r.s, rev: r.s.Rev(), key: r.key, y: y, cells: r.s.CutRow(line, r.key.method, a, b, nil)}
	return m.cells
}

// RowSpan is a visible row: the cells from A up to B of line Line. Sub is
// which of the line's rows it is, counted from 0.
//
// A row of an inset has a Line of -1. Inset is then its index plus one, and
// Sub is which of its rows it is.
type RowSpan struct{ Line, Sub, A, B, Inset int }

// Covered returns which cells of row the text from from up to to covers, and
// whether it covers any. row is one of the visible rows. The cells run from
// lo up to hi, and are cells of the line. When the text goes on past the
// row, hi is [math.MaxInt], to include the line break or the wrap after the
// row.
func (r Index) Covered(row RowSpan, from, to Pos) (lo, hi int, ok bool) {
	if row.Line < from.Line || row.Line > to.Line {
		return 0, 0, false
	}
	last := r.Uniform() || row.Sub == r.RowsOf(row.Line)-1
	lo, hi = row.A, math.MaxInt
	if row.Line == from.Line {
		lo = max(lo, r.s.CellOf(row.Line, r.key.method, from.Col))
		if lo >= row.B && !last {
			return 0, 0, false // the text starts on a later row of the line
		}
	}
	if row.Line == to.Line {
		if c := r.s.CellOf(row.Line, r.key.method, to.Col); c < row.B || last {
			hi = c
		}
	}
	return lo, hi, lo < hi
}

// InSight appends to out the rows visible in a viewport, and returns it. The
// viewport is h rows tall, and its top row is row sub of line, counted as
// [Index.RowFor] does. A line that
// is not wrapped gives its cells from column col on. A wrapped line gives
// each of its rows. No row has more cells than the wrap width.
func (r Index) InSight(line, sub, h, col int, out []RowSpan) []RowSpan {
	// This gives the widths of lines, but leaves Widest unset, because the
	// caller already has it.
	m := Measure{s: r.s, method: r.key.method}
	var scratch []int
	// inset adds the rows from sub on of the insets after a line, and returns
	// how many of the rows to skip are left.
	y := 0
	inset := func(after, sub int) int {
		if r.insets == nil {
			return sub
		}
		for k, to := r.runsOf(after); k < to; k++ {
			run := &r.insets.runs[k]
			for ; sub < run.rows && y < h; sub++ {
				out = append(out, RowSpan{Line: -1, Inset: run.of + 1, Sub: sub})
				y++
			}
			sub = max(sub-run.rows, 0)
		}
		return sub
	}
	if line == 0 {
		sub = inset(-1, sub)
	}
	for ; y < h && line < r.s.Len(); line = r.after(line) {
		if r.Uniform() || r.RowsOf(line) == 1 {
			if sub == 0 {
				out = append(out, RowSpan{Line: line, A: col, B: col + r.key.width})
				y++
			}
			inset(line, max(sub-1, 0))
			sub = 0
			continue
		}
		starts := r.s.RowStarts(line, r.key.method, r.key.width, r.key.mode, &scratch)
		end := m.Width(line)
		for k := sub; k < len(starts) && y < h; k++ {
			rowEnd := end
			if k+1 < len(starts) {
				rowEnd = starts[k+1]
			}
			out = append(out, RowSpan{Line: line, Sub: k, A: starts[k], B: min(rowEnd, starts[k]+r.key.width)})
			y++
		}
		inset(line, max(sub-len(starts), 0))
		sub = 0
	}
	return out
}

// CountRows returns how many rows the store's lines take when wrapped to w
// cells with mode, measured with method. It stops counting once it reaches
// most. Use it to tell whether the lines fill a height, without counting all
// of them.
func (b *Store) CountRows(method ansi.Method, mode Mode, w, most int) int {
	m := b.Measure(method)
	h := 0
	var starts []int
	for i := 0; i < b.Len() && h < most; i++ {
		if m.Width(i) <= w {
			h++
			continue
		}
		h += len(b.RowStarts(i, method, w, mode, &starts))
	}
	return h
}
