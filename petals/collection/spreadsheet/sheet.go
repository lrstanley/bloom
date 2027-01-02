// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"iter"
	"math"
	"slices"
	"strings"
)

// Sheet holds the cells of a spreadsheet, and works out their formulas. It doesn't draw
// anything. A [View] does. Make one with [NewSheet].
//
// A formula is worked out when its value is asked for after something changed, so a change
// takes as long in a large sheet as in a small one. A sheet must not be used by several
// goroutines at once.
type Sheet struct {
	cols  []column // none at the end is empty
	funcs map[string]Func

	version uint64 // goes up with each change
	gen     uint64 // goes up each time that the results of formulas may have changed
	walks   uint64 // goes up each time that [Sheet.reaches] runs
}

// column has the cells of a column that hold something, by row.
type column []*cell

// find returns the index of the first cell from a row on, and whether that's in the row.
func (c column) find(row int) (i int, ok bool) {
	if row >= 0 && row < len(c) && c[row].row == row {
		return row, true // most columns have no gaps
	}
	return slices.BinarySearchFunc(c, row, func(c *cell, row int) int { return c.row - row })
}

// cell is a cell that holds something.
type cell struct {
	row  int
	text string
	val  Value
	f    *formula // nil if it holds no formula

	// For a formula, gen is the generation that val is of. The others are for
	// [Sheet.resolve], and mean something only if visited is the sheet's generation.
	gen, visited uint64
	index, low   int
	loop         bool // it refers to itself

	seen uint64 // the last of [Sheet.walks] that got here
}

// NewSheet returns a sheet with what's in rows, as [Sheet.Set] takes it. For example, they can be
// the records of a CSV file.
func NewSheet(rows ...[]string) *Sheet {
	s := &Sheet{version: 1, gen: 1}
	for row, texts := range rows {
		for col, text := range texts {
			s.Set(Ref{col, row}, text)
		}
	}
	return s
}

// Set writes a text into a cell, as if the user had typed it. A number or TRUE can be used in
// formulas as such. A text that starts with = is a formula, and one that starts with ' is
// shown as it is, without the '. With "", the cell is empty.
//
// It does nothing for a cell that no sheet has, which are those after column XFD or row 1048576.
func (s *Sheet) Set(at Ref, text string) *Sheet {
	if !at.valid() || s.Text(at) == text {
		return s
	}
	s.version++
	s.gen++
	if text == "" {
		s.remove(at)
		return s
	}
	c := &cell{row: at.Row, text: text}
	c.val, c.f = read(text)
	s.put(at, c)
	return s
}

// replace writes one of the texts of each change. It's for many at once, for which [Sheet.Set] would move
// all cells below each time.
func (s *Sheet) replace(cs []change, text func(c change) string) {
	added := map[int]column{}
	for _, c := range cs {
		col := added[c.at.Col]
		to := s.cell(c.at)
		if to == nil {
			to = &cell{row: c.at.Row}
			col = append(col, to)
		}
		to.text = text(c)
		to.val, to.f = read(to.text)
		added[c.at.Col] = col
	}
	for i, cells := range added {
		s.grow(i)
		col := slices.DeleteFunc(append(s.cols[i], cells...), func(c *cell) bool { return c.text == "" })
		slices.SortFunc(col, func(a, b *cell) int { return a.row - b.row })
		s.cols[i] = col
	}
	s.trim()
	s.version++
	s.gen++
}

// grow makes sure that the sheet has a column.
func (s *Sheet) grow(col int) {
	if n := col + 1 - len(s.cols); n > 0 {
		s.cols = append(s.cols, make([]column, n)...)
	}
}

// put puts a cell into the sheet.
func (s *Sheet) put(at Ref, c *cell) {
	s.grow(at.Col)
	col := &s.cols[at.Col]
	if i, ok := col.find(at.Row); ok {
		(*col)[i] = c
	} else {
		*col = slices.Insert(*col, i, c)
	}
}

// remove empties a cell that's in the sheet.
func (s *Sheet) remove(at Ref) {
	col := &s.cols[at.Col]
	i, _ := col.find(at.Row)
	*col = slices.Delete(*col, i, i+1)
	s.trim()
}

