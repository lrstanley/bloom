// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"cmp"
	"strings"

	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// columns holds the widths of the parts of a row before its content, as
// measured with method. It is worked out once per layout.
type columns struct {
	lead, check, indent, branch int
	method                      ansi.Method
}

func (m *Model) columns(st *Styles, method ansi.Method) columns {
	c := columns{lead: method.StringWidth(st.Lead), method: method}
	switch m.mode {
	case SelectMultiple:
		if w := max(method.StringWidth(st.Check), method.StringWidth(st.Partial), method.StringWidth(st.Uncheck)); w > 0 {
			c.check = w + 1
		}
	case SelectSingle:
		if w := method.StringWidth(st.Chosen); w > 0 {
			c.check = w + 1
		}
	case SelectNone:
	}
	if !m.flat {
		c.indent = method.StringWidth(st.Indent)
		if w := max(method.StringWidth(st.Expanded), method.StringWidth(st.Collapsed)); w > 0 {
			c.branch = w + 1
		}
	}
	return c
}

// Layout implements [bloom.Child]. It lays out the rows in sight, scrolled
// to keep the cursor in sight, with the scrollbar beside them. It doesn't
// change the collection, but for noting that it ran, what a glide needs, and what
// [Model.RenderLine] has under the pointer. The handlers it makes do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.In(ctx)
	m.startLayout(ctx)
	m.frame, m.drawn = ctx.Frame, true
	m.laid = laid{ctx: ctx, glide: st.Glide, mixes: st.mixes()}
	var body bloom.Child
	if m.count() == 0 {
		body = bloom.Text(strings.Repeat(" ", st.Pad+ctx.WidthMethod().StringWidth(st.Lead)) + m.empty).Style(st.Note).Truncate()
	} else {
		if m.gridded() {
			// How many columns there are depends on the width the list gets.
			body = bloom.LayoutFunc(func(in bloom.Context) bloom.Child {
				return m.list(ctx, &st, m.grid.columns(in.Width()), in.Width())
			})
		} else {
			body = m.list(ctx, &st, 1, 0)
		}
		if !m.noScrollbar {
			body = bloom.Row(bloom.Fill(body), bloom.Fixed(1, m.scrollbar(ctx, &st)))
		}
	}
	node := bloom.Box(lipgloss.NewStyle(), body).ID(m.id)
	// With the model's focus, the Root routes keys to the node only while it
	// has the focus. A click focuses it as the button goes down. With its
	// own focus, the collection takes keys only while it's focused.
	switch {
	case m.focus != nil:
		node = node.Keys(m.handlers(ctx.Frame)...).Focusable()
	case m.focused:
		node = node.Keys(m.handlers(ctx.Frame)...)
	}
	return node
}

// list lays out the lines in sight, each with up to across rows. A grid's are width
// cells wide.
func (m *Model) list(ctx bloom.Context, st *Styles, across, width int) bloom.ListNode {
	cols := m.columns(st, ctx.WidthMethod())
	step := cmp.Or(m.wheelStep, ctx.WheelStep())
	if m.gridded() {
		step = max(m.wheelStep, 1)
	}
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	hl := m.highlightAt(ctx.Frame())
	row := func(stuck bool) func(j int) bloom.Child {
		return func(j int) bloom.Child { return m.rowNode(ctx, st, cols, j, focused, stuck, hl.on(j)) }
	}
	line, above := row(false), m.above
	stuck := row(true)
	if m.gridded() {
		inLines := func(row func(j int) bloom.Child) func(i int) bloom.Child {
			return func(i int) bloom.Child { return m.lineNode(i, across, row) }
		}
		line, stuck = inLines(line), inLines(stuck)
		if m.lineFn != nil {
			m.follow(ctx.Frame(), across)
			line = func(i int) bloom.Child { return m.wholeLine(ctx, i, across, width, focused, row(false)) }
		}
		// Only headings are above others in a grid, and each has its own line.
		above = func(i int) int {
			return m.lineOf(m.above(m.firstOf(i, across)), across)
		}
	}
	list := bloom.List(m.lineCount(across), line).
		ID(m.listID).Offset(m.listOffset(ctx.Frame(), across)).Gap(m.listGap(st)).
		On(on.Scroll(func(_, dy int) tea.Cmd {
			m.sync(ctx.Frame())
			return m.wheel(dy, step)
		}))
	if m.drag || m.movable {
		list = list.On(on.Drag(func(e on.Event) tea.Cmd {
			m.sync(ctx.Frame())
			return m.dragged(ctx, e, cols, st)
		}))
	}
	if !m.loose && m.cur >= 0 {
		list = list.Keep(m.lineOf(m.cur, across))
	}
	if m.sticky {
		list = list.Sticky(above, stuck)
	}
	return list
}

