// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"cmp"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/handle"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Sizes tells [Model.Parts] how much room the program's own layout puts
// around the table's values, in cells. The columns are placed to leave that
// room. The zero Sizes puts the columns side by side with no room between
// them, as wide as the layout.
type Sizes struct {
	// Width is the width of the rows, for example what's left inside a border
	// that the program draws around them. Zero uses the width of the layout.
	Width int
	// Gutter is the room left of the first column, for example for a mark on
	// the cursor's row. Gap is the room between columns. Pad is the room on
	// either side of each value, inside its column.
	Gutter, Gap, Pad int
	// Sort is the room beside the title of a sortable column, for a mark that
	// shows how it's sorted.
	Sort int
	// Indent is the room before the first column's value for each level that a
	// row is inside other rows, with [Model.Children]. Branch is the room for
	// the arrow of a row that has children, after the indent.
	Indent, Branch int
	// RowGap is the number of blank lines between rows.
	RowGap int
	// Stacked is for a layout that doesn't put a row's values side by side, for
	// example one that draws rows as cards. Every column is then shown as wide
	// as its values. None is cut, left out or scrolled off to fit the width.
	Stacked bool
}

// Parts are the pieces of a table, for a program that draws the table its
// own way. They hold the columns that fit, the rows in sight with their
// state, and the handlers that make both work with the mouse. The table
// still sorts, filters, groups, selects, scrolls, edits and handles its
// keys, while the program decides what to draw. Call [Model.Parts] for them
// in each layout.
type Parts[T any] struct {
	// Headers are the columns shown, left to right, the pinned ones first.
	Headers []Header[T]
	// Before is set while columns are scrolled off the left, and After while
	// columns are scrolled off the right. Use [Model.ScrollColumns] to scroll
	// to them.
	Before, After bool
	// Width is the width of the rows.
	Width int
	// Focused is set when the table should be drawn as focused.
	Focused bool

	m   *Model[T]
	ctx bloom.Context
}

// Parts returns the table's parts, for the program to lay out in place of
// [Model.Layout]. ctx is the context of the program's layout. The columns
// are placed with the room that sz puts around their values.
//
// The table draws none of its [Styles], except Filter and Edit, which style
// the inputs of [Parts.Filter] and [Cell.Input]. In any one frame, lay the
// table out either with Parts or with its own Layout, not both.
func (m *Model[T]) Parts(ctx bloom.Context, sz Sizes) *Parts[T] {
	m.drawn = m.styles.In(ctx)
	m.measureWith(ctx.WidthMethod())
	m.sh.Sync()
	m.custom = true
	sz = Sizes{
		Width: max(sz.Width, 0), Gutter: max(sz.Gutter, 0), Gap: max(sz.Gap, 0),
		Pad: max(sz.Pad, 0), Sort: max(sz.Sort, 0), Indent: max(sz.Indent, 0), Branch: max(sz.Branch, 0), RowGap: max(sz.RowGap, 0), Stacked: sz.Stacked,
	}
	m.settle(sz, cmp.Or(sz.Width, ctx.Width()))
	p := &Parts[T]{
		Before: m.laid.left, After: m.laid.right, Width: m.laid.width, Focused: m.sh.ShownFocused(ctx),
		Headers: make([]Header[T], len(m.laid.cols)), m: m, ctx: ctx,
	}
	for i := range m.laid.cols {
		p.Headers[i] = m.header(&m.laid.cols[i])
	}
	return p
}

// Box returns the table's node: a box in st around child, which is what the
// program drew from the parts. Put everything that belongs to the table
// inside it.
//
// The node has the table's ID and handles the table's keys while it has
// focus. With [Model.FocusFrom], a click on it takes the focus. Scrolling
// the wheel sideways over it scrolls the columns.
func (p *Parts[T]) Box(st lipgloss.Style, child bloom.Child) bloom.BoxNode {
	m, frame := p.m, p.ctx.Frame
	return m.node(m.sh.Node(st, child, m.handlers(frame)), frame)
}

// Rows returns the rows in sight, scrolled to keep the cursor in sight. The
// function row draws each one. A row is as wide as the room the program
// gives the rows, and as tall as what row returns, so rows can differ in
// height. Clicks, drags and the wheel work as they do in the table's own
// look.
//
// It returns nil when there are no rows to show, either because they're
// being read (see [Model.IsLoading]) or because none match (see
// [Model.Query]).
func (p *Parts[T]) Rows(row func(r Row[T]) bloom.Child) bloom.Child {
	if p.m.rows.Len() == 0 {
		return nil
	}
	p.m.row = row
	return p.m.rows
}