// trim drops the columns at the end that are empty.
func (s *Sheet) trim() {
	for n := len(s.cols); n > 0 && len(s.cols[n-1]) == 0; n-- {
		s.cols = s.cols[:n-1]
	}
}

// cell returns a cell, or nil if it's empty. Its value can be out of date.
func (s *Sheet) cell(at Ref) *cell {
	if at.Col < 0 || at.Col >= len(s.cols) {
		return nil
	}
	if i, ok := s.cols[at.Col].find(at.Row); ok {
		return s.cols[at.Col][i]
	}
	return nil
}

// Text returns what's written in a cell, which for a formula is that and not its result.
func (s *Sheet) Text(at Ref) string {
	if c := s.cell(at); c != nil {
		return c.text
	}
	return ""
}

// Value returns what a cell comes to.
func (s *Sheet) Value(at Ref) Value {
	c := s.cell(at)
	if c == nil {
		return Value{}
	}
	s.resolve(c)
	return c.val
}

// Eval returns what a cell would come to with another text in it. The cell stays as it is.
func (s *Sheet) Eval(at Ref, text string) Value {
	if !at.valid() {
		return failed(errRef)
	}
	c := &cell{text: text}
	if c.val, c.f = read(text); c.f != nil && s.reaches(c.f, at) {
		return failed(errCycle)
	}
	s.resolve(c)
	return c.val
}

// reaches reports whether a formula refers to a cell, or to others that do.
func (s *Sheet) reaches(f *formula, at Ref) bool {
	if f.refersTo(at) {
		return true
	}
	if !s.referred(at) {
		return false // which spares looking at all that the formula refers to
	}
	s.walks++
	for open := []*formula{f}; len(open) > 0; {
		f = open[len(open)-1]
		open = open[:len(open)-1]
		if f.refersTo(at) {
			return true
		}
		for _, r := range f.deps {
			for col := r.From.Col; col <= min(r.To.Col, len(s.cols)-1); col++ {
				i, _ := s.cols[col].find(r.From.Row)
				for _, c := range s.cols[col][i:] {
					if c.row > r.To.Row {
						break
					}
					if c.f != nil && c.seen != s.walks {
						c.seen = s.walks
						open = append(open, c.f)
					}
				}
			}
		}
	}
	return false
}

// referred reports whether any formula refers to a cell.
func (s *Sheet) referred(at Ref) bool {
	for _, col := range s.cols {
		for _, c := range col {
			if c.f != nil && c.f.refersTo(at) {
				return true
			}
		}
	}
	return false
}

// Func adds a function for formulas, or replaces the one of that name. The case of the name
// doesn't matter. IF can't be replaced.
func (s *Sheet) Func(name string, fn Func) *Sheet {
	if s.funcs == nil {
		s.funcs = map[string]Func{}
	}
	s.funcs[strings.ToUpper(name)] = fn
	s.Recalculate()
	return s
}

// Recalculate has all formulas worked out again. It's only needed if a [Func] of the program
// returns something else than before, such as the time.
func (s *Sheet) Recalculate() { s.version++; s.gen++ }

// Size returns how many columns and rows there are up to the last that hold something.
func (s *Sheet) Size() (cols, rows int) {
	for _, col := range s.cols {
		if n := len(col); n > 0 {
			rows = max(rows, col[n-1].row+1)
		}
	}
	return len(s.cols), rows
}

// Rows returns what's written in all cells, for example to save them as a CSV file. Give the
// rows to [NewSheet] to have the same sheet again.
func (s *Sheet) Rows() [][]string {
	cols, rows := s.Size()
	out := make([][]string, rows)
	for row := range out {
		out[row] = make([]string, cols)
		for col := range out[row] {
			out[row][col] = s.Text(Ref{col, row})
		}
	}
	return out
}

