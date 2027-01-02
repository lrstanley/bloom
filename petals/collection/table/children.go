// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Children nests rows, which makes the table a tree. fn returns the rows
// inside a row, or none for a row with nothing inside it. The rows given to
// [Model.SetRows] are then the top level. A nil fn, the default, nests
// nothing.
//
// A row with children is a branch. It starts collapsed, and the first of the
// columns given draws the indent, the guides and an arrow for it. Give that
// column [Column.Pin] if the columns can scroll sideways, so that the tree
// stays in sight. Enter expands and collapses a branch, instead of activating
// it, and so does a click on its arrow. A click elsewhere on the row does too,
// unless it marks the row, with [SelectMultiple], or moves a cell cursor.
//
// Rows are sorted among their siblings, so each stays under its parent. The
// filter keeps the ancestors of what it matches. With [SelectMultiple],
// marking a branch marks everything inside it.
//
// fn is called for every row, expanded or not, each time the rows are given
// or read again, so a row can't be inside itself. Give the rows keys with
// [Model.Key], so that they stay expanded when that happens. [Model.GroupBy]
// has no effect while rows nest.
func (m *Model[T]) Children(fn func(row T) []T) *Model[T] {
	m.children = fn
	return m.Refresh()
}

// Guides sets the lines that show which parent each row hangs from, in a
// table with [Model.Children]. Use [collection.GuideLines] or
// [collection.GuideRounded]. By default there are none, only the indent and
// the arrows.
func (m *Model[T]) Guides(g collection.Guide) *Model[T] { m.look.guide = g; return m.refresh() }

// OnExpand sets fn to run when the user expands or collapses a row that has
// children. Without it, the table sends an [ExpandMsg].
func (m *Model[T]) OnExpand(fn func(msg ExpandMsg[T]) tea.Cmd) *Model[T] { m.onExpand = fn; return m }

// ExpandMsg reports that a row with children was expanded or collapsed. It's
// sent when [Model.OnExpand] isn't set.
type ExpandMsg[T any] struct {
	Event[T]

	// Expanded is whether the row shows its children now.
	Expanded bool
}

// Expanded reports whether the row with key k is set to show its children
// (see [Model.Children]).
func (m *Model[T]) Expanded(k string) bool { return m.nest != nil && m.rows.Expanded(k) }

// SetExpanded expands or collapses the row with key k, which must be one of
// the rows given or inside one of them. If the cursor is inside a row being
// collapsed, it moves onto that row. It doesn't run OnExpand. Use
// [Model.FoldAll] for every row at once.
func (m *Model[T]) SetExpanded(k string, expanded bool) *Model[T] {
	if m.nest != nil {
		m.rows.SetExpanded(k, expanded)
		m.foot = footCache[T]{}
	}
	return m
}

// Reveal expands the ancestors of the row with key k, and moves the cursor to
// it. It reports whether the cursor is there, which it isn't if there is no
// such row or the filter hides it. It doesn't run OnExpand or OnMove.
func (m *Model[T]) Reveal(k string) bool {
	if m.nest != nil {
		if e, ok := m.entryAt(k); ok {
			m.rows.SetExpandedKeys(true, m.ancestors(e.row)...)
		}
	}
	return m.rows.SetCursor(k)
}

// nesting is how the rows of a table with [Model.Children] nest. Rows are
// indexes into the model's data, which has each row followed by everything
// inside it.
type nesting struct {
	// top is the rows at the top level, and kids the rows directly inside each
	// row, both in the order shown.
	top  []int
	kids [][]int
	// parent is the row each row is inside, or -1 at the top level.
	parent []int
	// widths is the width of the widest value of the first column at each
	// depth, in the rows measured.
	widths []int
}

