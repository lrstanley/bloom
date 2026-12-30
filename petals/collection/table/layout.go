// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/shell"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. Inside the table's frame, it lays out the
// header, the rows in sight, the footer and the scrollbar. It also lays out
// the title, the number of rows selected, and the filter's line while that
// shows.
//
// It places the columns for the width it's given, and the keys then act on
// those columns.
func (m *Model[T]) Layout(ctx bloom.Context) bloom.Child {
	// Work out this layout's styles and columns once here. The rows then draw
	// with them.
	m.drawn, m.custom = m.styles.In(ctx), false
	st := &m.drawn
	sst, k := st.shell(), m.keys.Get().shell()

	// The rows are as wide as the table, less its frame. When the frame has no
	// right border to hold the scrollbar, they're also narrower by the
	// scrollbar beside them.
	w := ctx.Width() - st.Frame.GetHorizontalFrameSize()
	if !m.sh.NoScrollbar && m.rows.Len() > 0 && st.Frame.GetBorderRightSize() == 0 {
		w--
	}
	m.settle(st.sizes(m.mode, m.detail != nil || m.grouped(), m.nested()), max(w, 0))

	around := shell.Around{Head: m.titles(st), HeadLines: 1}
	if st.Rule != "" {
		around.Head = bloom.Column(bloom.Fixed(1, around.Head), bloom.Fixed(1, m.rule(st, st.RuleCross)))
		around.HeadLines = 2
	}
	if m.footed() {
		around.Foot, around.FootLines = m.footerLine(st), 1
		if st.Rule != "" {
			around.Foot = bloom.Column(bloom.Fixed(1, m.rule(st, st.RuleFoot)), bloom.Fixed(1, around.Foot))
			around.FootLines = 2
		}
	}
	if m.skeletal() {
		around.Placeholder = m.skeleton(st)
	}
	// The lines between columns continue under the last row, down to the
	// footer.
	if st.sepWidth() > 0 {
		around.Filler = m.filler(st)
	}
	if st.Join {
		around.Joins = m.joins(st)
	}
	return m.node(m.sh.Layout(ctx, &sst, &k, m.handlers(ctx.Frame), around), ctx.Frame)
}

// filler returns the lines between columns for the empty room under the
// rows.
func (m *Model[T]) filler(st *Styles) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		line := m.line(nil, m.separator(st, lipgloss.NewStyle()), func(int) bloom.Child { return nil })
		lines := make([]bloom.Child, ctx.Height())
		for y := range lines {
			lines[y] = bloom.Fixed(1, line)
		}
		return bloom.Column(lines...)
	})
}

// joins returns where the rules and the lines between columns meet the
// border of the table's frame, and the glyphs that join them to it.
func (m *Model[T]) joins(st *Styles) *shell.Joins {
	frame := st.Frame
	j := &shell.Joins{}
	j.Left, j.Right, j.Top, j.Bottom = joins(frame)
	j.UnderHead, j.OverFoot = st.Rule != "", st.Rule != ""
	if sw := st.sepWidth(); sw > 0 {
		for i := 1; i < len(m.laid.cols); i++ {
			j.Columns = append(j.Columns, m.laid.cols[i].x-sw)
		}
	}
	return j
}

// separator returns the line between columns, drawn on fill, or nil if there
// is no gap between columns.
func (m *Model[T]) separator(st *Styles, fill lipgloss.Style) bloom.Child {
	if m.sizes.Gap == 0 {
		return nil
	}
	return bloom.Text(st.Separator).Style(style.Onto(st.SeparatorStyle, fill))
}

// titles returns the line of column titles. A click on a title sorts by its
// column, and dragging the title's right edge resizes the column. The arrows
// at either end of the line scroll the columns sideways.
func (m *Model[T]) titles(st *Styles) bloom.Child {
	p := &m.laid
	line := m.line(nil, m.separator(st, lipgloss.NewStyle()), func(i int) bloom.Child { return m.title(st, i) })
	// If there's room to the right of the columns, the mark for more columns on
	// that side goes at the table's right edge.
	if n := len(p.cols); p.right && n > 0 {
		last := &p.cols[n-1]
		if mw := ansi.StringWidth(st.MoreRight); p.width-(last.x+last.w) >= mw {
			return bloom.Row(bloom.Fill(line), bloom.Fixed(mw, m.more(st, st.MoreRight, 1)))
		}
	}
	return line
}