// within returns the cells in a range that hold something, row by row. Their values can be
// out of date.
func (s *Sheet) within(r Range) iter.Seq2[Ref, *cell] {
	return func(yield func(Ref, *cell) bool) {
		// next has the index of the next cell of each column.
		next := make([]int, max(min(r.To.Col, len(s.cols)-1)-r.From.Col+1, 0))
		for i := range next {
			next[i], _ = s.cols[r.From.Col+i].find(r.From.Row)
		}
		for {
			row := r.To.Row + 1
			for i, n := range next {
				if col := s.cols[r.From.Col+i]; n < len(col) {
					row = min(row, col[n].row)
				}
			}
			if row > r.To.Row {
				return
			}
			for i, n := range next {
				if col := s.cols[r.From.Col+i]; n < len(col) && col[n].row == row {
					next[i]++
					if !yield(Ref{r.From.Col + i, row}, col[n]) {
						return
					}
				}
			}
		}
	}
}

// Stats is what a [Range] comes to as a whole.
type Stats struct {
	// Cells is how many cells there are, and Numbers how many of them hold a number.
	Cells, Numbers int
	// Sum, Min and Max are those of the numbers.
	Sum, Min, Max float64
}

// Avg returns the average of the numbers, or 0 if there are none.
func (s Stats) Avg() float64 {
	if s.Numbers == 0 {
		return 0
	}
	return s.Sum / float64(s.Numbers)
}

// Stats returns the sum of a range, and the like. Cells that hold no number only count
// as cells.
func (s *Sheet) Stats(r Range) Stats {
	cols, rows := r.Size()
	st := Stats{Cells: cols * rows, Min: math.Inf(1), Max: math.Inf(-1)}
	for _, c := range s.within(r) {
		s.resolve(c)
		if c.val.Kind == Number {
			st.Numbers++
			st.Sum += c.val.Number
			st.Min, st.Max = min(st.Min, c.val.Number), max(st.Max, c.val.Number)
		}
	}
	if st.Numbers == 0 {
		st.Min, st.Max = 0, 0
	}
	return st
}

// walk is a formula on the way to being worked out, and how far [Sheet.resolve] is with what
// it refers to.
type walk struct {
	c   *cell
	dep int // the index of the range
	col int // the column in it
	i   int // the index of the next cell in that, or -1 at its start
}

// next returns the next formula that w's refers to and that isn't worked out, or nil.
func (w *walk) next(s *Sheet) *cell {
	for ; w.dep < len(w.c.f.deps); w.dep, w.col, w.i = w.dep+1, 0, -1 {
		r := w.c.f.deps[w.dep]
		for ; r.From.Col+w.col <= min(r.To.Col, len(s.cols)-1); w.col, w.i = w.col+1, -1 {
			col := s.cols[r.From.Col+w.col]
			if w.i < 0 {
				w.i, _ = col.find(r.From.Row)
			}
			for w.i < len(col) && col[w.i].row <= r.To.Row {
				c := col[w.i]
				w.i++
				if c.f != nil && c.gen != s.gen {
					return c
				}
			}
		}
	}
	return nil
}

// resolve works out a cell, and first all that it refers to. It finds the cells that depend on
// each other in a circle, as Tarjan's algorithm does: they're all in one group, whichever cell it
// starts from, so they always come to the same. It doesn't call itself, since a column of
// running totals can be as deep as the sheet is long.
func (s *Sheet) resolve(c *cell) {
	if c.f == nil || c.gen == s.gen {
		return
	}
	var path []walk
	var open []*cell // visited, but not yet in a group that's done
	visit := func(c *cell) {
		c.visited, c.loop = s.gen, false
		c.index, c.low = len(open), len(open)
		open = append(open, c)
		path = append(path, walk{c: c, i: -1})
	}
	visit(c)
	for len(path) > 0 {
		w := &path[len(path)-1]
		c = w.c
		if d := w.next(s); d != nil {
			if d.visited != s.gen {
				visit(d)
				continue
			}
			c.low = min(c.low, d.index)
			c.loop = c.loop || d == c
			continue
		}
		path = path[:len(path)-1]
		if len(path) > 0 {
			up := path[len(path)-1].c
			up.low = min(up.low, c.low)
		}
		if c.low != c.index {
			continue // the group has cells that are still on the path
		}
		group := open[c.index:]
		for _, g := range group {
			if len(group) > 1 || g.loop {
				g.val = failed(errCycle)
			} else {
				g.val = g.f.root.eval(s)
			}
			g.gen = s.gen
		}
		open = open[:c.index]
	}
}
