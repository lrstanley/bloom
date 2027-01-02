// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"math"
	"strconv"
	"strings"

	"bloomfx.dev/petals/internal/decimal"
	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Layout implements [bloom.Child]. It draws the symbols, the score and the
// count in a row. When there isn't enough room, the count is dropped first,
// and then the score.
//
// Layout doesn't change the rating. The handlers it makes do, when they run.
func (m *Rating) Layout(ctx bloom.Context) bloom.Child {
	m.method = ctx.WidthMethod()
	st := m.styles.Ref(ctx)
	focused := drawfocus.Visible(ctx, m.Focused(), m.focus)

	row := m.symbols(st, focused)
	symbols := bloom.Text(row).NoWrap().ID(m.id.Sub("symbols"))
	if m.changeable() {
		symbols = symbols.On(
			on.ClickAt(func(e on.Event) tea.Cmd { return m.onClick(st, e) }),
			on.Mouse(func(e on.Event) tea.Cmd { return m.onMove(st, e) }),
			on.Hover(func(over bool) tea.Cmd {
				if !over {
					m.hover = 0
				}
				return nil
			}),
		)
	}
	parts := []bloom.Child{bloom.Auto(symbols).Min(m.method.StringWidth(row))}
	add := func(s string, sty lipgloss.Style, w, priority int) {
		if m.disabled {
			sty = st.Disabled
		}
		w = max(w, m.method.StringWidth(s))
		parts = append(parts, bloom.Auto(bloom.Text(sty.Render(padTo(s, w, m.method))).NoWrap()).Min(w).Collapsible(priority))
	}
	if m.showValue {
		sty := st.Value
		if m.hover > 0 && m.hover != m.Value() {
			sty = st.Preview
		}
		add(m.text(m.shown()), sty, m.textWidth(), 2)
	}
	if m.count >= 0 {
		add("("+decimal.Group(strconv.Itoa(m.count), ",")+")", st.Count, 0, 1)
	}

	node := bloom.Row(parts...).Gap(st.Gap).ID(m.id)
	if m.changeable() {
		node = node.On(on.Scroll(m.onWheel))
		// With the model's focus, the Root moves the focus to this node when
		// the mouse button goes down on it, and gives it keys while it has the
		// focus. Without the model's focus, the node can't take focus, so it
		// would get keys wherever the focus is. It's given keys only while the
		// rating is focused.
		if m.focus != nil || m.focused {
			node = node.Keys(m.handlers()...)
		}
		if m.focus != nil {
			node = node.Focusable()
		}
	}
	// Rows and columns stretch their children across, so a row inside
	// a column keeps the rating at its own size both ways.
	return bloom.Column(bloom.Auto(bloom.Row(bloom.Auto(node))))
}

// shown returns the score that's drawn: the one under the pointer, or else
// the rating's own.
func (m *Rating) shown() float64 {
	if m.hover > 0 {
		return m.fit(m.hover) // Max or Half can change while the pointer rests
	}
	return m.Value()
}

// textWidth returns the width kept for the score, so that what's after it
// doesn't move as the score changes.
func (m *Rating) textWidth() int {
	if m.readOnly {
		return 0
	}
	w := 0
	for v := 0.0; v <= float64(m.most); v += m.step() {
		w = max(w, m.method.StringWidth(m.text(v)))
	}
	return w
}

// space returns how many cells there are between the symbols.
func (m *Rating) space(st *RatingStyles) int {
	if m.half && st.Glyphs.width(m.method) == 1 {
		return max(st.Space, 1)
	}
	return max(st.Space, 0)
}

// scoreAt returns the score that cell x of the symbols stands for. That's
// the symbol there, or the last one before it. With half steps, the first
// half of a wide symbol, or the space before a narrow one, is half of it.
func (m *Rating) scoreAt(st *RatingStyles, x int) float64 {
	w := st.Glyphs.width(m.method)
	stride := w + m.space(st)
	i, in := max(x, 0)/stride, max(x, 0)%stride
	v := float64(i + 1)
	if m.half {
		switch {
		case w > 1 && in < w/2:
			v -= 0.5
		case w == 1 && in >= w:
			v += 0.5
		}
	}
	return m.fit(v)
}

// halves returns how much of symbol i the score v covers: 0 for none of it,
// 1 for half, or 2 for all.
func halves(v float64, i int) int {
	return min(max(int(math.Round(v*2))-2*i, 0), 2)
}

// symbols draws the symbols. The keyboard's focus underlines them.
func (m *Rating) symbols(st *RatingStyles, focused bool) string {
	value, shown := m.Value(), m.shown()
	if st.Glyphs.Half == "" {
		value, shown = math.Round(value), math.Round(shown)
	}
	glyphs := [...]string{st.Glyphs.Empty, st.Glyphs.Half, st.Glyphs.Full}
	w := st.Glyphs.width(m.method)
	space := strings.Repeat(" ", m.space(st))

	var sb strings.Builder
	for i := range m.most {
		n := halves(shown, i)
		sty := st.Empty
		switch {
		case m.disabled:
			sty = st.Disabled
		case n > halves(value, i):
			sty = st.Preview
		case n > 0:
			sty = st.Full
		}
		if focused {
			sty = style.Focused(sty)
		}
		s := padTo(glyphs[n], w, m.method)
		if i < m.most-1 {
			s += space
		}
		sb.WriteString(sty.Render(s))
	}
	return sb.String()
}
