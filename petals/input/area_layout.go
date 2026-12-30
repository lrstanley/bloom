// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"strconv"
	"strings"

	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Layout implements [bloom.Child]. It lays out the field, the label and
// counter on the field's top edge or around it, the scrollbars, and the
// error under the field once it shows. The field is as tall as its text,
// within the numbers of rows set by [Area.Rows], or as tall as the room it's
// given if that's less.
//
// Layout doesn't change the area. Only the handlers it makes do, when they
// run. The text is a viewport with a caret. Bloom draws the viewport's
// selection, scrolls it with the wheel, copies from it, and sets the caret
// and the selection from the mouse.
func (m *Area) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.In(ctx)
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	box, ink, labelStyle := st.State(focused, m.ShowsErr(), m.disabled)
	edged := box.GetBorderTopSize() > 0

	// If the area has less room than its smallest number of rows, reduce that
	// number, down to one row. On a short screen, the area then shrinks and
	// scrolls with its frame whole, instead of being cut off.
	least := m.minRows
	if room := ctx.Height(); room > 0 {
		chrome := box.GetVerticalFrameSize()
		if m.label != "" && !edged {
			chrome++
		}
		if m.ShowsErr() || m.counter && !edged {
			chrome++
		}
		least = min(least, max(room-chrome, 1))
	}
	text := bloom.Column(bloom.Fill(m.text(&st, ink, focused)).Min(least).Max(m.maxRows))
	bars := st.Scrollbar
	if !style.HasColor(bars.ThumbStyle.GetForeground()) {
		bars.ThumbStyle = bars.ThumbStyle.Foreground(box.GetBorderTopForeground())
	}
	bar := bloom.ScrollbarOf(m.TextID()).Style(bars).HoverStyle(st.ScrollbarHover)
	var inner bloom.Child = text
	if !m.noScrollbars && box.GetBorderRightSize() == 0 {
		// Without a right border, the scrollbar takes the last column. If the
		// field has padding there, it replaces one cell of the padding.
		box = box.PaddingRight(max(box.GetPaddingRight()-1, 0))
		inner = bloom.Row(bloom.Fill(text), bloom.Fixed(1, bar))
	}
	field := m.keyed(bloom.Box(box, inner).ID(m.id), func() []key.Handler {
		return m.handlers(ctx.Frame)
	})
	if !m.noScrollbars && box.GetBorderRightSize() > 0 {
		field = field.Edge(bloom.Right, bloom.Stretch, bar)
	}
	if !m.noScrollbars && m.wrap == bloom.WrapNone {
		field = field.Edge(bloom.Bottom, bloom.Stretch, bloom.ScrollbarOf(m.TextID()).Horizontal().
			Style(bars).HoverStyle(st.ScrollbarHover))
	}

	// The counter and the error's mark go at the end of the top edge, or
	// otherwise under the field.
	type end struct {
		s   string
		sty lipgloss.Style
	}
	ends := make([]end, 0, 2)
	if m.counter {
		s, cs := m.count(&st)
		ends = append(ends, end{s, cs})
	}
	if m.ShowsErr() && st.Mark != "" {
		ends = append(ends, end{st.Mark, st.MarkStyle})
	}
	if edged {
		edge := lipgloss.NewStyle().Background(box.GetBorderTopBackground())
		if m.label != "" {
			field = field.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.label+" ").Style(style.Onto(labelStyle, edge)).Truncate())
		}
		for i := range ends {
			e := &ends[i]
			field = field.Edge(bloom.Top, bloom.End, bloom.Text(" "+e.s+" ").Style(style.Onto(e.sty, edge)).NoWrap())
		}
		ends = ends[:0]
	}

	// The field is as tall as its text, however much room it's given. Without a
	// largest number of rows, it's as tall as the room.
	slot := bloom.Auto(field)
	if m.maxRows == 0 {
		slot = bloom.Fill(field)
	}
	parts := make([]bloom.Child, 0, 3)
	if m.label != "" && !edged {
		parts = append(parts, bloom.Text(m.label).Style(labelStyle).Truncate())
	}
	parts = append(parts, slot)
	if m.ShowsErr() || len(ends) > 0 {
		var under bloom.Child = bloom.Space()
		if m.ShowsErr() {
			under = bloom.Fill(bloom.Text(m.err.Error()).Style(st.Error))
		}
		row := []bloom.Child{under}
		for i := range ends {
			row = append(row, bloom.Auto(bloom.Text(ends[i].s).Style(ends[i].sty).NoWrap()))
		}
		parts = append(parts, bloom.Row(row...).Gap(1))
	}
	return bloom.Column(parts...)
}