// title returns the title of the i-th column placed, with its edge.
func (m *Model[T]) title(st *Styles, i int) bloom.Child {
	p := &m.laid
	s := &p.cols[i]
	h := m.header(s)
	title, hs := h.Title, st.Header
	if h.Sorted {
		hs = st.HeaderSorted
		if g := pick(h.Desc, st.SortDesc, st.SortAsc); g != "" {
			title += " " + g
		}
	}
	text := bloom.Text(title).Style(hs.Align(h.Align)).Truncate()
	if h.Sortable {
		text = text.HoverStyle(st.HeaderHover.Align(h.Align))
	}
	text = text.On(h.Handlers()...)
	pad := min(st.Pad, s.w/2)
	if pad == 0 {
		return text
	}
	// The first column that scrolls has the mark for more columns before it,
	// and the last column shown has the mark for more after it. A click on
	// either mark scrolls that way.
	var lead, tail bloom.Child
	if p.left && !s.pinned && (i == 0 || p.cols[i-1].pinned) {
		lead = m.more(st, st.MoreLeft, -1)
	}
	if p.right && i == len(p.cols)-1 && p.width-(s.x+s.w) < ansi.StringWidth(st.MoreRight) {
		tail = m.more(st, st.MoreRight, 1)
	} else {
		tail = bloom.Text(pick(h.Edge, st.Handle, "")).Style(st.HandleStyle).On(h.EdgeHandlers()...)
	}
	return bloom.Row(bloom.Fixed(pad, lead), bloom.Fill(text), bloom.Fixed(pad, tail)).
		On(m.rightClick(TargetHeader, "", none, s.c))
}

// more returns the mark that columns are scrolled off one side, the left for
// dir -1 or the right for dir 1. A click on it scrolls that way.
func (m *Model[T]) more(st *Styles, glyph string, dir int) bloom.Child {
	return bloom.Text(glyph).Style(st.MoreStyle).On(on.Click(func() tea.Cmd {
		m.ScrollColumns(dir)
		return nil
	}))
}

// resizing is the state of a column's edge while the pointer is over it or
// drags it.
type resizing struct {
	// hover is the column whose edge is under the pointer, while hovered is
	// set. While active is set, col is the column being resized, and from is
	// its width when the drag started.
	hover, col, from int
	active, hovered  bool
}

// on reports whether column c's edge is being dragged or is under the
// pointer.
func (r *resizing) on(c int) bool {
	return (r.hovered && r.hover == c) || (r.active && r.col == c)
}

// rule returns the line under the header or over the footer. cross is drawn
// where it meets the lines between columns.
func (m *Model[T]) rule(st *Styles, cross string) bloom.Child {
	p := &m.laid
	sw := st.sepWidth()
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w := ctx.Width()
		cells := make([]string, max(w, 0))
		for x := range cells {
			cells[x] = st.Rule
		}
		if sw > 0 && cross != "" {
			for i := 1; i < len(p.cols); i++ {
				if x := p.cols[i].x - sw; x >= 0 && x < w {
					cells[x] = cross
				}
			}
		}
		return bloom.Text(strings.Join(cells, "")).Style(st.RuleStyle).NoWrap()
	})
}

// drawRow draws a row in the table's own look: its gutter and its cells. cr
// is the collection's row, and e the table's entry for it.
func (m *Model[T]) drawRow(cr *collection.Row, e entry) bloom.Child {
	st := &m.drawn
	if e.row < 0 {
		return m.heading(st, cr, e)
	}
	fill, ink := cr.Fill, cr.Ink
	striped := !cr.Cursor && !cr.Hovered && cr.At%2 == 1 && style.HasColor(st.Stripe.GetBackground())
	if striped {
		fill = st.Stripe
		ink = st.Rows.Text.Onto(fill)
	}
	if cr.Ancestor {
		ink.Text = ink.Muted
	}
	node := m.line(m.gutter(st, cr, e, fill), m.separator(st, fill), func(i int) bloom.Child {
		s := &m.laid.cols[i]
		c := m.cellOf(cr, e, s.c, s.w)
		return m.cell(st, cr, &c, s.w, fill, ink)
	})
	if striped {
		return bloom.Box(fill, node)
	}
	return node
}