// Filter returns the filter's line, one line tall and drawn with the
// [Styles] Filter. It returns nil while the filter is closed and has no
// query. A program with a filter of its own turns this one off with
// [Model.Filterable] and calls [Model.Filter] itself.
func (p *Parts[T]) Filter() bloom.Child { return p.m.sh.FilterLine() }

// Line returns a line of the table with the result of cell in each column's
// place. A header, rows and a footer made with it line up. gutter goes in
// the room left of the columns, and gap in the room between them. Either can
// be nil. The line is as tall as its tallest cell.
func (p *Parts[T]) Line(gutter, gap bloom.Child, cell func(h Header[T]) bloom.Child) bloom.FlexNode {
	return p.m.line(gutter, gap, func(i int) bloom.Child { return cell(p.Headers[i]) })
}

// Header is a column as a layout places it. Use it to draw the column's
// title, cells and footer.
type Header[T any] struct {
	// Column is the column's index in the columns given, Title is its title,
	// and Align is how its values are aligned.
	Column int
	Title  string
	Align  lipgloss.Position
	// X is where the column starts, from the left of the rows. Width is its
	// width, including the [Sizes] Pad on either side of its values.
	X, Width int
	// Pinned is set for a column that stays in place while the others scroll.
	Pinned bool
	// Sortable is set if the rows can be sorted by the column, and Sorted if
	// they are. Desc is set if they're sorted by it in reverse order.
	Sortable, Sorted, Desc bool
	// Current is set for the column that a cell cursor is on.
	Current bool
	// Edge is set while the column's edge is under the pointer or dragged. It
	// needs [Header.EdgeHandlers] on what's drawn as the edge.
	Edge bool

	m *Model[T]
}

// header returns the [Header] of the column placed in s.
func (m *Model[T]) header(s *slot) Header[T] {
	col := &m.cols[s.c]
	return Header[T]{
		Column: s.c, Title: col.title, Align: col.align, X: s.x, Width: s.w, Pinned: s.pinned,
		Sortable: col.compare != nil, Sorted: s.c == m.sortCol, Desc: s.c == m.sortCol && m.desc,
		Current: m.cursor == CursorCell && s.c == m.col, Edge: m.edges[s.c].Hovered() || m.edges[s.c].Held(), m: m,
	}
}

// Footer returns the column's [Column.Footer] text for the rows the filter
// shows, and whether the column has a footer.
func (h Header[T]) Footer() (string, bool) {
	if h.m.cols[h.Column].footer == nil {
		return "", false
	}
	return h.m.footValue(h.Column), true
}

// Handlers returns the handlers for the column's title. A click sorts by the
// column, if it can be sorted by, and a right click runs [Model.OnContext].
func (h Header[T]) Handlers() []on.Handler {
	m, c := h.m, h.Column
	hs := []on.Handler{m.rightClick(TargetHeader, "", none, c)}
	if h.Sortable {
		hs = append(hs, on.Click(func() tea.Cmd {
			if m.edit != nil {
				return nil
			}
			return m.ToggleSort(c)
		}))
	}
	return hs
}

// EdgeHandlers returns the handlers for the column's right edge. Put them on
// a part of the title's line about a cell wide. Dragging it resizes the
// column, and a double click returns the column to the width of its values.
// Give that part an ID with the column in it, which keeps a drag on the column
// when the columns scroll.
func (h Header[T]) EdgeHandlers() []on.Handler {
	m, c := h.m, h.Column
	return m.edges[c].Mouse(handle.Edge{
		Size: func() int { return m.widthOf(c) },
		Drag: func(size int, done bool) tea.Cmd {
			if !m.pull.on {
				m.pull.was = m.widths[c]
			}
			m.pull.on = !done
			m.SetWidth(c, max(size, 1))
			return nil
		},
		Cancel: func() tea.Cmd {
			// A column that got so wide that its edge is out of sight ends the drag too.
			// It stays that wide.
			if s := m.laid.find(c); m.pull.on && s != nil && s.x+s.w <= m.laid.width {
				m.SetWidth(c, m.pull.was)
			}
			m.pull = pull{}
			return nil
		},
		Reset: func() tea.Cmd { m.SetWidth(c, 0); return nil },
	})
}