// text returns the value in a viewport with its gutters, scrolled to where
// the user left it. While the value is empty, the placeholder is drawn over
// it.
func (m *Area) text(st *Styles, ink lipgloss.Style, focused bool) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		chip := st.Chip
		if m.disabled {
			chip = st.ChipDisabled
		}
		vp := bloom.Viewport(m.ed.Buffer()).ID(m.TextID()).At(m.pos).Wrap(m.wrap).Style(ink).WheelStep(m.wheel).
			Marks(m.ed.ChipMarks(chip)).
			SelectionText(m.ed.CopyText).
			OnScroll(func(p bloom.ViewportPos) tea.Cmd { m.pos = p; return nil })
		gutter := 0
		if m.numbers {
			w := len(strconv.Itoa(m.ed.Len())) + 1
			vp = vp.Gutter(w, m.lineNumber(st, ink, w, focused))
			gutter += w
		}
		if m.prompt != nil {
			prompt, fn := style.Onto(st.Prompt, ink), m.prompt
			vp = vp.Gutter(m.promptWidth, func(row bloom.GutterRow) string {
				s := fn(row)
				if s == "" {
					return ""
				}
				return prompt.Render(s)
			})
			gutter += m.promptWidth
		}
		cur := st.Cursor
		if !m.disabled {
			vp = vp.Caret(m.ed.Caret()).OnCaret(func(sel bloom.Range) tea.Cmd {
				// The mouse moved the caret. SetRange makes up and down keep to the
				// caret's new column, and moves the caret out of a chip. With the
				// model's focus, the Root moves the focus on a click. Without it,
				// focus the area here.
				m.ed.SetRange(sel)
				if m.focus == nil {
					m.focused = true
				}
				return nil
			})
			if focused {
				vp = vp.Cursor(&cur)
			}
		}

		w := ctx.Width() - gutter
		if m.placeholder == "" || !m.ed.Empty() || w <= 0 {
			return vp
		}
		// A layer covers what's under it and doesn't take on the field's
		// background, so give the placeholder the field's background. It also
		// covers the caret, which is on the layer's first cell, so draw the cursor
		// on the placeholder.
		node := bloom.Text(m.placeholder).Style(style.Onto(st.Placeholder, ink))
		if focused {
			c := cur
			c.X, c.Y = 0, 0
			node = node.Cursor(&c)
		}
		return bloom.Overlay(vp, bloom.Layer(node).Anchor(bloom.Start, bloom.Start).Offset(gutter, 0).
			Max(w, max(ctx.Height(), 1)))
	})
}

// lineNumber returns the function that draws the line numbers, in a gutter w
// cells wide. While focused, the number of the caret's line stands out.
func (m *Area) lineNumber(st *Styles, ink lipgloss.Style, w int, focused bool) func(bloom.GutterRow) string {
	number, current := style.Onto(st.LineNumber, ink), style.Onto(st.LineNumberCurrent, ink)
	caret := -1
	if focused {
		caret = m.ed.Cursor().Line
	}
	return func(row bloom.GutterRow) string {
		if row.Line < 0 || row.Continued {
			return ""
		}
		n := strconv.Itoa(row.Line + 1)
		s := strings.Repeat(" ", max(w-1-len(n), 0)) + n + " "
		if row.Line == caret {
			return current.Render(s)
		}
		return number.Render(s)
	}
}