// heading draws the heading of group e: the gutter, with the arrow that shows
// whether the group is folded, then the group's name and how many rows it
// has. The name lines up with the values of the first column under it. r is
// the collection's row for the heading.
func (m *Model[T]) heading(st *Styles, r *collection.Row, e entry) bloom.Child {
	fill := r.Fill
	ts := style.Onto(st.Rows.Heading, fill)
	if r.Cursor && r.Focused {
		ts = r.Ink.Text.Bold(true)
	}
	text := bloom.Text(e.group + " · " + strconv.Itoa(e.size)).Style(ts).Truncate()
	kids := []bloom.Child{bloom.Fixed(m.laid.gutter, m.gutter(st, r, e, fill)), bloom.Fixed(st.Pad, nil), bloom.Fill(text)}
	return bloom.Box(fill, bloom.Row(kids...))
}

// gutter draws the gutter of row r, whose entry is e, on fill. It holds the
// cursor's lead, the selection's check, and the arrow of a group's heading or
// of a row that can open.
func (m *Model[T]) gutter(st *Styles, r *collection.Row, e entry, fill lipgloss.Style) bloom.Child {
	rs := &st.Rows
	parts := make([]bloom.Child, 0, 3)
	if w := ansi.StringWidth(rs.Lead); w > 0 {
		var lead bloom.Child
		if r.Cursor {
			// A reverse video fill, used for example with 16 colors, would turn the
			// lead into a solid block. Draw the lead without the fill then.
			under := fill
			if fill.GetReverse() {
				under = lipgloss.NewStyle()
			}
			ls := style.Onto(pick(r.Focused, rs.LeadStyle, rs.LeadBlurred), under)
			lead = bloom.Box(lipgloss.NewStyle(), bloom.Text(rs.Lead).Style(ls)).Opaque()
		}
		parts = append(parts, bloom.Fixed(w, lead))
	}
	if cw := st.gutterWidth(m.mode) - ansi.StringWidth(rs.Lead); cw > 0 {
		glyph, cs := rs.Chosen, rs.CheckStyle
		switch {
		case m.mode == SelectMultiple && r.Selected:
			glyph = rs.Check
		case m.mode == SelectMultiple && r.Partial && rs.Partial != "":
			glyph = rs.Partial
		case m.mode == SelectMultiple:
			glyph, cs = rs.Uncheck, rs.UncheckStyle
		case !r.Selected:
			glyph = ""
		}
		if r.Cursor && r.Focused {
			cs = rs.CursorCheckStyle
		}
		parts = append(parts, bloom.Fixed(cw, bloom.Text(glyph).Style(style.Onto(cs, fill))))
	}
	if aw := m.laid.gutter - st.gutterWidth(m.mode); aw > 0 {
		var arrow bloom.Child
		as := style.Onto(pick(r.Cursor && r.Focused, rs.CursorBranchStyle, rs.BranchStyle), fill).Align(lipgloss.Right)
		switch {
		case e.row < 0:
			arrow = bloom.Text(pick(r.Expanded, rs.Expanded, rs.Collapsed)).Style(as)
		case m.openable(e):
			arrow = bloom.Text(pick(m.open[r.Key], rs.Expanded, rs.Collapsed)).Style(as).On(m.openHandlers(r.Key)...)
		}
		parts = append(parts, bloom.Fixed(aw, arrow))
	}
	return bloom.Row(parts...)
}