// FooterHandlers returns the handlers for the column's footer. A right click
// runs [Model.OnContext].
func (h Header[T]) FooterHandlers() []on.Handler {
	return []on.Handler{h.m.rightClick(TargetFooter, "", none, h.Column)}
}

// Row is a row of a table as it's drawn, as given to the function passed to
// [Parts.Rows]. It's either one of the program's rows or a group's heading.
type Row[T any] struct {
	// Row is the program's row, Key its key, and Index its index in the rows
	// given. For a group's heading, Row and Key are empty and Index is -1.
	Row   T
	Key   string
	Index int
	// At is the row's position among the rows shown, including headings,
	// starting from 0. Use it, for example, to shade every other row.
	At int
	// Group is the row's group, with [Model.GroupBy]. Heading is set if this is
	// the group's heading. Size is then how many rows the group has, and Folded
	// is set while they're hidden.
	Group           string
	Heading, Folded bool
	Size            int
	// Cursor is set for the row under the cursor. Selected is set for a
	// selected row, or for the heading of a group with every row selected.
	// Partial is set for the heading of a group with only some rows selected.
	// Hovered is set while the pointer is over the row, and Focused while the
	// table has focus.
	Cursor, Selected, Partial, Hovered, Focused bool
	// Openable is set for a row that has details to open, with [Model.Detail].
	// Open is set while they're shown.
	Openable, Open bool
	// Depth is how many rows the row is inside, with [Model.Children]. Branch
	// is set for a row with children, and Expanded while it shows them.
	// Ancestor is set for a row that the filter didn't match, and that shows
	// only because of the matches inside it.
	Depth                      int
	Branch, Expanded, Ancestor bool
	// Stuck is set while the row is drawn at the top, over the rows scrolled
	// beneath it, rather than in its usual place (see [Model.Sticky]).
	Stuck bool

	m   *Model[T]
	cr  *collection.Row
	ent entry
}

// rowOf returns the [Row] for the collection's row cr, whose entry is e.
func (m *Model[T]) rowOf(cr *collection.Row, e entry) Row[T] {
	r := Row[T]{
		Index: -1, At: cr.At, Group: e.group, Cursor: cr.Cursor, Selected: cr.Selected,
		Partial: cr.Partial, Hovered: cr.Hovered, Focused: cr.Focused, Stuck: cr.Stuck, m: m, cr: cr, ent: e,
	}
	if e.row < 0 {
		r.Heading, r.Size, r.Folded = true, e.size, !cr.Expanded
		return r
	}
	r.Row, r.Key, r.Index = m.data[e.row], cr.Key, e.row
	r.Openable = m.openable(e)
	r.Open = r.Openable && m.open[r.Key]
	if m.nest != nil { // or else the depth is that of a row under its group's heading
		r.Depth, r.Branch, r.Expanded, r.Ancestor = cr.Depth, cr.Branch, cr.Expanded, cr.Ancestor
	}
	return r
}

// Guides returns the lines of g in the row's indent, with [Model.Children].
// They end where the row's arrow goes, and are as wide as g's Pipe for each
// level of Depth.
func (r Row[T]) Guides(g collection.Guide) string {
	if r.Depth == 0 {
		return ""
	}
	return g.IndentBy(*r.cr, r.m.method)
}

// ExpandHandlers returns the handlers for whatever expands the row to show
// its children, for example an arrow. A click expands or collapses the row. It
// returns nil for a row without children.
func (r Row[T]) ExpandHandlers() []on.Handler {
	if !r.Branch {
		return nil
	}
	return r.m.branchHandlers(r.Key)
}

// Detail returns what [Model.Detail] draws for the row, or nil while the row
// isn't open. The program puts it where it likes.
func (r Row[T]) Detail() bloom.Child {
	if !r.Open {
		return nil
	}
	return r.m.detail(r.Row)
}

// OpenHandlers returns the handlers for whatever opens the row, for example
// an arrow. A click opens or closes the row. It returns nil for a row that
// isn't Openable.
func (r Row[T]) OpenHandlers() []on.Handler {
	if !r.Openable {
		return nil
	}
	return r.m.openHandlers(r.Key)
}