// Scrollbar returns the collection's scrollbar, for placing somewhere other
// than beside the rows. For example, it can go on the edge of a box around
// the collection. Use it with [Model.HideScrollbar]. ctx is the context of
// the layout the scrollbar is placed in.
//
// Dragging the scrollbar takes the cursor along to the edge it scrolls
// toward. In a [Model.Free] collection, the cursor stays where it is.
func (m *Model) Scrollbar(ctx bloom.Context) bloom.ScrollbarNode {
	st := m.styles.Beside(ctx)
	return m.scrollbar(ctx, &st)
}

func (m *Model) scrollbar(ctx bloom.Context, st *Styles) bloom.ScrollbarNode {
	return bloom.ScrollbarOf(m.listID).Style(st.Scrollbar).HoverStyle(st.ScrollbarHover).
		OnScroll(func(top int) tea.Cmd {
			m.sync(ctx.Frame())
			return m.scrollTo(top)
		})
}

// listOffset returns the offset for the list, which is its end or start while
// [Model.Follow] scrolls there, and otherwise what offsetIn returns.
func (m *Model) listOffset(f *bloom.Frame, cols int) int {
	switch {
	case !m.tail.edge:
		return m.offsetIn(f, cols)
	case m.tail.mode == FollowStart:
		return 0
	}
	return bloom.ListEnd
}

// offsetIn returns the first line to scroll from, with cols columns, where f is
// the frame on screen.
func (m *Model) offsetIn(f *bloom.Frame, cols int) int {
	if m.loose || m.pinned {
		return m.lineOf(m.off, cols)
	}
	first, was := m.seen.First, m.columnsNow()
	if v, ok := f.List(m.listID); ok {
		first, was = v.First, m.columnsIn(f)
	}
	return m.lineOf(m.firstOf(first, was), cols)
}

