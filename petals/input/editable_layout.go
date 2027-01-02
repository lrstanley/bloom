// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// asideGap is how many cells are between the text and what's beside it, such
// as an error.
const asideGap = 2

// Layout implements [bloom.Child]. It lays out the text, or the field while
// it's edited, with the label before it. After it goes the error, the keys that
// save and cancel, or how saving goes. An error that doesn't fit there goes
// under it.
//
// Layout doesn't change the editable. Only the handlers it makes do, when they
// run.
func (m *Editable) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	box, ink, label := st.State(focused, m.ShowsErr(), m.disabled)
	// The first row of a frame is above the text, so what's beside the text goes
	// as far down.
	beside := func(c bloom.Child) bloom.Child {
		top := box.GetBorderTopSize() + box.GetPaddingTop()
		return bloom.Box(lipgloss.NewStyle().PaddingTop(top), c)
	}

	room, method := ctx.Width(), ctx.WidthMethod()
	if m.label != "" {
		room -= method.StringWidth(m.label) + 1
	}
	var main bloom.SlotNode
	var width int
	if m.open {
		width = min(m.fieldWidth(box, method), max(room, 1))
		main = bloom.Fixed(width, m.editor(st, box, ink, focused, method))
	} else {
		var view bloom.Child
		var least int
		view, width, least = m.view(ctx, st, drawfocus.Visible(ctx, m.Focused(), m.focus))
		main = bloom.Auto(view).Min(least)
	}

	var under bloom.Child
	parts := []bloom.Child{main}
	if m.ShowsErr() {
		text := st.Error.Render(m.err.Error())
		if st.Mark != "" {
			text = st.MarkStyle.Render(st.Mark) + " " + text
		}
		err := bloom.Text(text)
		if w := method.StringWidth(text); width+asideGap+w <= room {
			parts = append(parts, bloom.Fixed(w, beside(err)))
		} else {
			under = err
		}
	}
	if m.open && focused && st.AcceptHint {
		parts = append(parts, m.hints(st, beside, method)...)
	}
	if s, w := m.progress(st, method); s != nil {
		parts = append(parts, bloom.Auto(beside(s)).Min(w).Collapsible(1))
	}

	var row bloom.Child = bloom.Row(parts...).Gap(asideGap)
	if m.open {
		// The keys that save and cancel are inside the node. A click on one would
		// otherwise move the focus to a node around the editable, which ends the
		// edit before the click does.
		row = bloom.Row(bloom.Auto(m.node(ctx, bloom.Box(lipgloss.NewStyle(), row))))
	}
	rows := []bloom.Child{bloom.Auto(row)}
	if under != nil {
		rows = append(rows, bloom.Auto(under))
	}
	out := bloom.Column(rows...)
	if m.label == "" {
		return out
	}
	name := bloom.Text(m.label).Style(label).NoWrap()
	return bloom.Row(bloom.Auto(beside(name)), bloom.Fill(out)).Gap(1)
}

// fieldWidth returns how wide the field in the frame box is, if there's room
// for it. It grows with the text, and has a cell after it for the caret.
func (m *Editable) fieldWidth(box lipgloss.Style, method ansi.Method) int {
	return max(m.width, method.StringWidth(m.ed.Line(0))+1) + m.sidesWidth(method) + box.GetHorizontalFrameSize()
}

// sidesWidth returns the width of the prefix and the suffix, with the spaces
// between them and the text.
func (m *Editable) sidesWidth(method ansi.Method) int {
	w := 0
	for _, s := range []string{m.prefix, m.suffix} {
		if s != "" {
			w += method.StringWidth(s) + 1
		}
	}
	return w
}

// sides puts the prefix and the suffix on either side of the text. Both are
// drawn onto ink.
func (m *Editable) sides(st *EditableStyles, ink lipgloss.Style, text bloom.SlotNode, method ansi.Method) []bloom.Child {
	side := func(s string, sty lipgloss.Style, priority int) bloom.Child {
		return bloom.Auto(bloom.Text(s).Style(style.Onto(sty, ink)).NoWrap()).
			Min(method.StringWidth(s)).Collapsible(priority)
	}
	var parts []bloom.Child
	if m.prefix != "" {
		parts = append(parts, side(m.prefix+" ", st.Prefix, 3))
	}
	parts = append(parts, text)
	if m.suffix != "" {
		parts = append(parts, side(" "+m.suffix, st.Suffix, 2))
	}
	return parts
}

