// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/match"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Area returns child with the menu over it, as its context menu. A right
// click in child opens the menu at the pointer, and so does the [KeyMap] Open
// key, at its [Model.KeyRect]. A node in child that handles right clicks itself
// gets them first, for example to call [Model.SetItems] and [Model.OpenAt]
// for the row that was clicked.
//
// Always lay the menu out, open or not. It adds nothing to child while it's
// closed.
func (m *Model) Area(child bloom.Child) bloom.Child {
	return m.over(child, func(base bloom.BoxNode) bloom.BoxNode {
		return base.On(on.RightClickAt(func(e on.Event) tea.Cmd { return m.OpenAt(e.Screen) })).
			Keys(key.Do(m.km().Open, m.openKey).When(m.keyOpens))
	})
}

// Attach returns child with the menu over it, for a program that opens the
// menu itself. For the menu of a button, child is the button, and pressing it
// calls [Model.Toggle]. A click on child doesn't close a menu opened that
// way, so that the button can.
//
// For a menu at a point, child is what the points are in, such as the whole
// page, and [Model.OpenAt] opens the menu. A click anywhere else then closes
// it.
//
// Always lay the menu out, open or not. It adds nothing to child while it's
// closed.
func (m *Model) Attach(child bloom.Child) bloom.Child {
	return m.over(child, func(base bloom.BoxNode) bloom.BoxNode { return base })
}

// over lays out the menu over child. bind adds the handlers of the node
// around child.
func (m *Model) over(child bloom.Child, bind func(bloom.BoxNode) bloom.BoxNode) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		// The rows draw with the styles of this layout, so that they are made
		// only once.
		if m.IsOpen() {
			m.drawn, m.method = m.styles.In(ctx), ctx.WidthMethod()
		}
		m.frame = ctx.Frame
		base := bind(bloom.Box(lipgloss.NewStyle(), child).ID(m.base()))
		if !m.IsOpen() || !m.placed {
			return m.float.Attach(base, body{m, 0})
		}
		// The nodes are nested as Attach nests them. Nodes in child without
		// an ID are then the same nodes before and after the menu closes, so
		// the click that closes it still reaches them.
		return bloom.LayoutFunc(func(bloom.Context) bloom.Child {
			return bloom.Overlay(base, m.float.Layer(body{m, 0}))
		})
	})
}

// source gives a level's items to its collection.
type source struct {
	m *Model
	l *level
}

// Len implements [collection.Source].
func (s source) Len() int { return len(s.l.items) }

// Item implements [collection.Source].
func (s source) Item(j int) collection.Item {
	it := &s.l.items[j]
	text := it.Label
	if it.inert && text != "" {
		// The collection draws headings itself, without the space that the
		// rows draw at their left edge.
		rows := &s.m.drawn.Rows
		text = strings.Repeat(" ", s.m.method.StringWidth(rows.Lead)+rows.Pad) + text
	}
	return collection.Item{
		Key: strconv.Itoa(j), Text: text, Inert: it.inert,
		Disabled: !it.Status.Runs(), Danger: it.Danger,
	}
}

// columns holds the widths of what goes before the labels of a level, with
// the space after each.
type columns struct{ mark, icon int }

func (l *level) columns(st *Styles, method ansi.Method) columns {
	var c columns
	for i := range l.items {
		it := &l.items[i]
		switch it.Kind {
		case Action:
		case Check:
			c.mark = max(c.mark, method.StringWidth(st.CheckOn)+1, method.StringWidth(st.CheckOff)+1)
		case Radio:
			c.mark = max(c.mark, method.StringWidth(st.RadioOn)+1, method.StringWidth(st.RadioOff)+1)
		}
		if it.Icon != "" {
			c.icon = max(c.icon, method.StringWidth(it.Icon)+1)
		}
	}
	return c
}

// head returns how many lines the title takes, with its margin.
func (l *level) head(st *Styles) int {
	if l.title == "" {
		return 0
	}
	return 1 + st.Title.GetVerticalFrameSize()
}

