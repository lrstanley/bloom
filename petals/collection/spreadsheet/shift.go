// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// shift is rows or columns that are inserted, or deleted if n is below zero.
type shift struct {
	cols  bool // columns, and not rows
	at, n int
}

// back returns the shift that undoes s, but for what a deletion lost.
func (s shift) back() shift { s.n = -s.n; return s }

// strip returns the rows or columns that s is about, in a grid of a size.
func (s shift) strip(cols, rows int) Range {
	last := s.at + max(s.n, -s.n) - 1
	if s.cols {
		return Range{Ref{s.at, 0}, Ref{last, rows - 1}}
	}
	return Range{Ref{0, s.at}, Ref{cols - 1, last}}
}

// limit returns how many rows or columns a sheet can have.
func (s shift) limit() int {
	if s.cols {
		return maxCols
	}
	return maxRows
}

// index returns where a row or column goes, and whether it's still there.
func (s shift) index(i int) (int, bool) {
	switch {
	case i < s.at:
		return i, true
	case i < s.at-s.n:
		return s.at, false // deleted
	}
	return i + s.n, i+s.n < s.limit()
}

// ends returns where the first and the last of some rows or columns go. What's inserted between them is
// one of them, and only if all were deleted there are none.
func (s shift) ends(from, to int) (first, last int, ok bool) {
	if from > to {
		last, first, ok = s.ends(to, from)
		return first, last, ok
	}
	first, _ = s.index(from)
	last, held := s.index(to)
	if !held && s.n < 0 {
		last = s.at - 1
	}
	last = min(last, s.limit()-1) // as for a range that goes down to the end of the sheet
	return first, last, first <= last
}

// ref returns where a cell goes, and whether it's still there.
func (s shift) ref(r Ref) (Ref, bool) {
	var ok bool
	if s.cols {
		r.Col, ok = s.index(r.Col)
	} else {
		r.Row, ok = s.index(r.Row)
	}
	return r, ok
}

// text returns the text of a cell, in which a formula refers to where its cells went. That's also so for
// those with a $.
func (s shift) text(text string) string {
	return rewrite(text, func(first, last formulaRef) (formulaRef, formulaRef, bool) {
		var ok bool
		if s.cols {
			first.Col, last.Col, ok = s.ends(first.Col, last.Col)
		} else {
			first.Row, last.Row, ok = s.ends(first.Row, last.Row)
		}
		return first, last, ok
	})
}

// InsertRows inserts n empty rows before a row. Formulas go on referring to the same cells, and a range
// gets larger if that's within it. It does nothing if a cell would go past the end of the sheet.
func (s *Sheet) InsertRows(row, n int) *Sheet {
	s.shift(shift{at: row, n: max(n, 0)})
	return s
}

// InsertColumns inserts n empty columns before a column, as [Sheet.InsertRows] does with rows.
func (s *Sheet) InsertColumns(col, n int) *Sheet {
	s.shift(shift{cols: true, at: col, n: max(n, 0)})
	return s
}

// DeleteRows deletes n rows from a row on. What's below them moves up. Formulas that refer to a deleted
// cell are #REF!, and ranges get smaller.
func (s *Sheet) DeleteRows(row, n int) *Sheet {
	s.shift(shift{at: row, n: -max(n, 0)})
	return s
}

// DeleteColumns deletes n columns from a column on, as [Sheet.DeleteRows] does with rows.
func (s *Sheet) DeleteColumns(col, n int) *Sheet {
	s.shift(shift{cols: true, at: col, n: -max(n, 0)})
	return s
}

// fits reports whether a shift is possible, which it isn't if a cell would go past the end of the sheet.
func (s *Sheet) fits(by shift) bool {
	size, rows := s.Size()
	if !by.cols {
		size = rows
	}
	room := by.limit()
	return by.n != 0 && by.at >= 0 && by.at < room && by.n <= room-by.at && (size <= by.at || size+by.n <= room)
}

