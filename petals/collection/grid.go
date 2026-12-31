// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"slices"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// Grid is how a collection puts more than one item on each line (see
// [Model.Grid]). There are as many columns as fit, all equally wide.
type Grid struct {
	// MinWidth is the least width of a column, in cells. If not even one fits,
	// there's one column in the width there is. Zero or less puts one item on
	// each line, as in a list.
	MinWidth int
	// MaxWidth is the most width of a column. The columns share the whole width
	// up to that, and the rest is left at the right. If it's zero, there's no
	// limit. If it's MinWidth, the columns always have that width.
	MaxWidth int
	// Gap is how many cells of space go between columns. The space between
	// lines is [Styles] Gap.
	Gap int
}

// widest is more cells than any screen has. A layout gets more than that where
// there's no limit, as in a [bloom.Scroll] that scrolls sideways.
const widest = 1 << 15

// columns returns how many columns fit in w cells.
func (g Grid) columns(w int) int {
	if g.MinWidth <= 0 || w >= widest {
		return 1
	}
	gap := max(g.Gap, 0)
	return max((w+gap)/(g.MinWidth+gap), 1)
}

// Grid sets how the items are put in columns, side by side. The number of
// columns follows the width. The zero Grid, the default, puts one item on each
// line. A tree has one item on each line too, whatever its Grid.
//
// The cursor then moves in two dimensions. Left and right go to the item before
// and after, on to the next line at the end of one. Up and down go to the line
// above and below, in the same column. Moves that count rows, such as a page or
// a step of the wheel, count lines, and so do [Model.Scrolled] and
// [Model.ScrollTo]. The items of a range are those between its ends in reading
// order. Headings and separators take a line each, and the items after one start
// on a new line.
//
// A line is as tall as its tallest item. Items in a grid can't be moved with
// [Model.Movable], and [Styles.Glide] does nothing.
func (m *Model) Grid(g Grid) *Model {
	if g != m.grid {
		// The line at the top has other items in it now, so stay at its first.
		m.sync(m.onScreen())
		m.off, m.pinned, m.drawn = m.firstOf(m.offset(), m.columnsNow()), !m.loose, false
		m.grid = g
		m.jump()
	}
	return m
}

// gridded reports whether a line can have more than one item.
func (m *Model) gridded() bool { return m.grid.MinWidth > 0 && m.flat }

// columnsNow returns how many columns the frame on screen has, as of the last
// sync.
func (m *Model) columnsNow() int {
	if !m.gridded() {
		return 1
	}
	return max(m.cols, 1)
}

// onScreen returns the frame on screen, or nil before the first one.
func (m *Model) onScreen() *bloom.Frame {
	if m.frame == nil {
		return nil
	}
	return m.frame()
}

// columnsIn returns how many columns f, the frame on screen, has.
func (m *Model) columnsIn(f *bloom.Frame) int {
	if m.gridded() && f != nil {
		if r, ok := f.Rect(m.listID); ok {
			return m.grid.columns(r.Dx())
		}
	}
	return m.columnsNow()
}

// run is rows that follow each other without an inert row between them, from
// row on. Their first line is line. An inert row is a run of its own.
type run struct{ row, line int }

// runs are all the runs there are with cols columns. They are unset while cols
// is 0.
type runs struct {
	list []run
	cols int
}

// runsOf returns the runs that the rows are in, with cols columns. The caller
// must not keep them.
//
// It remembers the last two answers, because a parent that measures the
// collection lays it out in more than one width for each frame.
func (v *view) runsOf(cols int) []run {
	rs := &v.runs[0]
	if rs.cols == cols {
		return rs.list
	}
	v.runs[0], v.runs[1] = v.runs[1], v.runs[0]
	if rs.cols == cols {
		return rs.list
	}
	rs.list, rs.cols = rs.list[:0], cols
	from, line := 0, 0
	inert := func(j int) {
		if j > from {
			rs.list = append(rs.list, run{from, line})
			line += (j - from + cols - 1) / cols
		}
		rs.list = append(rs.list, run{j, line})
		from, line = j+1, line+1
	}
	for _, j := range v.inert {
		inert(j)
	}
	if from < v.count() {
		rs.list = append(rs.list, run{from, line})
	}
	return rs.list
}

// lineOf returns the line that row j is on, with cols columns.
func (v *view) lineOf(j, cols int) int {
	if cols <= 1 || j < 0 {
		return j
	}
	rs := v.runsOf(cols)
	i, ok := slices.BinarySearchFunc(rs, j, func(r run, j int) int { return r.row - j })
	if !ok {
		i--
	}
	if i < 0 {
		return 0
	}
	return rs[i].line + (j-rs[i].row)/cols
}

