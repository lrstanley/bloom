// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"image"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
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

// RenderLine sets fn to draw all the items on a line of a [Model.Grid] at once, in
// place of [Model.Render]. Each item is width cells wide, with the grid's Gap between
// them. It's for a grid of hundreds of small items, such as characters or colors,
// where a node for each takes long to lay out. Return one node for the line, such as a
// [bloom.Text] with the styles in it.
//
// The keys and the mouse work as they do without it. The collection draws nothing of
// its own on the line, so fn also draws the fill, the cursor, and what's selected.
// The rows' Ink and Fill aren't set. Headings and separators are drawn as usual. fn must
// not keep rows.
func (m *Model) RenderLine(fn func(rows []Row, width int) bloom.Child) *Model {
	m.lineFn = fn
	return m
}

// cellWidth returns the width of an item that [Model.RenderLine] draws, in a line of
// cols columns that is width cells wide.
func (g Grid) cellWidth(cols, width int) int {
	if width >= widest {
		return g.MinWidth // it's being measured, without a limit
	}
	gap := max(g.Gap, 0)
	w := (width+gap)/max(cols, 1) - gap
	if g.MaxWidth > 0 {
		w = min(w, max(g.MaxWidth, g.MinWidth))
	}
	return max(w, 1)
}

// spot is where the pointer is among the lines in sight: on a line, counted from the
// first one in sight, at x cells, which is in column col, or -1 between two items. on is
// whether it's over a line at all. x stays when it isn't.
type spot struct {
	line, x, col int
	on           bool
}

// follow sets the hover to the item that will be under the pointer in the next frame,
// with cols columns, where f is the one on screen. Without it, a frame that scrolls
// would show the hover on the item that was there, and bloom would only tell of the
// other one after.
func (m *Model) follow(f *bloom.Frame, cols int) {
	if !m.pointer.on || m.lineFn == nil || !m.gridded() {
		return
	}
	m.hover = -1
	top := m.topIn(f, cols)
	line := top + m.pointer.line
	if line < 0 || line >= m.lineCount(cols) || m.pointer.col < 0 {
		return
	}
	from, to := m.rowsOf(line, cols)
	if j := from + m.pointer.col; j < to && !m.rowAt(j).has(rowInert) {
		m.hover = j
	}
}

// topIn returns the line that will be the first in sight in the next frame, as the list
// works it out from the offset and the cursor, if each line is one cell tall. With
// taller ones it's right while nothing scrolls, and otherwise bloom's hover corrects it.
func (m *Model) topIn(f *bloom.Frame, cols int) int {
	top := m.listOffset(f, cols)
	v, ok := f.List(m.listID)
	if !ok {
		return top
	}
	if r, shown := f.Rect(m.listID); shown && !m.loose && m.cur >= 0 {
		at := m.lineOf(m.cur, cols)
		top = min(max(top, at-r.Dy()+1), at)
	}
	return max(min(top, m.lineCount(cols)-v.Visible), 0)
}

// wholeLine lays out a line of the grid as one node, for [Model.RenderLine]. row lays
// out an inert row, which has a line of its own.
func (m *Model) wholeLine(ctx bloom.Context, line, cols, width int, focused bool, row func(j int) bloom.Child) bloom.Child {
	from, to := m.rowsOf(line, cols)
	if from >= to {
		return nil
	}
	cell := m.grid.cellWidth(cols, width)
	rows, keys := m.lineRows[:0], make([]string, 0, to-from)
	var node bloom.Child
	if m.rowAt(from).has(rowInert) {
		// Nothing is under the pointer here, but there is once the lines scroll.
		node = row(from)
	} else {
		for j := from; j < to; j++ {
			r := m.rowAt(j)
			it := m.describe(j, &r, r.src.Item(r.i))
			it.Focused = focused
			rows, keys = append(rows, it), append(keys, it.Key)
			m.built(j, it.Key)
		}
		m.lineRows = rows
		node = m.lineFn(rows, cell)
	}

	// column returns the column at x, or -1 between two.
	pitch := cell + max(m.grid.Gap, 0)
	column := func(x int) int {
		if x < 0 || x%pitch >= cell {
			return -1
		}
		return x / pitch
	}
	// under returns the row at x, or -1.
	under := func(x int) int {
		if i := column(x); i >= 0 && i < len(keys) {
			return from + i
		}
		return -1
	}
	point := func(x int) tea.Cmd {
		m.pointer.x, m.pointer.col = x, column(x)
		if v, ok := ctx.Frame().List(m.listID); ok {
			m.pointer.line, m.pointer.on = line-v.First, true
		}
		j := under(x)
		if j < 0 {
			m.hover = -1
			return nil
		}
		if j == m.hover {
			return nil
		}
		return m.hovers(ctx, j, keys[j-from], true)
	}
	handlers := []on.Handler{
		on.ClickAt(func(e on.Event) tea.Cmd {
			if j := under(e.X); j >= 0 {
				return m.click(ctx, j, keys[j-from], e)
			}
			return on.Pass
		}),
		on.Hover(func(over bool) tea.Cmd {
			if over {
				// It can have come here because the lines scrolled, which no
				// event at the node says.
				return point(m.pointer.x)
			}
			// If it's on another line now, that one says so next.
			m.pointer.on, m.hover = false, -1
			return nil
		}),
		on.Mouse(func(e on.Event) tea.Cmd {
			j := under(e.X)
			if _, down := e.Msg.(tea.MouseClickMsg); down {
				// The pointer can be here without having moved here. That isn't
				// a drag onto the item, which starts from it.
				if m.hover = j; j >= 0 {
					m.held.key, m.held.at = keys[j-from], j
				}
			}
			cmd := point(e.X)
			if cmd != nil || j < 0 {
				return tea.Batch(cmd, on.Pass)
			}
			return m.rightPress(ctx, j, keys[j-from], e)
		}),
	}
	if m.doubleClick || m.mode == SelectMultiple {
		handlers = append(handlers, on.DoubleClick(func() tea.Cmd {
			if j := under(m.pointer.x); j >= 0 {
				return m.doubleClicked(j, keys[j-from])
			}
			return on.Pass
		}))
	}
	return bloom.Auto(node).ID(m.rowID(from)).On(handlers...)
}

// rowRect returns where row j is on screen in f, for [Model.CursorRect].
func (m *Model) rowRect(f *bloom.Frame, j int) (image.Rectangle, bool) {
	if m.lineFn == nil || !m.gridded() || m.rowAt(j).has(rowInert) {
		return f.Rect(m.rowID(j))
	}
	list, ok := f.Rect(m.listID)
	if !ok {
		return image.Rectangle{}, false
	}
	cols := m.grid.columns(list.Dx())
	from, _ := m.rowsOf(m.lineOf(j, cols), cols)
	line, ok := f.Rect(m.rowID(from))
	if !ok {
		return image.Rectangle{}, false
	}
	cell := m.grid.cellWidth(cols, list.Dx())
	line.Min.X += (j - from) * (cell + max(m.grid.Gap, 0))
	line.Max.X = line.Min.X + cell
	return line, true
}
