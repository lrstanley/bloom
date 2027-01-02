// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"strings"
	"unicode/utf8"

	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/internal/menubox"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Measure implements [bloom.Measurer]. The width fits the widest option or
// the placeholder, what sits beside it in the field, and a label before the
// field. The height fits the field, and the error under it if that shows. In
// a slot sized to its content, the field therefore keeps its width as the
// value changes.
func (m *Select[T]) Measure(avail bloom.Size) bloom.Size {
	st := m.st()
	box, _, _ := st.State(false, m.ShowsErr(), m.disabled)
	w := max(m.method.StringWidth(m.placeholder), m.wide.by[m.method].label) + box.GetHorizontalFrameSize()
	// beside adds the width of something drawn beside the value, with the
	// space Layout draws before it.
	beside := func(s string) {
		if n := m.method.StringWidth(s); n > 0 {
			w += 1 + n
		}
	}
	if m.clearable {
		beside(st.Clear)
	}
	if m.ShowsErr() {
		beside(st.Mark)
	}
	beside(strings.TrimSpace(st.Marks.Mark(m.status).Prefix))
	if m.status.Runs() {
		arrow := st.Arrow
		if m.method.StringWidth(st.ArrowOpen) > m.method.StringWidth(arrow) {
			arrow = st.ArrowOpen
		}
		beside(arrow)
	}
	if m.label != "" && box.GetBorderTopSize() == 0 {
		w += m.method.StringWidth(m.label) + 1
	}
	h := 1 + box.GetVerticalFrameSize()
	if m.ShowsErr() {
		h++
	}
	return bloom.Size{W: min(w, avail.W), H: min(h, avail.H)}
}

// Layout implements [bloom.Child]. It draws the field, with its label on the
// top border or before the field. The error goes under the field once it
// shows, and the menu floats from the field while it's open.
//
// Layout doesn't change the select. The handlers it makes do, when they run.
func (m *Select[T]) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.In(ctx)
	// The menu draws with the styles of this layout, so that they are built
	// only once.
	m.drawn, m.method = st, ctx.WidthMethod()
	m.km()
	open := m.menu.IsOpen()
	focused := open || drawfocus.Visible(ctx, m.Focused(), m.focus)
	box, ink, labelStyle := st.State(focused, m.ShowsErr(), m.disabled)
	edged := box.GetBorderTopSize() > 0

	// What sits beside the value starts with a space, drawn in the field's
	// ink. A field whose well is shown by an underline is then underlined
	// all the way across.
	parts := make([]bloom.Child, 0, 5)
	side := func(t bloom.TextNode, s string, sty lipgloss.Style) bloom.SlotNode {
		return bloom.Auto(t.Style(style.Onto(sty, ink)).NoWrap()).Min(m.method.StringWidth(s))
	}
	parts = append(parts, bloom.Fill(m.value(&st, ink)))
	if m.clearable && m.chosen >= 0 && m.opens() && !open && st.Clear != "" {
		s := " " + st.Clear
		parts = append(parts, side(bloom.Text(s).HoverStyle(style.Onto(st.ClearHover, ink)).
			On(on.Click(m.clear)), s, st.ClearStyle))
	}
	if m.ShowsErr() && st.Mark != "" {
		s := " " + st.Mark
		parts = append(parts, side(bloom.Text(s), s, st.MarkStyle))
	}
	mk := st.Marks.Mark(m.status)
	if mark := strings.TrimSpace(mk.Prefix); mark != "" {
		s := " " + mark
		parts = append(parts, side(bloom.Text(s), s, mk.PrefixStyle))
	}
	if m.status.Runs() {
		arrow := st.Arrow
		if open {
			arrow = st.ArrowOpen
		}
		if arrow != "" {
			s := " " + arrow
			parts = append(parts, side(bloom.Text(s), s, st.ArrowStyle))
		}
	}

	tip := feedback.Tip(m.status, m.why)
	field := bloom.Box(box, bloom.Row(parts...)).ID(m.id).Tooltip(tip).TooltipOpen(tip != "" && m.pinned())
	switch {
	case m.disabled:
	case m.focus != nil:
		// With the model's focus, the Root moves the focus to this node when
		// the mouse button goes down on it, and gives it keys while it has
		// the focus.
		field = field.On(on.Click(m.toggle)).Keys(m.handlers()...).Focusable()
	case m.focused:
		// Without the model's focus, the node can't take focus, so it would
		// get keys wherever the focus is. It's given keys only while the
		// select is focused.
		field = field.On(on.Click(m.toggle)).Keys(m.handlers()...)
	default:
		field = field.On(on.Click(func() tea.Cmd { m.focused = true; return m.toggle() }))
	}
	if edged && m.label != "" {
		edge := lipgloss.NewStyle().Background(box.GetBorderTopBackground())
		field = field.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.label+" ").Style(style.Onto(labelStyle, edge)).Truncate())
	}

	// Attach puts the field and the menu in an overlay of their own. A click
	// on either one doesn't close the menu.
	out := m.menu.Attach(field, menuBody[T]{m})
	if m.ShowsErr() {
		out = bloom.Column(bloom.Auto(out), bloom.Auto(bloom.Text(m.Err().Error()).Style(st.Error)))
	} else {
		out = bloom.Column(bloom.Auto(out))
	}
	if m.label != "" && !edged {
		out = bloom.Row(bloom.Auto(bloom.Text(m.label).Style(labelStyle).NoWrap()), bloom.Fill(out)).Gap(1)
	}
	return out
}