// view returns the text while it isn't edited, its width, and the least width
// that it should be cut to.
func (m *Editable) view(ctx bloom.Context, st *EditableStyles, focused bool) (view bloom.Child, width, least int) {
	box, method := st.View, ctx.WidthMethod()
	switch {
	case m.disabled:
		box = st.ViewDisabled
	case m.hovered && !m.saving:
		box = st.ViewHover
	}
	ink := inkOf(box)
	text, sty := m.text, ink
	if text == "" {
		if text = m.placeholder; text == "" {
			text = st.Empty
		}
		sty = style.Onto(st.Placeholder, ink)
	}
	// The focus, and the hover without colors, can be shown by an underline. That
	// one is solid, whatever Value has.
	solid := focused || ink.GetUnderline()
	if !m.disabled && !m.saving {
		sty = style.Onto(st.Value, sty)
	}
	if focused {
		sty = style.Focused(sty)
	}
	if u := sty.GetUnderlineStyle(); solid && sty.GetUnderline() {
		sty = sty.Underline(true)
	} else if u > lipgloss.UnderlineSingle {
		// Lip Gloss would draw a solid line under the spaces.
		text = new(ansi.Style).UnderlineStyle(u).Styled(text)
		sty = sty.Underline(false)
	}
	width = method.StringWidth(text)
	frame := m.sidesWidth(method) + box.GetHorizontalFrameSize()
	least = min(width, minText)
	parts := m.sides(st, ink, bloom.Auto(bloom.Text(text).Style(sty).Truncate()).Min(least), method)
	width, least = width+frame, least+frame
	// The pencil's room is kept while it's hidden, so that nothing moves when it
	// shows. How saving goes takes its place.
	if status, _ := m.progress(st, method); status == nil && !m.disabled && !m.ShowsErr() && st.Pencil != "" {
		s := " " + st.Pencil
		w := method.StringWidth(s)
		width += w
		var pencil bloom.Child
		if st.Cue == Pencil || m.hovered || focused {
			pencil = bloom.Text(s).Style(style.Onto(st.PencilStyle, ink)).NoWrap().On(on.Click(m.Edit))
		}
		parts = append(parts, bloom.Fixed(w, pencil).Collapsible(1))
	}
	node := m.node(ctx, bloom.Box(box, bloom.Row(parts...)))
	if !m.disabled {
		node = node.On(on.DoubleClick(m.Edit))
	}
	return node, width, least
}

// editor returns the field that the text is edited in.
func (m *Editable) editor(st *EditableStyles, box, ink lipgloss.Style, focused bool, method ansi.Method) bloom.Child {
	text := bloom.Fill(m.oneLine(&st.Styles, ink, focused, "", nil)).Min(minText)
	return bloom.Box(box, bloom.Row(m.sides(st, ink, text, method)...))
}

// node gives box the ID, the keys and the mouse handlers of the editable. It's
// the text at rest, and the field with what's beside it during an edit.
func (m *Editable) node(ctx bloom.Context, box bloom.BoxNode) bloom.BoxNode {
	node := m.keyed(box.ID(m.id), func() []key.Handler { return m.handlers(ctx.Frame) })
	if m.disabled {
		return node
	}
	node = node.On(on.Hover(func(over bool) tea.Cmd { m.hovered = over; return nil }))
	if m.focus == nil {
		node = node.On(on.Click(func() tea.Cmd { m.clicked(); return nil }))
	}
	return node
}

// hints returns the keys that save and cancel, which can be clicked too.
func (m *Editable) hints(st *EditableStyles, beside func(bloom.Child) bloom.Child, method ansi.Method) []bloom.Child {
	km := m.km()
	hint := func(b key.Binding, glyph string, sty lipgloss.Style, priority int, fn func() tea.Cmd) bloom.Child {
		s := sty.Render(glyph)
		if b.Enabled() {
			s = st.Hint.Binding(b) + " " + s
		}
		return bloom.Auto(beside(bloom.Text(s).NoWrap().On(on.Click(fn)))).
			Min(method.StringWidth(s)).Collapsible(priority)
	}
	return []bloom.Child{
		hint(km.Submit, st.Save, st.SaveStyle, 2, m.Submit),
		hint(km.Cancel, st.Cancel, st.CancelStyle, 1, m.Cancel),
	}
}

// progress returns how saving goes and its width, or nil if there's nothing to
// say.
func (m *Editable) progress(st *EditableStyles, method ansi.Method) (status bloom.Child, width int) {
	switch {
	case m.saving && m.spinner.Elapsed() < savingAfter:
		return m.spinner, 0 // draws nothing yet, but asks for the frame that will
	case m.saving:
		text := bloom.Text(st.Saving).Style(st.Spinner.Label).NoWrap()
		return bloom.Row(bloom.Auto(m.spinner), bloom.Auto(text)).Gap(1),
			spinWidth(st.Spinner.Spin, method) + 1 + method.StringWidth(st.Saving)
	case !m.open && m.now().Before(m.savedUntil):
		return bloom.Text(st.Saved).Style(st.SavedStyle).NoWrap(), method.StringWidth(st.Saved)
	}
	return nil, 0
}

// spinWidth returns the width of the widest frame of sp, as [feedback.Spin.Width] does for
// [ansi.GraphemeWidth].
func spinWidth(sp feedback.Spin, method ansi.Method) int {
	widest := 0
	for _, frame := range sp.Frames {
		w := 0
		for i := range frame {
			w += method.StringWidth(frame[i].Glyph)
		}
		widest = max(widest, w)
	}
	return widest
}