// lineCount returns how many lines there are, with cols columns.
func (v *view) lineCount(cols int) int {
	n := v.count()
	if cols <= 1 || n == 0 {
		return n
	}
	return v.lineOf(n-1, cols) + 1
}

// rowsOf returns the rows on a line, with cols columns: from, up to but not
// including to. There are none on a line that doesn't exist.
func (v *view) rowsOf(line, cols int) (from, to int) {
	n := v.count()
	if cols <= 1 {
		return line, min(line+1, n)
	}
	rs := v.runsOf(cols)
	i, ok := slices.BinarySearchFunc(rs, line, func(r run, line int) int { return r.line - line })
	if !ok {
		i--
	}
	if i < 0 {
		return 0, 0
	}
	end := n
	if i+1 < len(rs) {
		end = rs[i+1].row
	}
	from = min(rs[i].row+(line-rs[i].line)*cols, end)
	return from, min(from+cols, end)
}

// firstOf returns the first row on a line, with cols columns.
func (v *view) firstOf(line, cols int) int {
	from, _ := v.rowsOf(line, cols)
	return from
}

// inLine returns the row on a line that is nearest to column col and that the
// cursor can rest on.
func (m *Model) inLine(line, cols, col int) (int, bool) {
	from, to := m.rowsOf(line, cols)
	want := min(from+col, to-1)
	for d := range max(to-from, 0) {
		for _, j := range [2]int{want - d, want + d} {
			if j >= from && j < to && !m.skip(j) {
				return j, true
			}
		}
	}
	return 0, false
}

// lineFrom returns the row to rest on in column col, on the first line from
// line toward dir that has one.
func (m *Model) lineFrom(line, cols, col, dir int) (int, bool) {
	for n := m.lineCount(cols); line >= 0 && line < n; line += dir {
		if j, ok := m.inLine(line, cols, col); ok {
			return j, true
		}
	}
	return 0, false
}

// StepLines moves the cursor n lines down, or up when n is negative, and keeps
// it in its column as far as the lines are long enough. It passes over lines
// with nothing the cursor can rest on. Without a [Model.Grid], it does what
// [Model.Step] does.
func (m *Model) StepLines(n int) tea.Cmd {
	if m.gridded() {
		m.sync(m.onScreen()) // for how many columns there are
	}
	cols := m.columnsNow()
	if cols <= 1 || m.cur < 0 || n == 0 {
		return m.Step(n)
	}
	dir := 1
	if n < 0 {
		dir = -1
	}
	col, last := m.column(cols), m.lineCount(cols)-1
	to := m.lineOf(m.cur, cols) + n
	if n != dir {
		return m.toLine(to, cols, col, dir)
	}
	j, ok := m.lineFrom(to, cols, col, dir)
	if !ok && m.wrap {
		from := 0
		if dir < 0 {
			from = last
		}
		j, ok = m.lineFrom(from, cols, col, dir)
	}
	if !ok {
		return nil
	}
	return m.toColumn(j, col, dir)
}

// toLine moves the cursor to column col of a line, or of the nearest line it
// can rest on, looking toward dir first.
func (m *Model) toLine(line, cols, col, dir int) tea.Cmd {
	line = min(max(line, 0), m.lineCount(cols)-1)
	for _, d := range [2]int{dir, -dir} {
		if j, ok := m.lineFrom(line, cols, col, d); ok {
			return m.toColumn(j, col, dir)
		}
	}
	return nil
}

// toColumn moves the cursor to row j, with col as the column to keep to.
func (m *Model) toColumn(j, col, dir int) tea.Cmd {
	cmd := m.MoveTo(j, dir)
	if m.cur == j { // OnMove can have moved it on
		m.goal = col
	}
	return cmd
}

// column returns the column that the cursor keeps to as it moves up and down.
func (m *Model) column(cols int) int {
	if m.goal >= 0 {
		return m.goal
	}
	from, _ := m.rowsOf(m.lineOf(m.cur, cols), cols)
	return m.cur - from
}

// lineNode lays out a line of the grid, with cols columns. row lays out one of
// its rows.
func (m *Model) lineNode(line, cols int, row func(j int) bloom.Child) bloom.Child {
	from, to := m.rowsOf(line, cols)
	if from >= to {
		return nil
	}
	if r := m.rowAt(from); r.has(rowInert) {
		return row(from)
	}
	// A short line has empty cells, so that its columns are as wide as those of
	// the others.
	cells := make([]bloom.Child, cols)
	for i := range cells {
		var c bloom.Child
		if j := from + i; j < to {
			c = row(j)
		}
		cell := bloom.Fill(c)
		if m.grid.MaxWidth > 0 {
			cell = cell.Max(max(m.grid.MaxWidth, m.grid.MinWidth))
		}
		cells[i] = cell
	}
	return bloom.Row(cells...).Gap(max(m.grid.Gap, 0))
}