// shift inserts or deletes rows or columns, if that fits. It returns the cells that don't get their text
// back by undoing it: those that were deleted, and formulas.
func (s *Sheet) shift(by shift) (lost []change) {
	if !s.fits(by) {
		return nil
	}
	by.n = max(by.n, by.at-by.limit())
	for col := range s.cols {
		for _, c := range s.cols[col] {
			at := Ref{col, c.row}
			if _, held := by.ref(at); !held {
				lost = append(lost, change{at: at, from: c.text})
			} else if c.f != nil {
				if text := by.text(c.text); text != c.text {
					lost = append(lost, change{at: at, from: c.text})
					c.text = text
					c.val, c.f = read(text)
				}
			}
		}
	}
	if !by.cols {
		for i, col := range s.cols {
			from, _ := col.find(by.at)
			to, _ := col.find(by.at - min(by.n, 0))
			for _, c := range col[to:] {
				c.row += by.n
			}
			s.cols[i] = slices.Delete(col, from, to)
		}
	} else if by.at < len(s.cols) {
		if by.n > 0 {
			s.cols = slices.Insert(s.cols, by.at, make([]column, by.n)...)
		} else {
			s.cols = slices.Delete(s.cols, by.at, min(by.at-by.n, len(s.cols)))
		}
	}
	s.trim()
	s.version++
	s.gen++
	return lost
}

// InsertRows inserts as many empty rows as are selected, above them. Formulas go on referring to the
// same cells (see [Sheet.InsertRows]). It does nothing while whole columns are selected, or during an edit.
func (v *View) InsertRows() tea.Cmd { return v.restructure(false, 1) }

// InsertColumns inserts as many empty columns as are selected, before them. It does nothing while whole
// rows are selected, or during an edit.
func (v *View) InsertColumns() tea.Cmd { return v.restructure(true, 1) }

// DeleteRows deletes the rows that the selection is in (see [Sheet.DeleteRows]). It does nothing while
// whole columns are selected, or during an edit.
func (v *View) DeleteRows() tea.Cmd { return v.restructure(false, -1) }

// DeleteColumns deletes the columns that the selection is in. It does nothing while whole rows are
// selected, or during an edit.
func (v *View) DeleteColumns() tea.Cmd { return v.restructure(true, -1) }

// restructure inserts rows or columns where the selection is, or deletes them.
func (v *View) restructure(cols bool, sign int) tea.Cmd {
	if !v.restructures(cols) {
		return nil
	}
	r := v.Selection()
	w, h := r.Size()
	by := shift{cols: cols, at: r.From.Row, n: sign * h}
	if cols {
		by.at, by.n = r.From.Col, sign*w
	}
	if !v.sheet.fits(by) {
		return nil
	}
	all := v.extent()
	v.past.add(v.shift(by))
	return v.shifted(by, all)
}

// restructures reports whether rows or columns can be inserted or deleted. With whole columns selected, it
// would be all rows, which nobody means.
func (v *View) restructures(columns bool) bool {
	cols, rows := v.size()
	w, h := v.Selection().Size()
	if columns {
		h, rows = w, cols
	}
	return v.edit == nil && (h < rows || rows == 1)
}

// shift inserts or deletes rows or columns, and has the widths and what was copied follow. It returns
// what undoes it.
func (v *View) shift(by shift) step {
	s := step{shift: by, cells: v.sheet.shift(by)}
	if by.cols {
		widths := make(map[int]int, len(v.widths))
		s.widths = map[int]int{}
		for col, w := range v.widths {
			if to, held := by.index(col); held {
				widths[to] = w
			} else {
				s.widths[col] = w
			}
		}
		v.widths = widths
	}
	v.clip.shift(by)
	return s
}

// extent returns all cells in use, from the first on.
func (v *View) extent() Range {
	cols, rows := v.sheet.Size()
	return Range{To: Ref{max(cols-1, 0), max(rows-1, 0)}}
}

// shifted tells the program about rows or columns that were inserted or deleted, and selects where that
// was. The cells that were in use before it may be others now too.
func (v *View) shifted(by shift, before Range) tea.Cmd {
	after := v.extent()
	cmd := v.changed(Range{To: Ref{max(before.To.Col, after.To.Col), max(before.To.Row, after.To.Row)}})
	return tea.Batch(cmd, v.moving(func() {
		at, r := v.at, by.strip(v.size())
		if got := v.Selection(); by.cols && got.From.Col == r.From.Col && got.To.Col == r.To.Col ||
			!by.cols && got.From.Row == r.From.Row && got.To.Row == r.To.Row {
			v.at, v.anchor = v.clamp(v.at), v.clamp(v.anchor)
			return // it's there already
		}
		if by.cols {
			r.From.Row, r.To.Row = at.Row, at.Row
		} else {
			r.From.Col, r.To.Col = at.Col, at.Col
		}
		v.Select(Range{r.To, r.From})
	}))
}