// gather reads the rows given, and with Children, everything inside them.
func (m *Model[T]) gather() {
	if m.children == nil {
		m.data, m.nest = m.given, nil
		return
	}
	data, n := make([]T, 0, len(m.given)), &nesting{}
	var read func(rows []T, parent int) []int
	read = func(rows []T, parent int) []int {
		if len(rows) == 0 {
			return nil
		}
		level := make([]int, len(rows))
		for j, row := range rows {
			i := len(data)
			level[j] = i
			data = append(data, row)
			n.parent, n.kids = append(n.parent, parent), append(n.kids, nil)
			n.kids[i] = read(m.children(row), i)
		}
		return level
	}
	n.top = read(m.given, -1)
	m.data, m.nest = data, n
}

// nested reports whether any row has children. The first column then draws
// the tree.
func (m *Model[T]) nested() bool { return m.nest != nil && len(m.data) > len(m.nest.top) }

// grouped reports whether the rows are in groups. Rows that nest never are.
func (m *Model[T]) grouped() bool { return m.group != nil && m.nest == nil }

// ancestors returns the keys of the rows that row i is inside, the nearest
// first.
func (m *Model[T]) ancestors(i int) []string {
	var out []string
	for p := m.nest.parent[i]; p >= 0; p = m.nest.parent[p] {
		out = append(out, m.keyOf(p))
	}
	return out
}

// measureNest measures the first column of the first n rows at each depth.
// The room for the indent is added when the columns are placed, because it
// depends on the look.
func (m *Model[T]) measureNest(n int) {
	m.nest.widths = m.nest.widths[:0]
	if len(m.cols) == 0 {
		return
	}
	depths := make([]int, n)
	for i := range n {
		// A row comes after its parent, whose depth is therefore known.
		if p := m.nest.parent[i]; p >= 0 {
			depths[i] = depths[p] + 1
		}
		for len(m.nest.widths) <= depths[i] {
			m.nest.widths = append(m.nest.widths, 0)
		}
		w := &m.nest.widths[depths[i]]
		*w = max(*w, m.method.StringWidth(m.cols[0].value(m.data[i])))
	}
}

// arrangeNest sorts the rows among their siblings, and gives them to the
// collection as a tree.
func (m *Model[T]) arrangeNest() {
	var visit func(level []int)
	visit = func(level []int) {
		slices.Sort(level) // the order given, which sorting then keeps for equal rows
		m.sort(level)
		for _, i := range level {
			m.view = append(m.view, entry{row: i})
			visit(m.nest.kids[i])
		}
	}
	visit(m.nest.top)
}

// level is the source for rows that nest: the rows at the top level, or those
// directly inside one row, in the order shown.
type level[T any] struct {
	m    *Model[T]
	rows []int
}

func (s level[T]) Len() int { return len(s.rows) }

func (s level[T]) Item(i int) collection.Item {
	r := s.rows[i]
	it := collection.Item{Key: s.m.keyOf(r), Text: s.m.itemText(r)}
	if kids := s.m.nest.kids[r]; len(kids) > 0 {
		it.Children = level[T]{s.m, kids}
	}
	return it
}

// expanded handles a branch of the collection being expanded or collapsed. A
// branch is a group's heading, or a row with children.
func (m *Model[T]) expanded(msg collection.ExpandMsg) tea.Cmd {
	if g, ok := groupOf(msg.Key); ok {
		m.folded[g] = !msg.Expanded
		return nil
	}
	e, ok := m.entryOf(msg.Source, msg.Index)
	if !ok {
		return nil
	}
	out := ExpandMsg[T]{Event: m.event(e), Expanded: msg.Expanded}
	if m.onExpand != nil {
		return m.onExpand(out)
	}
	return func() tea.Msg { return out }
}

