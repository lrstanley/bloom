// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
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
		box: box, ink: ink, label: label, method: ctx.WidthMethod(),
		text:     m.oneLine(&st, ink, focused, m.ghost(focused), m.accept),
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
