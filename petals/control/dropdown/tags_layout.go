// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. It draws the field, with the tags and the text
// input flowing over as many lines as they need. The label goes on the top border
// or before the field, and the error, or why a tag wasn't added, under it. The
// menu floats from the field while it's open.
//
// Layout doesn't change the tags. The handlers it makes do, when they run.
func (m *Tags) Layout(ctx bloom.Context) bloom.Child {
	m.drawn = m.styles.In(ctx)
	st, c := &m.drawn, m.combo
	c.method = ctx.WidthMethod()
	invalid := m.ShowsErr()
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	box, ink, labelStyle := st.Input.State(focused, invalid, m.IsDisabled())
	// The error is about the tags, so what's typed after them isn't in its color.
	_, valid, _ := st.Input.State(focused, false, m.IsDisabled())
	ink = ink.Foreground(valid.GetForeground())
	edged := box.GetBorderTopSize() > 0

	// The combo's parts are drawn here, as the menu goes with the whole field.
	// Its input has no frame of its own.
	c.drawn = st.ComboStyles
	in := &c.drawn.Input
	in.Field, in.Focused, in.Invalid, in.InvalidFocused, in.Disabled = ink, ink, ink, ink, ink
	c.in.Intercept(m.handlers()...)
	c.ghost()

	parts := []bloom.Child{bloom.Fill(m.flow(ink))}
	beside := func(s string, sty lipgloss.Style, priority int) {
		s = " " + s
		parts = append(parts, bloom.Auto(bloom.Text(s).Style(style.Onto(sty, ink)).NoWrap()).
			Min(c.method.StringWidth(s)).Collapsible(priority))
	}
	count, countStyle := m.count(st)
	if m.counter && !edged {
		beside(count, countStyle, 1)
	}
	if invalid && st.Input.Mark != "" {
		beside(st.Input.Mark, st.Input.MarkStyle, 2)
	}

	field := bloom.Box(box, bloom.Row(parts...)).ID(m.fieldID())
	if !m.IsDisabled() {
		field = field.On(on.Click(m.press))
	}
	edge := lipgloss.NewStyle().Background(box.GetBorderTopBackground())
	if edged && m.label != "" {
		field = field.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.label+" ").Style(style.Onto(labelStyle, edge)).Truncate())
	}
	if edged && m.counter {
		field = field.Edge(bloom.Top, bloom.End, bloom.Text(" "+count+" ").Style(style.Onto(countStyle, edge)).NoWrap())
	}

	rows := []bloom.Child{bloom.Auto(c.menu.Attach(field, comboBody[string]{c}))}
	switch {
	case m.notice != "":
		s := strings.TrimSpace(st.NoticeMark + " " + m.notice)
		rows = append(rows, bloom.Auto(bloom.Text(s).Style(st.Notice)))
	case invalid:
		rows = append(rows, bloom.Auto(bloom.Text(m.Err().Error()).Style(st.Input.Error)))
	}
	out := bloom.Column(rows...)
	if m.label == "" || edged {
		return out
	}
	return bloom.Row(bloom.Auto(bloom.Text(m.label).Style(labelStyle).NoWrap()), bloom.Fill(out)).Gap(1)
}

// press focuses the field and opens the menu.
func (m *Tags) press() tea.Cmd {
	m.sel = -1
	return tea.Batch(m.Focus(), m.combo.Open())
}

// count returns the counter's text and style.
func (m *Tags) count(st *TagsStyles) (string, lipgloss.Style) {
	s := strconv.Itoa(len(m.tags))
	if m.max == 0 {
		return s, st.Input.Counter
	}
	s += "/" + strconv.Itoa(m.max)
	if m.full() {
		return s + " max", st.Input.CounterFull
	}
	return s, st.Input.Counter
}