// value returns the label of the option the field shows, or the placeholder.
// It's cut with "…" if it doesn't fit.
func (m *Select[T]) value(st *SelectStyles, ink lipgloss.Style) bloom.Child {
	i := m.showing()
	if i < 0 {
		return bloom.Text(m.placeholder).Style(style.Onto(st.Placeholder, ink)).Truncate()
	}
	vs := st.Value
	if !m.disabled && !m.status.Runs() {
		vs = st.Struck
	}
	return bloom.Text(m.opts[i].Label).Style(style.Onto(vs, ink)).Truncate()
}

// menuBody is the content of the open menu: the options and their scrollbar,
// and the hint of the option under the cursor. The letters typed to find an
// option are on the menu's top border. How to put the value back is on its
// bottom border, or on a line under the hint if it has no bottom border.
//
// menuBody measures to the options it shows, so the menu is no bigger than
// they need, and its float is no bigger than the room it has.
type menuBody[T comparable] struct{ m *Select[T] }

// Measure implements [bloom.Measurer]. The width fits the widest option with
// its detail, the list's marks, and a scrollbar beside them. The height fits
// the options, up to the MenuRows of the styles, and the lines under them.
func (b menuBody[T]) Measure(avail bloom.Size) bloom.Size {
	m := b.m
	st := &m.drawn
	rowW := m.wide.rowWidth(&st.List, markWidth(m.method, st.List.Rows.Chosen), m.method)
	rows := m.list.Len()
	if st.MenuRows > 0 {
		rows = min(rows, st.MenuRows)
	}
	h := menubox.RowsTall(rows, st.List.Rows.Gap) + m.footLines(st)
	w := rowW + st.Menu.GetHorizontalFrameSize()
	h += st.Menu.GetVerticalFrameSize()
	h = min(h, avail.H)
	if m.barBeside(st, h) {
		w++
	}
	return bloom.Size{W: min(w, avail.W), H: h}
}

