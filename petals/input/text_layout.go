// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. It lays out the field, the label before
// it or on its top edge, and the error under it once it shows.
//
// Layout doesn't change the input. Only the handlers it makes do, when they
// run. The text is a viewport of one line with a caret. Bloom draws the
// viewport's selection, copies from it, and sets the caret and the selection
// from the mouse.
func (m *Text) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.In(ctx)
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	box, ink, label := st.State(focused, m.ShowsErr(), m.disabled)
	d := lineDrawing{
		box: box, ink: ink, label: label,
		text:     m.text(&st, ink, focused),
		clear:    func() tea.Cmd { return m.clear(ctx.Frame) },
		handlers: func() []key.Handler { return m.handlers(ctx.Frame) },
	}
	if km := m.km(); st.AcceptHint && km.Accept.Enabled() && m.ghost(focused) != "" {
		d.parts = []linePart{{
			text:    " " + st.Hint.Binding(km.Accept),
			onClick: func() tea.Cmd { return m.accept(ctx.Frame) }, priority: 1,
		}}
	}
	return m.draw(&st, d)
}

// text returns the value in a viewport, scrolled sideways to keep the caret
// in sight. The placeholder is drawn over it while the value is empty, and
// the ghost text after the value otherwise.
func (m *Text) text(st *Styles, ink lipgloss.Style, focused bool) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		pos := m.scrolled(ctx.Width())
		vp := m.viewport(st.Cursor, ink, pos, focused, nil)
		s, sty := m.placeholder, st.Placeholder
		if !m.ed.Empty() {
			s, sty = m.ghost(focused), st.Ghost
		}
		x := ansi.StringWidth(m.ed.Line(0)) - pos.X
		w := ctx.Width()
		if s == "" || x < 0 || x >= w {
			return vp
		}
		// A layer covers what's under it and doesn't take on the field's
		// background, so give the text the field's background. When the caret is
		// at the end of the value, the layer's first cell covers it, so draw the
		// cursor on the layer's text.
		node := bloom.Text(ansi.Truncate(s, w-x, "…")).Style(style.Onto(sty, ink)).NoWrap()
		if focused && m.ed.AtEnd() {
			c := st.Cursor
			c.X, c.Y = 0, 0
			node = node.Cursor(&c)
		}
		var layer bloom.Child = node
		if m.ghost(focused) != "" {
			layer = node.On(on.Click(func() tea.Cmd { return m.accept(ctx.Frame) }))
		}
		return bloom.Overlay(vp, bloom.Layer(layer).Anchor(bloom.Start, bloom.Start).Offset(x, 0))
	})
}
