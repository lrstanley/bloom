// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"cmp"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/fit"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// minText is the fewest cells the text gets before the parts beside it are
// dropped to make room.
const minText = 6

// line is what the inputs of one line share, [Text], [Secret], [Masked] and
// [Editable]: a field with parts beside its text.
type line struct {
	field

	prefix, suffix string
	onSuffix       func() tea.Cmd // runs when the suffix is clicked, or nil
	clearable      bool
}

// lineDrawing is what differs between the inputs of one line as they're
// drawn.
type lineDrawing struct {
	// box, ink and label are the styles of the field's state (see
	// [FieldStyles.State]).
	box, ink, label lipgloss.Style

	text     bloom.Child    // the value
	least    int            // the fewest cells text gets, or 0 for minText
	parts    []linePart     // go after the text
	stepper  bloom.Child    // goes after the parts, or nil
	below    bloom.Child    // goes under the field, or nil
	clear    func() tea.Cmd // clears the value, or nil if there's none
	handlers func() []key.Handler
	mouse    []on.Handler // go on the field's node
	method   ansi.Method  // how the terminal measures text
}

// linePart is a short text beside the value, for example a button.
type linePart struct {
	text     string
	style    lipgloss.Style
	hover    *lipgloss.Style // under the pointer, or nil for no change
	onClick  func() tea.Cmd  // nil if a click does nothing
	priority int             // parts with a lower one are dropped first
}

// oneLine returns the value in a viewport, scrolled sideways to keep the caret
// in sight. While the value is empty, the placeholder is drawn over it.
// Otherwise the ghost text is drawn after it, and a click on that runs accept.
func (m *line) oneLine(
	st *Styles, ink lipgloss.Style, focused bool, ghost string, accept func(frame func() *bloom.Frame) tea.Cmd,
) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w, method := ctx.Width(), ctx.WidthMethod()
		pos := m.scrolled(w, method)
		vp := m.marked(m.viewport(st.Cursor, ink, pos, focused, nil), st, ctx.Theme(), ink)
		s, sty := m.placeholder, st.Placeholder
		if !m.ed.Empty() {
			s, sty = ghost, st.Ghost
		}
		x := method.StringWidth(m.ed.Line(0)) - pos.X
		if s == "" || x < 0 || x >= w {
			return vp
		}
		// A layer covers what's under it and doesn't take on the field's
		// background, so give the text the field's background. When the caret is
		// at the end of the value, the layer's first cell covers it, so draw the
		// cursor on the layer's text.
		node := bloom.Text(fit.Clip(s, w-x, "…", method)).Style(style.Onto(sty, ink)).NoWrap()
		if focused && m.ed.AtEnd() {
			c := st.Cursor
			c.X, c.Y = 0, 0
			node = node.Cursor(&c)
		}
		var layer bloom.Child = node
		if ghost != "" {
			layer = node.On(on.Click(func() tea.Cmd { return accept(ctx.Frame) }))
		}
		return bloom.Overlay(vp, bloom.Layer(layer).Anchor(bloom.Start, bloom.Start).Offset(x, 0))
	})
}

// draw returns the field with the parts beside its text, the label before
// the field or on its top edge, and the error under it once it shows.
func (m *line) draw(st *Styles, d lineDrawing) bloom.Child {
	edged := d.box.GetBorderTopSize() > 0

	// Each part beside the text has a space between it and the text. The space
	// is drawn in the field's ink, so a field marked by an underline is
	// underlined all the way across. If the field is too narrow for every part,
	// the least useful parts are dropped first, so the text keeps its room.
	parts := make([]bloom.Child, 0, 7+len(d.parts))
	side := func(t bloom.TextNode, s string, sty lipgloss.Style, priority int) bloom.SlotNode {
		t = t.Style(style.Onto(sty, d.ink)).NoWrap()
		return bloom.Auto(t).Min(d.method.StringWidth(s)).Collapsible(priority)
	}
	if m.prefix != "" {
		s := m.prefix + " "
		parts = append(parts, side(bloom.Text(s), s, st.Prefix, 4))
	}
	parts = append(parts, bloom.Fill(d.text).Min(cmp.Or(d.least, minText)))
	for i := range d.parts {
		p := &d.parts[i]
		t := bloom.Text(p.text)
		if p.onClick != nil {
			t = t.On(on.Click(p.onClick))
		}
		if p.hover != nil {
			t = t.HoverStyle(style.Onto(*p.hover, d.ink))
		}
		parts = append(parts, side(t, p.text, p.style, p.priority))
	}
	if d.stepper != nil {
		parts = append(parts, d.stepper)
	}
	if m.clearable && !m.disabled && d.clear != nil && !m.ed.Empty() && st.Clear != "" {
		s := " " + st.Clear
		parts = append(parts, side(bloom.Text(s).HoverStyle(style.Onto(st.ClearHover, d.ink)).
			On(on.Click(d.clear)), s, st.ClearStyle, 5))
	}
	if m.suffix != "" {
		s := " " + m.suffix
		t := bloom.Text(s)
		if m.onSuffix != nil && !m.disabled {
			t = t.On(on.Click(m.onSuffix))
		}
		parts = append(parts, side(t, s, st.Suffix, 2))
	}
	if m.counter && !edged {
		s, cs := m.count(st)
		s = " " + s
		parts = append(parts, side(bloom.Text(s), s, cs, 3))
	}
	if m.ShowsErr() && st.Mark != "" {
		s := " " + st.Mark
		parts = append(parts, side(bloom.Text(s), s, st.MarkStyle, 6))
	}

	field := m.keyed(bloom.Box(d.box, bloom.Row(parts...)).ID(m.id), d.handlers).On(d.mouse...)
	field = m.edgeLabel(field, d.box, d.label)
	if m.counter && edged {
		edge := lipgloss.NewStyle().Background(d.box.GetBorderTopBackground())
		s, cs := m.count(st)
		field = field.Edge(bloom.Top, bloom.End, bloom.Text(" "+s+" ").Style(style.Onto(cs, edge)).NoWrap())
	}

	// The field keeps its own height, however much room it's given, and the
	// error goes under it.
	rows := []bloom.Child{bloom.Auto(field)}
	if d.below != nil {
		rows = append(rows, bloom.Auto(d.below))
	}
	return m.around(rows, d.box, d.label, st.Error)
}