// Cell returns the row's cell in column c, an index into the columns given.
// The column doesn't need to be shown. For a group's heading, the cell is
// empty.
func (r Row[T]) Cell(c int) Cell[T] {
	if r.Heading || c < 0 || c >= len(r.m.cols) {
		return Cell[T]{Column: c}
	}
	w := 0
	if s := r.m.laid.find(c); s != nil {
		w = s.w
	}
	return r.m.cellOf(r.cr, r.ent, c, w)
}

// Handlers returns the handlers for the cell, to put on the node the program
// draws it in.
//
// With a cell cursor, a click moves the cursor to the cell, a double click
// edits the cell if it can be edited, and a right click runs
// [Model.OnContext]. While the cell is edited, a click elsewhere commits it.
// With a row cursor there are none, because the row handles its own clicks.
func (c Cell[T]) Handlers() []on.Handler {
	if c.m == nil {
		return nil
	}
	return c.m.cellHandlers(&c)
}

// cellHandlers returns [Cell.Handlers] for c.
func (m *Model[T]) cellHandlers(c *Cell[T]) []on.Handler {
	if m.inputOf(c) != nil {
		return []on.Handler{on.ClickOutside(m.CommitEdit)}
	}
	if m.cursor != CursorCell {
		return nil
	}
	k, col := c.Key, c.Column
	return []on.Handler{
		on.ClickAt(func(e on.Event) tea.Cmd { return m.clickCell(k, col, e) }),
		on.DoubleClick(func() tea.Cmd {
			if !m.cols[col].editable {
				return on.Pass
			}
			m.col = col
			if !m.rows.SetCursor(k) {
				return nil
			}
			return m.Edit()
		}),
		// As the right button goes down, the collection moves the cursor to
		// the row, and reports it if that's another row. The column has to be
		// right by then.
		on.Mouse(func(e on.Event) tea.Cmd {
			if _, down := e.Msg.(tea.MouseClickMsg); !down || e.Msg.Mouse().Button != tea.MouseRight || m.col == col {
				return on.Pass
			}
			m.col = col
			if r, ok := m.rows.Cursor(); ok && r.Key == k {
				return m.moved()
			}
			return on.Pass
		}),
		m.rightClick(TargetCell, k, c.ent, col),
	}
}

// Input returns the input that the cell is edited in, or nil while the cell
// isn't being edited. The program draws it in place of the cell. While the
// input's ShowsErr is true, show its Err, which says what's wrong with
// what's typed.
func (c Cell[T]) Input() *input.Text {
	if c.m == nil {
		return nil
	}
	return c.m.inputOf(&c)
}

// inputOf returns [Cell.Input] for c.
func (m *Model[T]) inputOf(c *Cell[T]) *input.Text {
	if m.edit == nil || m.edit.key != c.Key || m.edit.col != c.Column {
		return nil
	}
	return m.edit.in
}

// ToneStyle returns the style for text of tone t in the cell, drawn on the
// cell's fill, as the table draws the values of [Column.Tone]. Use it in
// [Column.Render]. Where a tone wouldn't be readable, for example in the cell
// under a cell cursor, it is the style of the cell's own text.
func (c Cell[T]) ToneStyle(t style.Tone) lipgloss.Style {
	if c.m == nil || (c.Current && c.Focused) {
		return c.Ink.Text
	}
	fn := pick(c.Cursor && c.Focused, c.m.drawn.CursorTone, c.m.drawn.Tone)
	if fn == nil {
		return c.Ink.Text
	}
	if c.m.custom {
		return style.Onto(fn(t), c.Ink.Text) // the program sets only the Ink
	}
	return style.Onto(fn(t), c.fill)
}

// Tone returns the cell's tone from [Column.Tone], and whether the column
// sets one.
func (c Cell[T]) Tone() (style.Tone, bool) {
	if c.m == nil || c.m.cols[c.Column].tone == nil {
		return style.Neutral, false
	}
	return c.m.cols[c.Column].tone(c.Row), true
}

// Content returns what [Column.Render] draws for the cell. It returns nil if
// the column has no Render, and the cell then shows its Value. Before
// calling it, set the cell's Ink to the styles to draw text in, and its
// Width to the width to draw at.
func (c Cell[T]) Content() bloom.Child {
	if c.m == nil || c.m.cols[c.Column].render == nil {
		return nil
	}
	return c.m.cols[c.Column].render(c)
}