// height returns how many lines the title and every item take.
func (l *level) height(st *Styles) int {
	return l.head(st) + len(l.items) + (len(l.items)-1)*st.Rows.Gap
}

// body is a level's box, with the submenu open from it.
type body struct {
	m *Model
	i int
}

// Measure implements [bloom.Measurer]. The size fits every item in full, up
// to the MaxWidth of the styles.
func (b body) Measure(avail bloom.Size) bloom.Size {
	st, l, method := &b.m.drawn, b.m.levels[b.i], b.m.method
	cols := l.columns(st, method)
	w := 0
	for i := range l.items {
		it := &l.items[i]
		n := method.StringWidth(it.Label)
		if !it.inert {
			mk := st.Marks.Mark(it.Status)
			n += cols.mark + cols.icon + method.StringWidth(mk.Prefix)
			if why := reason(it); why != "" {
				n += 2 + method.StringWidth(why)
			}
			if end := method.StringWidth(ending(st, it, lipgloss.NewStyle(), nil)); end > 0 {
				n += st.Gap + end
			}
		}
		w = max(w, n)
	}
	w += method.StringWidth(st.Rows.Lead) + 2*st.Rows.Pad
	if l.title != "" {
		w = max(w, method.StringWidth(l.title)+st.Title.GetHorizontalFrameSize())
	}
	w += st.Box.GetHorizontalFrameSize()
	h := min(l.height(st)+st.Box.GetVerticalFrameSize(), avail.H)
	if b.barBeside(h) {
		w++
	}
	if b.seamed() {
		w++
	}
	if st.MaxWidth > 0 {
		w = min(w, st.MaxWidth)
	}
	return bloom.Size{W: min(w, avail.W), H: h}
}

// barBeside reports whether the scrollbar goes in a column beside the items,
// in a box h rows tall. It does if the box has no right border and the items
// don't all fit.
func (b body) barBeside(h int) bool {
	st, l := &b.m.drawn, b.m.levels[b.i]
	return st.Box.GetBorderRightSize() == 0 && l.height(st) > h-st.Box.GetVerticalFrameSize()
}

// seamed reports whether the body is a submenu with the Seam of the styles.
func (b body) seamed() bool {
	st := &b.m.drawn
	return b.i > 0 && st.SubGap == 0 && st.Box.GetHorizontalBorderSize() == 0 && st.Seam.GetBorderStyle() != lipgloss.Border{}
}

// Layout implements [bloom.Child].
func (b body) Layout(ctx bloom.Context) bloom.Child {
	m := b.m
	st, l := &m.drawn, m.levels[b.i]
	l.cols = l.columns(st, m.method)
	bar := func() bloom.ScrollbarNode {
		bs := st.Rows.Scrollbar
		if _, unset := bs.ThumbStyle.GetForeground().(lipgloss.NoColor); unset {
			bs.ThumbStyle = bs.ThumbStyle.Foreground(st.Box.GetBorderRightForeground())
		}
		return l.rows.Scrollbar(ctx).Style(bs)
	}
	var rows bloom.Child = l.rows
	if b.barBeside(ctx.Height()) {
		rows = bloom.Row(bloom.Fill(l.rows), bloom.Fixed(1, bar()))
	}
	if l.title != "" {
		rows = bloom.Column(
			bloom.Fixed(l.head(st), bloom.Row(bloom.Auto(bloom.Text(l.title).Style(st.Title).Truncate()))),
			bloom.Fill(rows),
		)
	}
	box := bloom.Box(st.Box, rows)
	if st.Box.GetBorderRightSize() > 0 {
		box = box.Edge(bloom.Right, bloom.Stretch, bar())
	}
	if typed := m.typed.Typed(m.now()); typed != "" && b.i == m.active() && st.Box.GetBorderTopSize() > 0 {
		edge := lipgloss.NewStyle().Background(st.Box.GetBorderTopBackground())
		box = box.Edge(bloom.Top, bloom.Start, bloom.Text(" "+typed+" ").Style(style.Onto(st.Typed, edge)).Truncate())
	}

	var out bloom.Child = box
	if b.seamed() {
		side, _ := ctx.Side()
		out = bloom.Box(st.Seam.BorderLeft(side != bloom.Left).BorderRight(side == bloom.Left), box)
	}

	// The box is in the submenu's overlay even without a submenu, so that the
	// rows are the same nodes when one opens.
	sub, next := m.none, bloom.Child(nil)
	if b.i+1 < len(m.levels) {
		below := m.levels[b.i+1]
		sub, next = below.float, body{m, b.i + 1}
		// The submenu is placed against the row of its item. Go past the edge
		// of the box around the row, and line up the submenu's first item
		// with the row.
		gap := st.SubGap + st.Box.GetBorderRightSize() + st.Box.GetPaddingRight()
		if b.barBeside(ctx.Height()) {
			gap++
		}
		sub.Gap(gap).Shift(-st.Box.GetBorderTopSize() - st.Box.GetPaddingTop() - below.head(st))
	}
	out = sub.Attach(out, next)
	if b.i > 0 {
		return out
	}
	// Clicks and scrolling in the menu that nothing uses stop here, instead of
	// reaching what the menu is laid out over.
	nothing := func() tea.Cmd { return nil }
	return bloom.Box(lipgloss.NewStyle(), out).Keys(m.handlers()...).On(
		on.Click(nothing), on.RightClick(nothing), on.Scroll(func(int, int) tea.Cmd { return nil }))
}