// branchSide returns what the [KeyMap] Left key, for dir -1, or Right key,
// for dir 1, does in a table whose rows nest, or nil if it does nothing.
//
// Expanding and collapsing the row under the cursor goes first, then moving
// along the cells or scrolling the columns. If there's nothing to do there
// either, a row cursor steps into the row or out to its parent. A cell cursor
// does all this only from the first column.
func (m *Model[T]) branchSide(dir int) func() tea.Cmd {
	r, ok := m.rows.Cursor()
	if !ok {
		return nil
	}
	inTree := m.cursor == CursorRow || m.col == 0
	// A filter keeps a branch open while there are matches inside it, so only
	// one that is itself expanded can be collapsed.
	switch {
	case inTree && dir > 0 && r.Branch && !r.Expanded:
		return m.rows.Expand
	case inTree && dir < 0 && r.Expanded && m.rows.Expanded(r.Key):
		return m.rows.Collapse
	case m.canStep(dir):
		return func() tea.Cmd { return m.step(dir) }
	case dir > 0 && m.cursor == CursorRow && r.Expanded:
		return m.rows.Expand
	case inTree && dir < 0 && r.Depth > 0:
		return m.rows.Collapse
	}
	return nil
}

// foldBranch collapses or expands the row under the cursor. On a row without
// children, it collapses the row's parent and moves the cursor there.
func (m *Model[T]) foldBranch() tea.Cmd {
	r, ok := m.rows.Cursor()
	switch {
	case !ok:
		return nil
	case r.Branch:
		return m.rows.Activate()
	case r.Depth == 0:
		return nil
	}
	return tea.Batch(m.rows.Collapse(), m.rows.Activate())
}

// canFold reports whether the [KeyMap] Fold key would do anything.
func (m *Model[T]) canFold() bool {
	if m.grouped() {
		return true
	}
	r, ok := m.rows.Cursor()
	return ok && m.nested() && (r.Branch || r.Depth > 0)
}

// branchKeys returns the keys of the rows that have children.
func (m *Model[T]) branchKeys() []string {
	var ks []string
	for i, kids := range m.nest.kids {
		if len(kids) > 0 {
			ks = append(ks, m.keyOf(i))
		}
	}
	return ks
}

// foldAllRows collapses or expands every row with children. When collapsing,
// a cursor inside a row moves out to the top level.
func (m *Model[T]) foldAllRows(folded bool) {
	e, was, had := m.cursorEntry()
	m.rows.SetExpandedKeys(!folded, m.branchKeys()...)
	if _, k, _ := m.cursorEntry(); !had || k == was {
		return
	}
	if above := m.ancestors(e.row); len(above) > 0 {
		m.rows.SetCursor(above[len(above)-1])
	}
}

// branchHandlers returns the handlers for the arrow of the row with key k,
// which has children. A click moves the cursor to the row, and expands or
// collapses it.
func (m *Model[T]) branchHandlers(k string) []on.Handler {
	return []on.Handler{
		on.Click(func() tea.Cmd {
			if m.edit != nil {
				return nil
			}
			moved, ok := m.moveOnto(k)
			if !ok {
				return nil
			}
			return tea.Batch(moved, m.rows.Activate())
		}),
		// Each click expands or collapses the row. Without this handler, the
		// second of two quick clicks would also count as a double click on the
		// row.
		on.DoubleClick(func() tea.Cmd { return nil }),
	}
}

// treeText is how many cells of text the first column keeps beside its tree,
// or fewer if its values are narrower. A deep row's indent is cut before that.
const treeText = 8

// treeRoom returns the room in the first column for the indent of a row at
// depth, and for the arrow after it, in a cell with w cells for both and the
// text.
func (m *Model[T]) treeRoom(depth, w int) (indent, arrow int) {
	arrow = min(m.sizes.Branch, w)
	text := treeText
	if depth < len(m.nest.widths) {
		text = min(text, m.nest.widths[depth])
	}
	return min(depth*m.sizes.Indent, max(w-arrow-text, 0)), arrow
}

// inTree reports whether column c draws the tree.
func (m *Model[T]) inTree(c int) bool { return c == 0 && m.nested() }

