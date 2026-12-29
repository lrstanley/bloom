// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// minText is the fewest cells the text gets before the parts beside it are
// dropped to make room.
const minText = 6

// line is what the inputs of one line share, [Text] and [Secret]: a field
// with parts beside its text.
type line struct {
	field

	prefix, suffix string
	clearable      bool
}

// lineDrawing is what differs between the inputs of one line as they're
// drawn.
type lineDrawing struct {
	// box, ink and label are the styles of the field's state (see
	// [FieldStyles.State]).
	box, ink, label lipgloss.Style

	text     bloom.Child    // the value
	parts    []linePart     // go after the text
	below    bloom.Child    // goes under the field, or nil
	clear    func() tea.Cmd // clears the value
	handlers func() []key.Handler
	mouse    []on.Handler // go on the field's node
}

// linePart is a short text beside the value, for example a button.
type linePart struct {
	text     string
	style    lipgloss.Style
	hover    *lipgloss.Style // under the pointer, or nil for no change
	onClick  func() tea.Cmd  // nil if a click does nothing
	priority int             // parts with a lower one are dropped first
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
		return bloom.Auto(t).Min(ansi.StringWidth(s)).Collapsible(priority)
	}
	if m.prefix != "" {
		s := m.prefix + " "
		parts = append(parts, side(bloom.Text(s), s, st.Prefix, 4))
	}
	parts = append(parts, bloom.Fill(d.text).Min(minText))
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
	if m.clearable && !m.disabled && !m.ed.Empty() && st.Clear != "" {
		s := " " + st.Clear
		parts = append(parts, side(bloom.Text(s).HoverStyle(style.Onto(st.ClearHover, d.ink)).
			On(on.Click(d.clear)), s, st.ClearStyle, 5))
	}
	if m.suffix != "" {
		s := " " + m.suffix
		parts = append(parts, side(bloom.Text(s), s, st.Suffix, 2))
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
	if edged {
		edge := lipgloss.NewStyle().Background(d.box.GetBorderTopBackground())
		if m.label != "" {
			field = field.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.label+" ").Style(style.Onto(d.label, edge)).Truncate())
		}
		if m.counter {
			s, cs := m.count(st)
			field = field.Edge(bloom.Top, bloom.End, bloom.Text(" "+s+" ").Style(style.Onto(cs, edge)).NoWrap())
		}
	}

	// The field keeps its own height, however much room it's given, and the
	// error goes under it.
	rows := []bloom.Child{bloom.Auto(field)}
	if d.below != nil {
		rows = append(rows, bloom.Auto(d.below))
	}
	if m.ShowsErr() {
		rows = append(rows, bloom.Auto(bloom.Text(m.err.Error()).Style(st.Error)))
	}
	var out bloom.Child = bloom.Column(rows...)
	if m.label != "" && !edged {
		out = bloom.Row(bloom.Auto(bloom.Text(m.label).Style(d.label).NoWrap()), bloom.Fill(out)).Gap(1)
	}
	return out
}

// scrolled returns where the text is scrolled to in w cells. That's where it
// was left, moved as little as possible to bring the caret into sight. It's
// never past the end of the text, which matters after the value is set or
// the field is resized.
func (m *line) scrolled(w int) bloom.ViewportPos {
	pos := m.pos
	line := m.ed.Line(0)
	end := ansi.StringWidth(line) + 1 // one more, for the caret's cell past the text
	caret := ansi.StringWidth(line[:min(m.ed.Cursor().Col, len(line))])
	w = max(w, 1)
	switch {
	case end <= w:
		pos.X = 0
	case caret < pos.X:
		pos.X = caret
	case caret >= pos.X+w:
		pos.X = caret - w + 1
	}
	pos.X = min(pos.X, max(end-w, 0))
	return pos
}

// clicked focuses an input that keeps its own focus. With the model's focus,
// the Root moves the focus on a click.
func (m *line) clicked() {
	if m.focus == nil {
		m.focused = true
	}
}

// viewport returns the value in a viewport, scrolled to pos. It has the caret,
// and with focused, the terminal's cursor. onCaret runs after the mouse moves
// the caret, and can be nil.
func (m *line) viewport(st *Styles, ink lipgloss.Style, pos bloom.ViewportPos, focused bool, onCaret func() tea.Cmd) bloom.ViewportNode {
	vp := bloom.Viewport(m.ed.Buffer()).ID(m.textID()).At(pos).Style(ink).
		WheelStep(m.wheel).OnScroll(func(p bloom.ViewportPos) tea.Cmd { m.pos = p; return nil })
	if m.disabled {
		return vp
	}
	vp = vp.Caret(m.ed.Caret()).OnCaret(func(bloom.Range) tea.Cmd {
		m.clicked()
		if onCaret == nil {
			return nil
		}
		return onCaret()
	})
	if focused {
		cur := st.Cursor
		vp = vp.Cursor(&cur)
	}
	return vp
}