// rowNode lays out row j, drawn focused when focused is set. stuck is set to
// draw it at the top (see [Model.Sticky]). lit is how much of the highlight of
// the cursor's row it has, from 0 to 1. That is all of it for the cursor's
// row, except while the highlight glides (see [Styles.Glide]).
func (m *Model) rowNode(ctx bloom.Context, st *Styles, cols columns, j int, focused, stuck bool, lit float64) bloom.Child {
	if j >= m.count() {
		return nil
	}
	r := m.rowAt(j)
	it := r.src.Item(r.i)
	m.built(j, it.key())
	if r.has(rowInert) {
		var node bloom.Child
		if m.inertFn != nil {
			row := m.describe(j, &r, it)
			row.Stuck = stuck
			node = m.inertFn(row)
		}
		if node == nil {
			node = m.inert(st, cols, &it)
		}
		if lit > 0 {
			over := bloom.Box(pick(focused, st.Cursor, st.CursorBlurred), node)
			if lit < 1 {
				node = passing(node, over, lit)
			} else {
				node = over
			}
		}
		if stuck {
			node = bloom.Auto(node).ID(m.rowID(j)) // for a drag to find
		}
		return node
	}
	row := m.describe(j, &r, it)
	row.Focused, row.Stuck = focused, stuck
	m.paint(st, &row)
	box := m.rowBox(ctx, st, cols, j, m.withCursor(st, &row, lit == 1))

	k, at := row.Key, j
	handlers := []on.Handler{
		on.ClickAt(func(e on.Event) tea.Cmd { return m.click(ctx, j, k, e) }),
		// The hover is kept by row rather than by item, because bloom
		// follows a list's rows. When another item comes to the row under
		// the pointer, that item is the one hovered.
		on.Hover(func(over bool) tea.Cmd { return m.hovers(ctx, at, k, over) }),
		on.Mouse(func(e on.Event) tea.Cmd { return m.rightPress(ctx, j, k, e) }),
	}
	if m.drag || m.movable {
		// This runs before the drag starts, because the drag handler is the
		// list's.
		handlers = append(handlers, on.Down(func() tea.Cmd {
			m.held.key, m.held.at = k, at
			return nil
		}))
	}
	if m.doubleClick || m.mode == SelectMultiple {
		handlers = append(handlers, on.DoubleClick(func() tea.Cmd { return m.doubleClicked(j, k) }))
	}
	box = box.ID(m.rowID(j))
	var node bloom.Child = box.On(handlers...)
	if lit > 0 && lit < 1 {
		node = passing(node, m.rowBox(ctx, st, cols, j, m.withCursor(st, &row, true)), lit)
	}
	if marked, ok := m.withMarker(st, cols, j, row.Depth, box); ok {
		node = bloom.Box(lipgloss.NewStyle(), marked).On(handlers...)
	}
	if m.underFn != nil {
		if c := m.underFn(row); c != nil {
			node = bloom.Column(bloom.Auto(node), bloom.Auto(m.under(ctx, st, cols, &row, j, c)))
		}
	}
	// In a tree with guides, each row draws the gap below it, so that the
	// guides carry on through it. The list's own gap can't draw them.
	if st.Gap > 0 && !m.flat && guided(st) && j < m.count()-1 {
		node = bloom.Column(bloom.Auto(node), bloom.Fixed(st.Gap, bloom.Row(m.beside(st, cols, &row, j)...)))
	}
	return node
}

// doubleClicked activates the item with key k, which was in row j.
func (m *Model) doubleClicked(j int, k string) tea.Cmd {
	to := m.resolve(j, k)
	if to < 0 {
		return nil
	}
	m.place(to, 1)
	return m.Activate()
}

// hovers notes that the pointer came over row j, which held the item with key k, or
// that it left.
func (m *Model) hovers(ctx bloom.Context, j int, k string, over bool) tea.Cmd {
	switch {
	case over:
		m.hover = j
		switch {
		case m.held.phase == dragIdle, m.canMove(), !m.drag:
			// Nothing to do. Either there is no drag, or the drag
			// moves items and aims from its own events, or it
			// doesn't take the cursor.
		default:
			return m.dragOnto(ctx, j, k)
		}
	case m.hover == j:
		m.hover = -1
	}
	return nil
}

// withCursor returns r as it's drawn with the highlight of the cursor's row, or
// without it.
func (m *Model) withCursor(st *Styles, r *Row, lit bool) *Row {
	if r.Cursor == lit {
		return r
	}
	c := *r
	c.Cursor = lit
	m.paint(st, &c)
	return &c
}

// paint sets r's Fill and Ink.
func (m *Model) paint(st *Styles, r *Row) {
	fill, ink := st.Item, st.Text
	switch {
	case r.Cursor && r.Focused:
		fill, ink = pick(r.Hovered, st.CursorHover, st.Cursor), st.CursorText
	case r.Cursor:
		fill = pick(r.Hovered, st.CursorBlurredHover, st.CursorBlurred)
	case r.Hovered && !r.Item.Disabled:
		fill = st.Hover
	}
	if mv := m.held.move; mv != nil && mv.target.ok && mv.target.into && mv.target.key == r.Key {
		fill = st.DropInto
	}
	r.Ink, r.Fill = ink.Onto(fill), fill
}