// Layout implements [bloom.Child].
func (b menuBody[T]) Layout(ctx bloom.Context) bloom.Child {
	m := b.m
	st := &m.drawn
	var options bloom.Child = m.list
	if m.barBeside(st, ctx.Height()) {
		options = bloom.Row(bloom.Fill(m.list), bloom.Fixed(1, m.list.Scrollbar(ctx)))
	}
	parts := []bloom.Child{bloom.Fill(options)}
	restore := m.restore()
	edged := st.Menu.GetBorderBottomSize() > 0
	if n := m.wide.hintLines(&st.MenuStyles); n > 0 {
		parts = append(parts, bloom.Fixed(n, m.hint(st)))
	}
	if m.restoreLine(st) {
		// Without a bottom border, how to put the value back goes on a line
		// of its own, under the hint. While there's nothing to put back, the
		// line stays empty, as a margin of the menu.
		var line bloom.Child
		if restore != "" {
			line = bloom.Row(bloom.Fill(nil), bloom.Auto(bloom.Text(restore+" ").Style(st.Restore).Truncate()))
		}
		parts = append(parts, bloom.Fixed(1, line))
	}
	node := bloom.Box(st.Menu, bloom.Column(parts...))
	edge := lipgloss.NewStyle().Background(st.Menu.GetBorderTopBackground())
	if typed := m.typingNow(); typed != "" && st.Menu.GetBorderTopSize() > 0 {
		node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+typed+" ").Style(style.Onto(st.Typed, edge)).Truncate())
	}
	if restore != "" && edged {
		bottom := lipgloss.NewStyle().Background(st.Menu.GetBorderBottomBackground())
		node = node.Edge(bloom.Bottom, bloom.End, bloom.Text(" "+restore+" ").Style(style.Onto(st.Restore, bottom)).NoWrap())
	}
	if !m.noScrollbar && st.Menu.GetBorderRightSize() > 0 {
		node = menubox.BarOnBorder(node, &st.Menu, m.list.Scrollbar(ctx), st.List.Rows.Scrollbar)
	}
	return node
}

// barBeside reports whether the scrollbar goes in a column beside the
// options, in a menu h rows tall.
func (m *Select[T]) barBeside(st *SelectStyles, h int) bool {
	return !m.noScrollbar && menubox.BarBeside(&st.Menu, menubox.RowsTall(m.list.Len(), st.List.Rows.Gap), h, m.footLines(st))
}

// restore returns the text that says how to put the value back. It's empty
// unless the field previews another option.
func (m *Select[T]) restore() string {
	if !m.preview || m.showing() == m.chosen {
		return ""
	}
	if b := m.km().Close; b.Enabled() {
		return b.HelpKey() + " restores"
	}
	return ""
}

// footLines returns how many lines the menu has under the options: those of
// the hint, and the line that says how to put the value back.
func (m *Select[T]) footLines(st *SelectStyles) int {
	n := m.wide.hintLines(&st.MenuStyles)
	if m.restoreLine(st) {
		n++
	}
	return n
}

// restoreLine reports whether the menu has a line of its own that says how
// to put the value back. It does if the select previews and the menu has no
// bottom border to say it on.
func (m *Select[T]) restoreLine(st *SelectStyles) bool {
	return m.preview && st.Menu.GetBorderBottomSize() == 0 && m.km().Close.Enabled()
}

// hint returns the hint of the option under the cursor.
func (m *Select[T]) hint(st *SelectStyles) bloom.Child {
	i := m.cursor()
	if i < 0 {
		return nil
	}
	return hintLine(m.opts[i].Hint, &st.List, st.Hint, st.HintLines, m.method)
}

// row returns an option's row in the menu. If the cursor is on the option,
// the letters typed to find it are highlighted in its label. Beside the
// label is the option's detail, or the reason it can't be picked, in a
// column lined up across the options.
func (m *Select[T]) row(r list.Row) bloom.Child {
	i := index(r.Item.Key)
	if i < 0 {
		return nil
	}
	o := &m.opts[i]
	// Highlight as many of the label's first letters as the prefix has.
	var pos []int
	if prefix := m.typed.Prefix(m.now()); r.Cursor && prefix != "" && match.HasPrefixFold(o.Label, prefix) {
		n := utf8.RuneCountInString(prefix)
		pos = make([]int, 0, n)
		for at := range o.Label {
			if len(pos) == n {
				break
			}
			pos = append(pos, at)
		}
	}
	return optionRow(o, r.Row, pos, &m.wide, m.drawn.List.Rows.Locked)
}
