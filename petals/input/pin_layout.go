// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"strings"

	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. It lays out the cells, the label above
// them, and the error under them once it shows.
//
// Layout doesn't change the input. Only the handlers it makes do, when they
// run.
func (m *PIN) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.In(ctx)
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	t, shaking := m.shaken()
	invalid := shaking || m.ShowsErr()
	_, _, labelStyle := st.State(focused, invalid, m.disabled)

	method := ctx.WidthMethod()
	row, w := m.row(&st, ctx.Width(), focused, invalid, shaking, method)
	var cells bloom.Child = m.keyed(bloom.Box(lipgloss.NewStyle(), row).ID(m.id), m.handlers)
	if shaking && st.Shake.Move {
		cells = bloom.Transition(t, cells, fx.Shake{Amount: 2, Times: 3})
	}
	line := []bloom.Child{bloom.Auto(cells)}
	if mark := " " + st.Mark; invalid && st.Mark != "" && w+method.StringWidth(mark) <= ctx.Width() {
		line = append(line, bloom.Auto(bloom.Text(mark).Style(st.MarkStyle).NoWrap()))
	}

	parts := make([]bloom.Child, 0, 3)
	if m.label != "" {
		parts = append(parts, bloom.Text(m.label).Style(labelStyle).Truncate())
	}
	parts = append(parts, bloom.Auto(bloom.Row(line...).Align(bloom.Center)))
	if m.ShowsErr() {
		parts = append(parts, bloom.Auto(bloom.Text(m.err.Error()).Style(st.Error)))
	}
	return bloom.Column(parts...)
}

// row returns the cells for a width of room, and w, how wide they are. If they
// don't fit, the gaps go first and then the separators. In less room than
// that, only the cells up to the current one that fit are shown.
func (m *PIN) row(st *PINStyles, room int, focused, invalid, shaking bool, method ansi.Method) (cells bloom.Child, w int) {
	caret := ansi.StringWidth(m.ed.Line(0)[:m.ed.Cursor().Col]) // counts them, since each grapheme is one cell wide
	current := min(caret, m.cells-1)

	each := max(st.Width, 1) + st.Field.GetHorizontalFrameSize()
	seps := 0
	if m.group > 0 && st.Separator != "" {
		seps = (m.cells - 1) / m.group
	}
	gap := max(st.Gap, 0)
	width := func() int {
		return m.cells*each + seps*method.StringWidth(st.Separator) + (m.cells-1+seps)*gap
	}
	if width() > room {
		gap = 0
	}
	if width() > room {
		seps = 0
	}
	first, last := 0, m.cells
	w = width()
	if w > room {
		n := max(room/each, 1)
		first = max(current-n+1, 0)
		last = min(first+n, m.cells)
		w = (last - first) * each
	}

	value := m.Value()
	if shaking && m.rejected != "" {
		value = m.rejected
	}
	parts := make([]bloom.Child, 0, m.cells+seps)
	for i := range last {
		var char string
		if value != "" {
			char, _ = ansi.FirstGraphemeCluster(value, ansi.GraphemeWidth)
			value = value[len(char):]
		}
		if i < first {
			continue
		}
		if seps > 0 && i > 0 && i%m.group == 0 {
			parts = append(parts, bloom.Auto(bloom.Text(st.Separator).Style(st.SeparatorStyle).NoWrap()))
		}
		// While the cells shake, none is current. They may show a code that was
		// turned away, which the caret isn't in.
		at := focused && !shaking && i == current
		parts = append(parts, bloom.Auto(m.cell(st, i, char, at, caret > i, invalid, method)))
	}
	return bloom.Row(parts...).Gap(gap).Align(bloom.Center), w
}

// cell returns cell i, which holds char, or nothing if char is "". With at,
// it's the current cell and has the cursor, which goes after the character if
// the caret is past the cell.
func (m *PIN) cell(st *PINStyles, i int, char string, at, past, invalid bool, method ansi.Method) bloom.Child {
	box, ink, _ := st.State(at, invalid, m.disabled)
	sty := ink
	switch {
	case char == "":
		char, sty = m.placeholder, style.Onto(st.Placeholder, ink)
	case m.mask:
		char = st.Mask
	}

	// Pad the character itself rather than the box, so that a cell marked by
	// an underline or reverse video is marked all the way across.
	w := max(st.Width, 1)
	char = fit.Clip(char, w, "", method)
	pad := w - method.StringWidth(char)
	text := bloom.Text(strings.Repeat(" ", pad/2) + char + strings.Repeat(" ", pad-pad/2)).Style(sty).NoWrap()
	if at {
		cur := st.Cursor
		cur.X, cur.Y = (w-1)/2, 0
		if past {
			cur.X = min(cur.X+1, w-1)
		}
		text = text.Cursor(&cur)
	}
	node := bloom.Box(box, text)
	if m.disabled {
		return node
	}
	return node.On(on.Click(func() tea.Cmd {
		// With the model's focus, the Root moves the focus on a click. Without
		// it, focus the input here.
		if m.focus == nil {
			m.focused = true
		}
		m.moveTo(i)
		return nil
	}))
}

// moveTo puts the caret in cell i, or in the first empty cell if that comes
// before it.
func (m *PIN) moveTo(i int) {
	m.ed.Move(textedit.LineStart, false)
	for range i {
		m.ed.Move(textedit.Right, false)
	}
}