// treeCell puts the indent, the guides and the arrow of row r before text,
// which is the content of the row's first cell c. The cell is w cells wide,
// padding included, and is drawn on fill with its text in ink.
func (m *Model[T]) treeCell(st *Styles, r *collection.Row, c *Cell[T], w int, fill lipgloss.Style, ink collection.RowText, text bloom.Child) bloom.Child {
	pad := min(st.Pad, w/2)
	indent, arrow := m.treeRoom(r.Depth, max(w-2*pad, 0))
	guide, branch := st.Rows.GuideStyle, st.Rows.BranchStyle
	switch {
	case c.Current && c.Focused:
		guide, branch = ink.Muted, ink.Text
	case r.Cursor && r.Focused:
		guide, branch = st.Rows.CursorBranchStyle, st.Rows.CursorBranchStyle
	}
	kids := []bloom.Child{bloom.Fixed(pad, nil)}
	if indent > 0 {
		kids = append(kids, bloom.Fixed(indent, bloom.Text(guides(st.Rows.Guide, r, m.method)).Style(style.Onto(guide, fill)).NoWrap()))
	}
	if arrow > 0 {
		var mark bloom.Child
		switch {
		case r.Branch:
			mark = bloom.Text(pick(r.Expanded, st.Rows.Expanded, st.Rows.Collapsed)).
				Style(style.Onto(branch, fill)).NoWrap().On(m.branchHandlers(r.Key)...)
		case r.Depth > 0 && indent > (r.Depth-1)*m.sizes.Indent: // the line it carries on is in sight
			mark = bloom.Text(st.Rows.Guide.Leaf).Style(style.Onto(guide, fill)).NoWrap()
		}
		kids = append(kids, bloom.Fixed(arrow, mark))
	}
	return bloom.Box(fill, bloom.Row(append(kids, bloom.Fill(text))...))
}

// guides returns the lines of g in the indent of row r, as [collection.Guide.Indent]
// does, with Pipe measured by method.
func guides(g collection.Guide, r *collection.Row, method ansi.Method) string {
	if r.Depth == 0 || (g.Tee == "" && g.Elbow == "") {
		return ""
	}
	var b strings.Builder
	for d := 1; d < r.Depth; d++ {
		b.WriteString(pick(r.Continues(d), g.Pipe, strings.Repeat(" ", method.StringWidth(g.Pipe))))
	}
	b.WriteString(pick(r.Last(), g.Elbow, g.Tee))
	return b.String()
}

// guided reports whether the table draws guides in the first column.
func (m *Model[T]) guided(st *Styles) bool {
	return m.nested() && (st.Rows.Guide.Tee != "" || st.Rows.Guide.Elbow != "")
}

// guideGap returns the gap under row r in a table with guides, which carry on
// through it. It returns nil if there's no gap there.
func (m *Model[T]) guideGap(r *collection.Row) bloom.Child {
	st := &m.drawn
	if st.Rows.Gap <= 0 || !m.guided(st) || r.At >= m.rows.Len()-1 {
		return nil
	}
	s := m.laid.find(0)
	if s == nil {
		return bloom.Fixed(st.Rows.Gap, nil)
	}
	pad := min(st.Pad, s.w/2)
	indent, arrow := m.treeRoom(r.Depth, max(s.w-2*pad, 0))
	var b strings.Builder
	for d := 1; d <= r.Depth; d++ {
		b.WriteString(pick(r.Continues(d), st.Rows.Guide.Pipe, strings.Repeat(" ", m.method.StringWidth(st.Rows.Guide.Pipe))))
	}
	var down bloom.Child
	if r.Expanded {
		down = bloom.Text(st.Rows.Guide.Pipe).Style(st.Rows.GuideStyle).NoWrap()
	}
	line := bloom.Row(
		bloom.Fixed(s.x+pad, nil),
		bloom.Fixed(indent, bloom.Text(b.String()).Style(st.Rows.GuideStyle).NoWrap()),
		bloom.Fixed(arrow, down),
		bloom.Space(),
	)
	lines := make([]bloom.Child, st.Rows.Gap)
	for i := range lines {
		lines[i] = bloom.Fixed(1, line)
	}
	return bloom.Column(lines...)
}