// rowStyles returns the styles of l's collection. The rows draw their own
// lead and padding, so that the pointer is on a row's content anywhere on the
// row.
func (m *Model) rowStyles(l *level) collection.Styles {
	st := m.drawn.Rows
	st.Lead, st.LeadTail, st.Pad = "", "", 0
	st.Hover = st.Item // the highlight follows the pointer
	switch i := slices.Index(m.levels, l); {
	case i >= m.lit:
		st.Cursor, st.CursorHover, st.CursorText = st.Item, st.Item, st.Text
		st.CursorBlurred, st.CursorBlurredHover = st.Item, st.Item
	case i < m.lit-1:
		st.Cursor, st.CursorHover, st.CursorText = st.CursorBlurred, st.CursorBlurred, st.Text
	default:
		st.CursorHover = st.Cursor
	}
	return st
}

// row draws the row of an item of l, over its full width.
func (m *Model) row(l *level, r collection.Row) bloom.Child {
	st, it := &m.drawn, &l.items[r.Index]
	base := r.TextStyle()
	fill := r.Fill // everything drawn on the row must carry it
	depth := slices.Index(m.levels, l) + 1
	lit := r.Cursor && depth <= m.lit
	strong := lit && r.Focused && depth == m.lit

	cells := make([]bloom.Child, 0, 10)
	cell := func(w int, s string, ink lipgloss.Style) {
		if w > 0 {
			cells = append(cells, bloom.Fixed(w, bloom.Text(s).Style(ink).NoWrap()))
		}
	}
	// ink returns s drawn on the row. On the highlighted row, s takes the
	// color of the row's text, which can be read on any fill.
	ink := func(s lipgloss.Style) lipgloss.Style {
		switch {
		case !it.Status.Runs():
			return r.Ink.Disabled
		case strong:
			return r.Ink.Muted
		}
		return style.Onto(s, fill)
	}

	leadStyle := style.Onto(pick(strong, st.Rows.LeadStyle, st.Rows.LeadBlurred), pick(r.Fill.GetReverse(), lipgloss.NewStyle(), r.Fill))
	if w := m.method.StringWidth(st.Rows.Lead); w > 0 {
		lead := bloom.Text(pick(lit, st.Rows.Lead, "")).Style(leadStyle).NoWrap()
		// It's opaque, so that a fill in reverse video doesn't cover it.
		cells = append(cells, bloom.Fixed(w, bloom.Box(lipgloss.NewStyle(), lead).Opaque()))
	}
	cell(st.Rows.Pad, "", fill)

	mark := ""
	switch it.Kind {
	case Action:
	case Check:
		mark = pick(it.On, st.CheckOn, st.CheckOff)
	case Radio:
		mark = pick(it.On, st.RadioOn, st.RadioOff)
	}
	markStyle := ink(st.Mark)
	if strong && it.Status.Runs() {
		markStyle = r.Ink.Text
	}
	cell(l.cols.mark, mark, markStyle)
	cell(l.cols.icon, it.Icon, ink(pick(it.Danger, st.Rows.Text.Danger, st.Icon)))

	typed := 0 // how much of the label the letters typed cover
	if lit {
		typed, _ = match.PrefixFold(it.Label, m.typed.Prefix(m.now()))
	}
	label := base.Render(it.Label[typed:])
	switch {
	case typed > 0:
		label = r.Ink.Match.Render(it.Label[:typed]) + label
	case l.marks != nil && it.usable():
		label = l.marks[r.Index].render(it.Label, base, style.Onto(st.Mnemonic, base))
	}
	if mk := st.Marks.Mark(it.Status); mk.Prefix != "" {
		label = style.Onto(mk.PrefixStyle, fill).Render(mk.Prefix) + label
	}
	cells = append(cells, bloom.Auto(bloom.Text(label).Style(base).Truncate()).Min(min(m.method.StringWidth(label), 12)))
	if why := reason(it); why != "" {
		cells = append(cells, bloom.Auto(bloom.Text("  "+why).Style(style.Onto(st.Why, fill)).Truncate()))
	}
	cells = append(cells, bloom.Space())
	var over *lipgloss.Style
	if strong && it.Status.Runs() {
		over = &r.Ink.Muted // which can be read on the highlight
	}
	if end := ending(st, it, fill, over); end != "" {
		cell(st.Gap, "", fill)
		cell(m.method.StringWidth(end), end, fill)
	}
	cell(st.Rows.Pad, "", fill)

	j := r.Index
	node := bloom.Box(fill, bloom.Row(cells...)).ID(l.row(j)).
		// Only a pointer that moves takes the highlight. One that rests has
		// items scroll past under it, as keys move the highlight.
		On(on.Mouse(func(e on.Event) tea.Cmd {
			if _, moved := e.Msg.(tea.MouseMotionMsg); !moved {
				return on.Pass
			}
			return m.hovered(l, j)
		}))
	if tip := feedback.Tip(it.Status, it.Why); it.Status.Runs() && tip != "" {
		node = node.Tooltip(tip) // the reason beside the label is only for one that doesn't run
	}
	return node
}

