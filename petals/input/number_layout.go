// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"image/color"
	"math"
	"strings"

	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// trackGap is how many cells are between the field and the track.
const trackGap = 2

// numberParts says which parts of a [Number] fit, how wide its number is, and
// how much room is left.
type numberParts struct {
	value, left            int
	buttons, suffix, track bool
	method                 ansi.Method // how the terminal measures text
}

// Layout implements [bloom.Child]. It lays out the field with the number and
// its buttons, the label before it or on its top edge, and the error under it
// once it shows.
//
// Layout doesn't change the input. Only the handlers it makes do, when they
// run.
func (m *Number) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	invalid := m.ShowsErr()
	box, ink, labelStyle := st.State(focused, invalid, m.disabled)
	edged := box.GetBorderTopSize() > 0

	room, method := ctx.Width(), ctx.WidthMethod()
	if m.label != "" && !edged {
		room -= method.StringWidth(m.label) + 1
	}
	least := 0 // the least width inside the frame, for a label on the top edge
	if m.label != "" && edged {
		least = method.StringWidth(m.label) + 4 // with a space and a bit of the edge on either side
		if st.Stepper == Stacked {
			least += method.StringWidth(st.More)
		}
	}
	shown := m.shown()
	p := m.fits(st, box, least, method.StringWidth(shown), room, method)

	parts := make([]bloom.Child, 0, 6)
	add := func(c bloom.Child) { parts = append(parts, bloom.Auto(c)) }
	if p.buttons && st.Stepper != Stacked && st.Less != "" {
		add(m.button(st, ink, -1))
	}
	// Beside stacked buttons there's a second row, which the number's own
	// style must not reach.
	add(bloom.Column(bloom.Auto(m.number(st, ink, shown, p, focused))))
	if p.suffix && st.Hint != "" {
		add(bloom.Text(st.Hint).Style(style.Onto(st.HintStyle, ink)).NoWrap())
	}
	if p.buttons && st.Stepper != Stacked && st.More != "" {
		add(m.button(st, ink, 1))
	}

	// Stacked buttons go on the borders above and below the number, or in rows
	// of their own where there's none.
	var stack []bloom.Child
	var edges []func(bloom.BoxNode) bloom.BoxNode
	if p.buttons && st.Stepper == Stacked {
		put := func(dir float64, s string, side bloom.Direction, lined bool, bg color.Color) {
			if !lined {
				stack = append(stack, m.button(st, ink, dir))
				return
			}
			at := -method.StringWidth(s) - box.GetBorderRightSize()
			b := m.button(st, lipgloss.NewStyle().Background(bg), dir)
			edges = append(edges, func(n bloom.BoxNode) bloom.BoxNode { return n.EdgeAt(side, at, b) })
		}
		put(1, st.More, bloom.Top, edged, box.GetBorderTopBackground())
		put(-1, st.Less, bloom.Bottom, box.GetBorderBottomSize() > 0, box.GetBorderBottomBackground())
	}
	if len(stack) > 0 {
		add(bloom.Column(stack...))
	}

	field := bloom.Box(box, bloom.Row(parts...))
	for _, edge := range edges {
		field = edge(field)
	}
	field = m.edgeLabel(field, box, labelStyle)
	if p.track {
		field = bloom.Box(lipgloss.NewStyle(), bloom.Row(bloom.Auto(field), bloom.Auto(m.trackNode(st))).
			Gap(trackGap).Align(bloom.Center))
	}
	if !m.disabled {
		field = field.On(on.Scroll(m.onWheel))
	}
	field = m.keyed(field.ID(m.id), func() []key.Handler { return m.handlers(ctx.Frame, st.Stepper == Arrows) })

	line := []bloom.Child{bloom.Auto(field)}
	if mark := " " + st.Mark; invalid && st.Mark != "" && method.StringWidth(mark) <= p.left {
		line = append(line, bloom.Auto(bloom.Text(mark).Style(st.MarkStyle).NoWrap()))
	}
	rows := []bloom.Child{bloom.Auto(bloom.Row(line...).Align(bloom.Center))}
	return m.around(rows, box, labelStyle, st.Error)
}

// shown returns the number's text as it's drawn: what's typed during an edit,
// and otherwise the value with its separators.
func (m *Number) shown() string {
	if m.drafting() {
		return m.ed.Value()
	}
	return m.grouped(m.text(m.Value()))
}