// cellOf returns the cell of column c in the collection's row r, whose entry
// is e. w is the cell's width, padding included.
func (m *Model[T]) cellOf(r *collection.Row, e entry, c, w int) Cell[T] {
	row := m.data[e.row]
	inner := max(w-2*min(m.sizes.Pad, w/2), 0)
	if m.inTree(c) {
		indent, arrow := m.treeRoom(r.Depth, inner)
		inner -= indent + arrow
	}
	return Cell[T]{
		Row: row, Key: r.Key, Column: c, Value: m.cols[c].value(row), Matches: m.cellMatches(e.row, c, r.Matches),
		Width: inner, Cursor: r.Cursor, Current: m.cursor == CursorCell && r.Cursor && c == m.col,
		Focused: r.Focused, Selected: r.Selected, Hovered: r.Hovered, Ink: r.Ink, m: m, ent: e,
	}
}

// content draws a row of the collection, with the program's row function or
// in the table's own look.
func (m *Model[T]) content(cr collection.Row) bloom.Child {
	e, ok := m.entryOf(cr.Source, cr.Index)
	if !ok {
		return nil
	}
	var node bloom.SlotNode
	if !m.custom {
		node = bloom.Auto(m.drawRow(&cr, e))
	} else {
		drawn := cr // for Row to keep, so cr itself doesn't escape in the table's own look
		node = bloom.Auto(m.row(m.rowOf(&drawn, e)))
	}
	if e.row < 0 {
		return node.On(m.headingHandlers(cr.Key, e)...)
	}
	return node.On(m.rightClick(TargetRow, cr.Key, e, -1))
}

// rowStyles returns the styles the collection draws its rows with. When the
// program draws the rows, that's only the gap between them.
func (m *Model[T]) rowStyles(style.Scope) collection.Styles {
	if m.custom {
		return collection.Styles{Gap: m.sizes.RowGap}
	}
	st := m.drawn.collection()
	if m.guided(&m.drawn) {
		st.Gap = 0 // each row draws the gap under it, with the guides (see [Model.guideGap])
	}
	return st
}

// node puts the handlers for the whole table on box, the table's node. frame
// returns the frame on screen.
//
// Scrolling the wheel sideways scrolls the columns. Scrolling up and down
// isn't handled here: the rows take it, or it passes to whatever contains
// the table. A right click that reaches this node wasn't on any part of the
// table, so it counts as a click on the room below the rows.
func (m *Model[T]) node(box bloom.BoxNode, frame func() *bloom.Frame) bloom.BoxNode {
	return box.On(
		on.Scroll(func(dx, _ int) tea.Cmd {
			m.sync(frame())
			if dx == 0 || !m.ScrollColumns(dx) {
				return on.Pass
			}
			return nil
		}),
		m.rightClick(TargetEmpty, "", none, -1),
	)
}

// line lays out one line of the table: the gutter, then a cell for each
// column placed, with gap between them. cell gets the column's index among
// those placed.
func (m *Model[T]) line(gutter, gap bloom.Child, cell func(i int) bloom.Child) bloom.FlexNode {
	p := &m.laid
	kids := make([]bloom.Child, 0, 2*len(p.cols)+2)
	if p.gutter > 0 {
		kids = append(kids, bloom.Fixed(p.gutter, gutter))
	}
	for i := range p.cols {
		if i > 0 && m.sizes.Gap > 0 {
			kids = append(kids, bloom.Fixed(m.sizes.Gap, gap))
		}
		kids = append(kids, bloom.Fixed(p.cols[i].w, cell(i)))
	}
	kids = append(kids, bloom.Space())
	return bloom.Row(kids...)
}

// headingHandlers returns the handlers for the heading of group e, whose key
// is k. A click folds the group or shows its rows.
func (m *Model[T]) headingHandlers(k string, e entry) []on.Handler {
	g := e.group
	return []on.Handler{
		on.Click(func() tea.Cmd {
			if m.edit != nil {
				return nil
			}
			m.rows.SetCursor(k)
			m.Fold(g, !m.folded[g]) // read the state now, because it can have changed since the heading was drawn
			return m.moved()
		}),
		// Each click folds the group or shows its rows. Without this handler, the
		// second of two quick clicks would also count as the rows' double click,
		// and fold the group again.
		on.DoubleClick(func() tea.Cmd { return nil }),
		m.rightClick(TargetGroup, k, e, -1),
	}
}