// rowBox draws row j, whose [Row] is r.
func (m *Model) rowBox(ctx bloom.Context, st *Styles, cols columns, j int, r *Row) bloom.BoxNode {
	fill := r.Fill
	cells := make([]bloom.Child, 0, 7)
	if cols.lead > 0 {
		var lead bloom.Child
		if r.Cursor {
			// With 16 colors, the fill can be reverse video, which would
			// turn the lead into a solid block. The lead is then kept off
			// the fill.
			under := fill
			if fill.GetReverse() {
				under = lipgloss.NewStyle()
			}
			lead = leadOf(st.Lead, st.LeadTail, cols, style.Onto(pick(r.Focused, st.LeadStyle, st.LeadBlurred), under))
		}
		cells = append(cells, bloom.Fixed(cols.lead, lead))
	}
	if st.Pad > 0 {
		cells = append(cells, bloom.Fixed(st.Pad, nil))
	}
	if !m.flat {
		cells = m.treeCells(ctx, st, cols, r, fill, j, cells)
	}
	if cols.check > 0 {
		cells = append(cells, bloom.Fixed(cols.check, m.check(ctx, st, r, fill, j)))
	}
	var content bloom.Child
	if m.render != nil {
		content = m.render(*r)
	} else {
		content = m.content(st, r)
	}
	cells = append(cells, bloom.Fill(content))
	if st.Pad > 0 {
		cells = append(cells, bloom.Fixed(st.Pad, nil))
	}
	return bloom.Box(fill, bloom.Row(cells...))
}

// under lays out c, which [Model.RenderUnder] draws under row j, given its
// [Row] r. c lines up with the row's content, and a tree's guides carry on
// beside it.
func (m *Model) under(ctx bloom.Context, st *Styles, cols columns, r *Row, j int, c bloom.Child) bloom.Child {
	k := r.Key
	c = bloom.Auto(c).On(
		// A drag that starts on c starts from its row.
		on.Down(func() tea.Cmd {
			m.held.key, m.held.at = k, j
			return nil
		}),
		on.Click(func() tea.Cmd {
			cmd, _ := m.target(ctx, j, k, nil)
			return cmd
		}),
		on.Mouse(func(e on.Event) tea.Cmd { return m.rightPress(ctx, j, k, e) }),
	)
	return bloom.Row(append(m.beside(st, cols, r, j),
		bloom.Fixed(cols.check, nil), bloom.Fill(c), bloom.Fixed(st.Pad, nil))...)
}

// beside returns the cells to the left of what's drawn below row j, given
// its [Row] r. They cover the lead, and in a tree the indent and the arrow,
// with the guides carried on down them.
func (m *Model) beside(st *Styles, cols columns, r *Row, j int) []bloom.Child {
	cells := []bloom.Child{bloom.Fixed(cols.lead+st.Pad, nil)}
	if m.flat {
		return cells
	}
	var under, arrow uint64
	if guided(st) {
		under, arrow = m.below(r, j)
	}
	return append(cells,
		bloom.Fixed(cols.indent*r.Depth, lines(under, r.Depth, cols.indent, st.Guide, st.GuideStyle, cols.method)),
		bloom.Fixed(cols.branch, lines(arrow, 1, cols.branch, st.Guide, st.GuideStyle, cols.method)),
	)
}

// treeCells appends the tree cells of row j, given its [Row] r, to cells.
// They are its indent, with the guides, and its arrow. The guides carry on
// down a row taller than one line.
func (m *Model) treeCells(ctx bloom.Context, st *Styles, cols columns, r *Row, fill lipgloss.Style, j int, cells []bloom.Child) []bloom.Child {
	gs := style.Onto(m.guideStyle(st, r), fill)
	var under uint64
	var arrow uint64
	if guided(st) {
		under, arrow = m.below(r, j)
	}
	if r.Depth > 0 && cols.indent > 0 {
		cells = append(cells, bloom.Fixed(cols.indent*r.Depth, tall(m.guides(st, r, fill, cols.method), under, r.Depth, cols.indent, st.Guide, gs, cols.method)))
	}
	if cols.branch > 0 {
		cells = append(cells, bloom.Fixed(cols.branch, tall(m.arrow(ctx, st, r, fill, j), arrow, 1, cols.branch, st.Guide, gs, cols.method)))
	}
	return cells
}