// fits returns which parts fit in room, for a field with frame box. The
// inside of the frame gets at least least cells, if there's room. What's shown
// of the number is shown cells wide.
func (m *Number) fits(st *NumberStyles, box lipgloss.Style, least, shown, room int, method ansi.Method) numberParts {
	p := numberParts{value: m.width, buttons: true, suffix: true, method: method}
	bounded := m.lo > -maxWhole && m.hi < maxWhole && m.lo < m.hi
	switch {
	case p.value > 0:
	case bounded:
		low, high := m.grouped(m.text(m.fit(m.lo))), m.grouped(m.text(m.fit(m.hi)))
		p.value = max(shown, method.StringWidth(low), method.StringWidth(high))
	default:
		p.value = max(shown, st.MinWidth)
	}
	p.track = m.track > 0 && bounded

	buttons := method.StringWidth(st.Less) + method.StringWidth(st.More)
	if st.Stepper == Stacked {
		buttons = max(method.StringWidth(st.Less), method.StringWidth(st.More))
		if box.GetBorderTopSize() > 0 && box.GetBorderBottomSize() > 0 {
			buttons = 0 // they're on the borders
		}
	}
	inside := func() int {
		w := st.Indent + p.value + 1 // one more, for the caret past the number
		if p.suffix {
			if m.suffix != "" {
				w += method.StringWidth(m.suffix) + 1
			}
			w += method.StringWidth(st.Hint)
		}
		if p.buttons {
			w += buttons
		}
		return w
	}
	free := func() int {
		w := room - box.GetHorizontalFrameSize() - inside()
		if p.track {
			w -= trackGap + m.track
		}
		return w
	}
	for _, part := range []*bool{&p.track, &p.suffix, &p.buttons} {
		if free() < 0 {
			*part = false
		}
	}
	switch n := free(); {
	case n < 0:
		p.value = max(p.value+n, 1)
	case m.width == 0:
		p.value += max(min(n, least-inside()), 0)
	}
	p.left = max(free(), 0)
	return p
}

// number returns the number, the suffix after it, and the space around them.
// During an edit the number is a viewport with a caret. Otherwise a drag
// across it steps the number, and a click on it starts an edit.
func (m *Number) number(st *NumberStyles, ink lipgloss.Style, shown string, p numberParts, focused bool) bloom.Child {
	text := func(s string, sty lipgloss.Style) bloom.Child {
		return bloom.Auto(bloom.Text(s).Style(style.Onto(sty, ink)).NoWrap())
	}
	blank := func(n int) bloom.Child { return text(strings.Repeat(" ", n), lipgloss.NewStyle()) }

	// The suffix stays next to the number, so the room that's left over goes
	// around the two of them.
	free := max(p.value-p.method.StringWidth(shown), 0)
	before := int(float64(free) * min(max(float64(st.Align), 0), 1))
	w, lead, tail := p.value-free, st.Indent+before, free-before

	parts := []bloom.Child{blank(lead)}
	drafting := m.drafting()
	if drafting {
		parts = append(parts, bloom.Fixed(w+1, m.viewport(st.Cursor, ink, m.scrolled(w+1, p.method), focused, nil)))
	} else {
		sty := st.Value
		if focused {
			sty = st.ValueFocused
		}
		cut := fit.Clip(shown, w, "…", p.method)
		parts = append(parts, text(cut, sty), blank(w-p.method.StringWidth(cut)+1))
	}
	if p.suffix && m.suffix != "" {
		parts = append(parts, text(m.suffix, st.Suffix))
		tail++
	}
	parts = append(parts, blank(tail))

	node := bloom.Row(parts...).ID(m.id.Sub("value"))
	switch {
	case m.disabled:
		return node.On(ignored)
	case drafting:
		return node
	}
	return node.On(on.Drag(m.scrub), on.ClickAt(func(e on.Event) tea.Cmd { m.edit(e.X-lead, p.method); return nil }))
}

// ignored is the handler of the parts of a disabled number. Pressing them does
// nothing, to the nodes around the number either.
var ignored = on.Drag(func(on.Event) tea.Cmd { return nil })

// button returns the button that steps in direction dir, drawn on fill.
func (m *Number) button(st *NumberStyles, fill lipgloss.Style, dir float64) bloom.Child {
	s, name := st.More, "more"
	if dir < 0 {
		s, name = st.Less, "less"
	}
	node := bloom.Text(s).NoWrap().ID(m.id.Sub(name))
	if m.disabled {
		return node.On(ignored).Style(style.Onto(st.ButtonDisabled, fill))
	}
	node = node.On(on.Drag(m.press(dir)))
	switch {
	case m.stuck(dir):
		return node.Style(style.Onto(st.ButtonDisabled, fill))
	case m.hold*dir > 0 && !m.holdOff:
		return node.Style(style.Onto(st.ButtonActive, fill))
	}
	return node.Style(style.Onto(st.Button, fill)).HoverStyle(style.Onto(st.ButtonHover, fill))
}

// trackNode returns the track, with its knob where the number is between the
// bounds.
func (m *Number) trackNode(st *NumberStyles) bloom.Child {
	done, rest, knob := st.TrackDoneStyle, st.TrackRestStyle, st.KnobStyle
	if m.disabled {
		done, rest, knob = st.LabelDisabled, st.LabelDisabled, st.LabelDisabled
	}
	at := int(math.Round((m.Value() - m.lo) / (m.hi - m.lo) * float64(m.track-1)))
	node := bloom.Text(done.Render(strings.Repeat(st.TrackDone, at)) + knob.Render(st.Knob) +
		rest.Render(strings.Repeat(st.TrackRest, m.track-1-at))).NoWrap().ID(m.id.Sub("track"))
	if m.disabled {
		return node.On(ignored)
	}
	return node.On(on.Drag(m.slide))
}