// reason returns the text beside the label of an item that can't be picked.
func reason(it *Item) string {
	if it.Status.Runs() {
		return ""
	}
	return feedback.Tip(it.Status, it.Why)
}

// ending returns what goes at the right edge of an item, drawn on fill: its
// shortcut, and the arrow of its submenu. If over is set, it draws them
// instead of their own styles.
func ending(st *Styles, it *Item, fill lipgloss.Style, over *lipgloss.Style) string {
	if len(it.Binding.Keys) == 0 && len(it.Items) == 0 {
		return ""
	}
	ink := func(s lipgloss.Style) lipgloss.Style {
		if over != nil {
			return *over
		}
		return style.Onto(s, fill)
	}
	mk := st.Marks.Mark(it.Status)
	k := pick(mk.Dim, st.Marks.KbdDim, st.Marks.Kbd)
	k.Key, k.Bracket, k.Sep = ink(k.Key), ink(k.Bracket), ink(k.Sep)
	end := k.Binding(it.Binding)
	if end != "" && mk.Suffix != "" {
		end += ink(mk.SuffixStyle).Render(mk.Suffix)
	}
	if len(it.Items) == 0 || st.Submenu == "" {
		return end
	}
	if end != "" {
		end += fill.Render(" ")
	}
	return end + ink(st.SubmenuStyle).Render(st.Submenu)
}

func pick[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}