// listGap returns the gap that the list puts between rows. It is zero in a
// tree with guides, because its rows draw their own gaps to carry the guides
// on.
func (m *Model) listGap(st *Styles) int {
	if !m.flat && guided(st) {
		return 0
	}
	return st.Gap
}

// guided reports whether st draws a tree's guides.
func guided(st *Styles) bool { return st.Guide.Tee != "" || st.Guide.Elbow != "" }

// below reports where a tree's guides go on past the first line of row j,
// given its [Row] r. Each bit of indent is a level of the row's indent whose
// line carries on past the row. Bit 0 of arrow is set for an expanded branch
// with a child shown, whose line runs down to its children from the arrow's
// place.
func (m *Model) below(r *Row, j int) (indent, arrow uint64) {
	indent = r.lines >> 1 // drop level 0, so that bit 0 is level 1
	if r.Depth < 64 {
		indent &= 1<<r.Depth - 1
	}
	if r.Expanded && j+1 < m.count() && m.rowAt(j+1).parent == j {
		arrow = 1
	}
	return indent, arrow
}

// tall returns a cell with first on its first line, and the guides' lines on
// the lines below it (see [down]).
func tall(first bloom.Child, goes uint64, n, w int, g Guide, ls lipgloss.Style, method ansi.Method) bloom.Child {
	if goes == 0 {
		return first
	}
	return bloom.Column(bloom.Fixed(1, first), bloom.Fill(down{goes: goes, n: n, w: w, pipe: g.Pipe, ls: ls, method: method}))
}

// lines returns a cell with the guides' lines on every line of it (see
// [down]).
func lines(goes uint64, n, w int, g Guide, ls lipgloss.Style, method ansi.Method) bloom.Child {
	if goes == 0 {
		return nil
	}
	return down{goes: goes, n: n, w: w, pipe: g.Pipe, ls: ls, method: method}
}

// down draws a guide's vertical line in each of n columns of width w whose
// bit is set in goes. It is as tall as the space it's given. It asks for no
// height of its own, so it's built only for a row taller than one line, and
// for the gaps between rows. It also draws the cursor's lead down such a row.
type down struct {
	goes   uint64
	n, w   int
	pipe   string
	ls     lipgloss.Style
	method ansi.Method
}

// Measure implements [bloom.Measurer]. It returns the width, and no height.
func (d down) Measure(bloom.Size) bloom.Size { return bloom.Size{W: d.n * d.w} }

// Layout implements [bloom.Child].
func (d down) Layout(ctx bloom.Context) bloom.Child {
	h := ctx.Height()
	if h <= 0 {
		return nil
	}
	pipe := strings.TrimRight(d.pipe, " ")
	blank := strings.Repeat(" ", max(d.w, 0))
	var line strings.Builder
	for i := range d.n {
		if i < 64 && d.goes&(1<<i) != 0 {
			line.WriteString(pipe)
			line.WriteString(strings.Repeat(" ", max(d.w-d.method.StringWidth(pipe), 0)))
		} else {
			line.WriteString(blank)
		}
	}
	one := line.String()
	return bloom.Text(strings.TrimSuffix(strings.Repeat(one+"\n", h), "\n")).Style(d.ls).NoWrap()
}

// leadOf returns the cursor's lead, drawn in ls. glyph goes on the row's
// first line, and tail goes down any lines after it, without asking for a height
// of its own. The lead is opaque, so that a fill in reverse video doesn't cover it.
func leadOf(glyph, tail string, cols columns, ls lipgloss.Style) bloom.Child {
	first := bloom.Fixed(1, bloom.Text(glyph).Style(ls))
	if tail == "" {
		return bloom.Box(lipgloss.NewStyle(), bloom.Column(first)).Opaque()
	}
	ts := lipgloss.NewStyle().Foreground(ls.GetForeground()).Background(ls.GetBackground())
	rest := down{goes: 1, n: 1, w: cols.lead, pipe: tail, ls: ts, method: cols.method}
	return bloom.Box(lipgloss.NewStyle(), bloom.Column(first, bloom.Fill(rest))).Opaque()
}

