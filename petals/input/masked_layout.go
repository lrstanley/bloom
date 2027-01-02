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
)

// Layout implements [bloom.Child]. It lays out the field, the label before
// it or on its top edge, and the error under it once it shows.
//
// Layout doesn't change the input. Only the handlers it makes do, when they
// run. As in a [Text], the text is a viewport of one line with a caret. The
// segment that keys go to is marked in it while the input has focus.
func (m *Masked) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	shows := m.ShowsErr()
	box, ink, label := st.State(focused, shows, m.disabled)
	if shows && m.bad >= 0 {
		// Only the segment that's wrong is drawn as invalid, not all the text.
		_, ink, _ = st.State(focused, false, m.disabled)
	}
	// The value keeps room for all of it, with the caret, if the field has it.
	room, method := ctx.Width()-box.GetHorizontalFrameSize(), ctx.WidthMethod()
	if m.label != "" && box.GetBorderTopSize() == 0 {
		room -= method.StringWidth(m.label) + 1
	}
	d := lineDrawing{
		box: box, ink: ink, label: label, method: method,
		text: m.text(st, ink, focused), least: max(min(method.StringWidth(m.ed.Value())+1, room), 1),
		handlers: func() []key.Handler { return m.handlers(ctx.Frame) },
	}
	if !blank(m.values) {
		d.clear = func() tea.Cmd { return m.after(ctx.Frame, m.erase(0, len(m.values))) }
	}
	if m.stepper {
		d.stepper = m.stepButtons(ctx, st, ink)
	}
	if focused {
		d.mouse = append(d.mouse, on.Scroll(func(_, dy int) tea.Cmd {
			if dy == 0 || !m.steps() {
				return on.Pass
			}
			return m.after(ctx.Frame, m.step(-dy))
		}))
	}
	return m.draw(st, d)
}

// stepButtons returns the buttons that step the segment. They do nothing while
// it can't be stepped. A field that's too narrow for both has neither.
func (m *Masked) stepButtons(ctx bloom.Context, st *Styles, ink lipgloss.Style) bloom.Child {
	button := func(s string, by int) bloom.Child {
		t := bloom.Text(s).Style(style.Onto(st.StepButton, ink)).NoWrap()
		if !m.disabled && m.steps() {
			t = t.HoverStyle(style.Onto(st.StepButtonHover, ink)).On(on.Click(func() tea.Cmd {
				m.clicked()
				return m.after(ctx.Frame, m.step(by))
			}))
		}
		return bloom.Auto(t)
	}
	return bloom.Auto(bloom.Row(button(st.StepUp, 1), button(st.StepDown, -1))).
		Min(ctx.WidthMethod().StringWidth(st.StepUp + st.StepDown)).Collapsible(1)
}

// text returns the segments and the literal text in a viewport, scrolled
// sideways to keep the caret in sight.
func (m *Masked) text(st *Styles, ink lipgloss.Style, focused bool) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		vp := m.viewport(st.Cursor, ink, m.scrolled(ctx.Width(), ctx.WidthMethod()), focused, func() tea.Cmd {
			m.point(m.ed.Range())
			return nil
		})
		if m.disabled {
			return vp
		}
		return vp.Marks(m.marks(st, ink, focused))
	})
}

// marks returns the function that styles the segments, their empty slots and
// the literal text.
func (m *Masked) marks(st *Styles, ink lipgloss.Style, focused bool) func(int, string) []bloom.Mark {
	bad := -1
	if m.ShowsErr() {
		bad = m.bad
	}
	return func(_ int, text string) []bloom.Mark {
		out := make([]bloom.Mark, 0, 3*len(m.spans)+1)
		mark := func(start, end int, sty lipgloss.Style) {
			if start < end {
				out = append(out, bloom.Mark{Start: start, End: end, Style: style.Onto(sty, ink)})
			}
		}
		last := 0
		for i, s := range m.spans {
			mark(last, s.start, st.Literal)
			last = s.end
			switch active := focused && i == m.at; {
			case active && i == bad:
				mark(s.start, s.end, st.SegmentActiveInvalid)
			case active:
				mark(s.start, s.end, st.SegmentActive)
			case i == bad:
				mark(s.start, s.end, st.SegmentInvalid)
			default:
				mark(s.typed, s.end, st.Slot)
			}
		}
		mark(last, len(text), st.Literal)
		return out
	}
}