// cell draws cell c of row r on fill, with its text in ink. w is the cell's
// width, padding included.
func (m *Model[T]) cell(st *Styles, r *collection.Row, c *Cell[T], w int, fill lipgloss.Style, ink collection.RowText) bloom.Child {
	pad := min(st.Pad, w/2)
	lead, tree := pad, m.inTree(c.Column)
	if tree {
		lead = 0 // the tree goes there
	}
	if in := m.inputOf(c); in != nil {
		// While the cell is edited, the input draws it on the row's own fill. It
		// stays one line tall, like the other rows, so an error in what's typed
		// shows in a tooltip beside it.
		box := lipgloss.NewStyle().Padding(0, pad, 0, lead).Inherit(fill)
		why := ""
		if err := in.Err(); err != nil && in.ShowsErr() {
			why = err.Error()
		}
		// The input is opaque, so that it stands out from a fill in reverse video.
		field := bloom.Box(lipgloss.NewStyle(), in).Opaque()
		node := bloom.Column(bloom.Fixed(1, bloom.Box(box, field).On(m.cellHandlers(c)...)).Tooltip(why).TooltipOpen(why != ""))
		if tree {
			return m.treeCell(st, r, c, w, fill, ink, node)
		}
		return node
	}
	if c.Current {
		if c.Focused {
			fill, ink = st.Cell, st.CellText.Onto(st.Cell)
		} else {
			fill, ink = st.CellBlurred, st.Rows.Text.Onto(st.CellBlurred)
		}
	}
	var node bloom.Child
	col := &m.cols[c.Column]
	c.Ink, c.fill = ink, fill
	if col.render != nil {
		node = bloom.Box(lipgloss.NewStyle().Padding(0, pad, 0, lead).Inherit(fill), col.render(*c))
	} else {
		base := ink.Text
		if col.tone != nil {
			base = c.ToneStyle(col.tone(c.Row))
		}
		if tree && r.Branch && st.BoldBranches {
			base = base.Bold(true)
		}
		text := collection.Highlight(c.Value, c.Matches, base, ink.Match)
		node = bloom.Text(text).Style(base.Padding(0, pad, 0, lead).Align(col.align)).Truncate()
	}
	if tree {
		node = m.treeCell(st, r, c, w, fill, ink, node)
	}
	if hs := m.cellHandlers(c); hs != nil {
		return bloom.Box(lipgloss.NewStyle(), node).On(hs...)
	}
	return node
}

// clickCell handles a click on the cell in column c of the row with key k.
// If the cursor is already on that row, clickCell moves it to the column.
// Otherwise it only sets the column, and passes the click on to the
// collection, which moves the cursor to the row.
func (m *Model[T]) clickCell(k string, c int, e on.Event) tea.Cmd {
	if e.Msg != nil && e.Msg.Mouse().Mod.Contains(tea.ModShift) {
		return on.Pass // the collection marks a range of rows
	}
	was := m.col
	m.col = c
	if r, ok := m.rows.Cursor(); ok && r.Key == k {
		if was == c {
			return on.Pass // as a click on the row, which can mark it
		}
		return m.moved()
	}
	return on.Pass
}

// footed reports whether the table shows its footer.
func (m *Model[T]) footed() bool {
	if m.footer != 0 {
		return m.footer > 0
	}
	for c := range m.cols {
		if m.cols[c].footer != nil {
			return true
		}
	}
	return false
}

// footCache keeps the footer's values and the rows they were worked out
// from, so they're worked out again only when those rows change.
type footCache[T any] struct {
	query  string
	shown  int // rows shown, which expanding a match under the filter changes
	rows   []T
	values []string
	done   []bool
}

// footValue returns column c's [Column.Footer] for the rows shown, in the
// order shown. The rows include those in folded groups, but not group
// headings.
func (m *Model[T]) footValue(c int) string {
	fc := &m.foot
	if fc.values == nil || fc.query != m.Query() || fc.shown != m.rows.Len() {
		*fc = footCache[T]{query: m.Query(), shown: m.rows.Len(), values: make([]string, len(m.cols)), done: make([]bool, len(m.cols))}
	}
	if !fc.done[c] {
		if fc.rows == nil {
			fc.rows = m.shownRows()
		}
		fc.values[c], fc.done[c] = m.cols[c].footer(fc.rows), true
	}
	return fc.values[c]
}

// shownRows returns the rows the filter shows, or every row without a query,
// in the order shown. It includes rows in folded groups, because the filter
// shows its matches there too. It leaves out rows that show only for the
// matches inside them.
func (m *Model[T]) shownRows() []T {
	if m.Query() == "" {
		out := make([]T, 0, len(m.data))
		for _, e := range m.view {
			if e.row >= 0 {
				out = append(out, m.data[e.row])
			}
		}
		return out
	}
	out := make([]T, 0, m.rows.Len())
	for j := range m.rows.Len() {
		r := m.rows.Row(j)
		if e, ok := m.entryOf(r.Source, r.Index); ok && e.row >= 0 && !r.Ancestor {
			out = append(out, m.data[e.row])
		}
	}
	return out
}