// inert lays out a row that isn't an item, which is a heading or a
// separator.
func (m *Model) inert(st *Styles, cols columns, it *Item) bloom.Child {
	if it.Text != "" {
		pad := strings.Repeat(" ", st.Pad+cols.lead)
		return bloom.Text(pad + it.Text).Style(st.Heading).Truncate()
	}
	return bloom.Rule(lipgloss.Border{Top: st.SeparatorChar}).Style(st.Separator)
}

// check returns the selection's check on row j, which toggles the item when
// clicked. It is nil for a row that isn't selected in a single selection.
func (m *Model) check(ctx bloom.Context, st *Styles, r *Row, fill lipgloss.Style, j int) bloom.Child {
	glyph := st.Chosen
	switch {
	case m.mode == SelectMultiple && r.Selected:
		glyph = st.Check
	case m.mode == SelectMultiple && r.Partial && st.Partial != "":
		glyph = st.Partial
	case m.mode == SelectMultiple:
		glyph = st.Uncheck
	case !r.Selected:
		return nil
	}
	cs := st.CheckStyle
	switch {
	case r.Item.Disabled:
		cs = st.Text.Disabled
	case r.Cursor && r.Focused:
		cs = st.CursorCheckStyle
	case m.mode == SelectMultiple && !r.Selected && !r.Partial:
		cs = st.UncheckStyle
	}
	cs = style.Onto(cs, fill)
	k := r.Key
	return bloom.Text(glyph).Style(cs).On(on.Click(func() tea.Cmd {
		cmd, ok := m.target(ctx, j, k, nil)
		if !ok {
			return cmd
		}
		return tea.Batch(cmd, m.Toggle())
	}))
}

// guides returns the lines of a tree in the indent of row r, drawn on fill,
// or nil without a [Guide].
func (m *Model) guides(st *Styles, r *Row, fill lipgloss.Style, method ansi.Method) bloom.Child {
	if !guided(st) {
		return nil
	}
	return bloom.Text(st.Guide.IndentBy(*r, method)).Style(style.Onto(m.guideStyle(st, r), fill)).NoWrap()
}

// guideStyle returns the style of row r's guides.
func (m *Model) guideStyle(st *Styles, r *Row) lipgloss.Style {
	return pick(r.Cursor && r.Focused, st.CursorBranchStyle, st.GuideStyle)
}

// arrow returns the arrow of a branch on row j, which expands or collapses
// the branch when clicked. For a leaf below the top level, it returns the
// [Guide]'s Leaf. For any other leaf, it returns nil, which leaves the space
// for an arrow empty.
func (m *Model) arrow(ctx bloom.Context, st *Styles, r *Row, fill lipgloss.Style, j int) bloom.Child {
	if !r.Branch {
		if r.Depth == 0 || st.Guide.Leaf == "" {
			return nil
		}
		return bloom.Text(st.Guide.Leaf).Style(style.Onto(m.guideStyle(st, r), fill)).NoWrap()
	}
	k := r.Key
	toggle := on.Click(func() tea.Cmd {
		cmd, ok := m.target(ctx, j, k, nil)
		if !ok {
			return cmd
		}
		return tea.Batch(cmd, m.toggleExpand(m.cur))
	})
	if m.arrowFn != nil {
		if c := m.arrowFn(*r); c != nil {
			return bloom.Box(lipgloss.NewStyle(), c).On(toggle)
		}
	}
	glyph := pick(r.Expanded, st.Expanded, st.Collapsed)
	bs := pick(r.Cursor && r.Focused, st.CursorBranchStyle, st.BranchStyle)
	return bloom.Text(glyph).Style(style.Onto(bs, fill)).On(toggle)
}