// face returns the styles that t is drawn in now.
func (m *Tags) face(t *tag) *feedback.TagStyles {
	st := &m.drawn
	selected := m.sel >= 0 && m.tags[m.sel] == t
	switch {
	case m.IsDisabled():
		return &st.TagDisabled
	case t.err != nil && selected:
		return &st.TagInvalidSelected
	case t.err != nil:
		return &st.TagInvalid
	case selected:
		return &st.TagSelected
	}
	return &st.Tag
}

// tagWidth returns how wide a tag with text s is in st.
func tagWidth(s string, st *feedback.TagStyles, method ansi.Method) int {
	b := &st.Idle
	return method.StringWidth(b.Open+s+st.Mark+b.Close) + st.Gap + b.Face.GetHorizontalPadding()
}

// flow returns the tags and the input on as many lines as they need. The input
// gets the rest of its line, or while a tag is edited between others, only the
// room that its text needs.
func (m *Tags) flow(ink lipgloss.Style) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		room, method := ctx.Width(), ctx.WidthMethod()
		if room <= 0 { // drawn at its natural size
			room = math.MaxInt
		}
		gap := m.drawn.Gap
		var lines, line []bloom.Child
		used := 0
		put := func(c bloom.Child, w int, fill bool) {
			w = min(w, room)
			if len(line) > 0 && used+gap+w > room {
				lines = append(lines, bloom.Fixed(1, bloom.Row(line...)))
				line, used = nil, 0
			}
			if len(line) > 0 && gap > 0 {
				line = append(line, bloom.Fixed(gap, bloom.Text(strings.Repeat(" ", gap)).Style(ink).NoWrap()))
				used += gap
			}
			used += w
			if fill {
				line = append(line, bloom.Fill(c).Min(w))
			} else {
				line = append(line, bloom.Fixed(w, c))
			}
		}
		text := method.StringWidth(m.Text()) + 1 // one more for the caret
		for i, t := range m.tags {
			if i == m.at {
				put(m.input(ink), text, false)
			}
			put(m.chip(t), tagWidth(t.text, m.face(t), method), false)
		}
		if m.at >= len(m.tags) {
			put(m.input(ink), text, true)
		}
		return bloom.Column(append(lines, bloom.Fixed(1, bloom.Row(line...)))...)
	})
}

// chip returns the node of t. A click selects it, and a double click edits it.
func (m *Tags) chip(t *tag) bloom.Child {
	// The ID is the tag's own, so that the second of two quick clicks that remove
	// tags isn't a double click on the one after. The box is opaque, because in
	// a field in reverse video, the selected tag is the only one reversed.
	node := bloom.Box(lipgloss.NewStyle(), t.chip).Opaque().ID(t.chip.ID().Sub("box"))
	if t.err != nil {
		node = node.Tooltip(t.err.Error()).NoTooltip()
	}
	if m.IsDisabled() {
		return node
	}
	return node.On(
		on.Click(func() tea.Cmd {
			cmd := tea.Batch(m.Focus(), m.combo.menu.Close())
			if m.Text() != "" || m.editing != "" {
				cmd = tea.Batch(cmd, m.commit())
			}
			if m.Text() == "" {
				m.sel = slices.Index(m.tags, t)
			}
			return cmd
		}),
		on.DoubleClick(func() tea.Cmd { return m.edit(t) }),
	)
}

// input returns the text input. Pressing the mouse button on it opens the menu.
func (m *Tags) input(ink lipgloss.Style) bloom.Child {
	c := m.combo
	node := bloom.Box(lipgloss.NewStyle(), c.in).On(on.Down(func() tea.Cmd {
		if m.IsDisabled() {
			return nil
		}
		return m.press()
	}))
	if m.sel < 0 {
		return node
	}
	// Keys go to the selected tag, so hide the cursor by covering its cell.
	return bloom.Overlay(node, bloom.Layer(bloom.Text(" ").Style(ink)).Anchor(bloom.Start, bloom.Start).Inert())
}