// footerLine draws the footer. Each column with a [Column.Footer] shows its
// value. The first column shown without one has the number of rows, which
// can run on over the columns after it that have no footer either.
func (m *Model[T]) footerLine(st *Styles) bloom.Child {
	p := &m.laid
	kids := make([]bloom.Child, 0, len(p.cols)+2)
	if p.gutter > 0 {
		kids = append(kids, bloom.Fixed(p.gutter, nil))
	}
	sw := st.sepWidth()
	counted := false
	for i := 0; i < len(p.cols); i++ {
		s := &p.cols[i]
		col := &m.cols[s.c]
		if i > 0 && sw > 0 {
			kids = append(kids, bloom.Fixed(sw, nil))
		}
		pad := min(st.Pad, s.w/2)
		w, text, align := s.w, "", col.align
		switch {
		case col.footer != nil:
			text = m.footValue(s.c)
		case !counted:
			counted, text, align = true, m.count(), lipgloss.Left
			for i+1 < len(p.cols) && m.cols[p.cols[i+1].c].footer == nil {
				i++
				w = p.cols[i].x + p.cols[i].w - s.x
			}
		}
		under := s.c
		if col.footer == nil {
			under = -1 // the count of rows
		}
		cell := bloom.Text(text).Style(st.Footer.Padding(0, pad).Align(align)).Truncate().
			On(m.rightClick(TargetFooter, "", none, under))
		kids = append(kids, bloom.Fixed(w, cell))
	}
	kids = append(kids, bloom.Space())
	return bloom.Row(kids...)
}

// count returns the text for the number of rows, and with a query, for how
// many of them the filter shows. While the skeleton shows, it says the table
// is loading.
func (m *Model[T]) count() string {
	if m.skeletal() {
		return "loading…"
	}
	shown, total := m.Matched()
	noun := " rows"
	if total == 1 {
		noun = " row"
	}
	if m.Query() != "" {
		return strconv.Itoa(shown) + " of " + strconv.Itoa(total) + noun
	}
	return strconv.Itoa(total) + noun
}

// shineWidth is the width of the skeleton's shine, in cells.
const shineWidth = 6

// skeleton draws rows of bars in the shape of the columns, in place of the
// rows while they're read. The bars are the same each time. With the
// [Styles] Shimmer set, a slanted band of shine sweeps across them.
func (m *Model[T]) skeleton(st *Styles) bloom.Child {
	shine := -1 << 30 // the left edge of the band, on the first line
	if st.Shimmer > 0 && st.SkeletonShine != "" && m.shimmer.Animating() {
		span := m.laid.width + 2*shineWidth
		at := float64(m.shimmer.Elapsed()%st.Shimmer) / float64(st.Shimmer)
		shine = int(at*float64(span)) - shineWidth
	}
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		h := ctx.Height()
		lines := make([]bloom.Child, 0, h)
		for y := range h {
			lines = append(lines, bloom.Fixed(1, m.line(nil, m.separator(st, lipgloss.NewStyle()), func(i int) bloom.Child {
				s := &m.laid.cols[i]
				pad := min(st.Pad, s.w/2)
				inner := max(s.w-2*pad, 0)
				// The bars have a few different widths, from half the cell to most of
				// it. The width depends only on the row and the column, so it's the same
				// in every frame.
				bar := max(inner*(5+(y*37+s.c*17)%5)/10, min(inner, 1))
				// from and to are where the band starts and ends on the bar.
				from := min(max(shine-y-(s.x+pad), 0), bar)
				to := min(max(shine-y+shineWidth-(s.x+pad), 0), bar)
				if from == to {
					return bloom.Text(strings.Repeat(st.SkeletonBar, bar)).Style(st.Skeleton.Padding(0, pad)).NoWrap()
				}
				return bloom.Row(
					bloom.Fixed(pad+from, bloom.Text(strings.Repeat(st.SkeletonBar, from)).Style(st.Skeleton.PaddingLeft(pad)).NoWrap()),
					bloom.Fixed(to-from, bloom.Text(strings.Repeat(st.SkeletonShine, to-from)).Style(st.SkeletonShineStyle).NoWrap()),
					bloom.Fill(bloom.Text(strings.Repeat(st.SkeletonBar, bar-to)).Style(st.Skeleton).NoWrap()),
				)
			})))
		}
		return bloom.Column(lines...)
	})
}

func pick[V any](cond bool, a, b V) V {
	if cond {
		return a
	}
	return b
}