// content returns a row's content when [Model.Render] isn't set: the item's
// text with its matches highlighted, and the reason if it's disabled.
func (m *Model) content(st *Styles, r *Row) bloom.Child {
	base := r.TextStyle()
	if r.Ancestor && !r.Item.Disabled && !r.Item.Danger {
		base = r.Ink.Muted
	}
	text := bloom.Text(Highlight(r.Item.Text, r.Matches, base, r.Ink.Match)).Style(base).Truncate()
	if !r.Item.Disabled || r.Item.Reason == "" {
		return text
	}
	reason := bloom.Text("  " + st.Locked + r.Item.Reason).Style(r.Ink.Muted).Truncate()
	return bloom.Row(bloom.Auto(text), bloom.Auto(reason), bloom.Space())
}

// resolve returns the row that now holds the item with key k, which was on
// row j when the rows were laid out. It returns -1 when the item is gone or
// the cursor passes over it. A click then acts on the item clicked, or on
// nothing.
func (m *Model) resolve(j int, k string) int {
	if j < 0 || j >= m.count() || m.keyAt(j) != k {
		j = m.find(k)
	}
	if j < 0 || m.skip(j) {
		return -1
	}
	return j
}

// click handles a click on row j, which held the item with key k. It moves
// the cursor there and activates the item.
//
// In a multiple selection, it toggles the item's mark instead, or with
// shift, marks every row from where marking started. With
// [Model.ActivateOnDoubleClick], it only moves the cursor, and selects the
// item in a single selection.
func (m *Model) click(ctx bloom.Context, j int, k string, e on.Event) tea.Cmd {
	if m.mode == SelectMultiple && e.Msg != nil && e.Msg.Mouse().Mod.Contains(tea.ModShift) {
		cmd, _ := m.target(ctx, j, k, func(at int) tea.Cmd {
			return m.extend(func() tea.Cmd { return m.MoveTo(at, 1) })
		})
		return cmd
	}
	cmd, ok := m.target(ctx, j, k, nil)
	switch {
	case !ok:
		return cmd
	case m.mode == SelectMultiple, m.doubleClick && m.mode == SelectSingle:
		return tea.Batch(cmd, m.Toggle())
	case m.doubleClick:
		return cmd
	}
	return tea.Batch(cmd, m.Activate())
}

// rightPress handles a mouse event on row j, which held the item with key k.
// The right button going down moves the cursor there. The click then passes,
// so that the menu something around the rows opens for it, as the button comes
// up, is for this row. The rows don't scroll, even if this one is cut off or
// kept at the top, so that the button comes up on the same row.
func (m *Model) rightPress(ctx bloom.Context, j int, k string, e on.Event) tea.Cmd {
	if _, down := e.Msg.(tea.MouseClickMsg); down && e.Msg.Mouse().Button == tea.MouseRight {
		cmd, _ := m.target(ctx, j, k, nil)
		if m.covers(j) || m.lineOf(j, m.columnsNow()) >= m.seen.First+m.seen.Visible {
			m.off, m.loose = m.firstOf(m.seen.First, m.columnsNow()), true
		}
		if cmd != nil {
			return cmd
		}
	}
	return on.Pass
}

// target moves the cursor to the item with key k, which was on row j when
// the rows were laid out. It uses move to do so, or [Model.MoveTo] when move
// is nil.
//
// It reports whether the cursor is on that item afterwards. The hook that
// runs when the cursor moves can change the rows, and a click must act only
// on the item clicked.
func (m *Model) target(ctx bloom.Context, j int, k string, move func(at int) tea.Cmd) (tea.Cmd, bool) {
	m.sync(ctx.Frame())
	at := m.resolve(j, k)
	if at < 0 {
		return nil, false
	}
	if move == nil {
		move = func(at int) tea.Cmd { return m.MoveTo(at, 1) }
	}
	cmd := move(at)
	return cmd, m.cur >= 0 && m.cur < m.count() && m.keyAt(m.cur) == k
}

func pick[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}
