// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/shell"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Layout implements [bloom.Child]. In the frame, it lays out the title and the
// count of selected items, the filter's line while it shows, the cards in
// sight, and the scrollbar. When there are no cards, text that says so goes in
// their place, with what to do about it.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	// The cards are drawn with the styles of this layout, which are built once
	// for it.
	m.drawn, m.method = m.styles.In(ctx), ctx.WidthMethod()
	m.grid()
	rows := m.drawn.rows()
	st, k := m.drawn.shell(&rows), m.keys.Get().shell()
	return m.sh.Layout(ctx, &st, &k, m.handlers(), shell.Around{})
}

// Card is a card as it's drawn, for [Model.Render]. It adds the item to the
// collection's row, which has the card's position and state. The row also has
// where the filter matched the title (Matches, for [collection.Highlight]), and
// the styles for the card's text (Ink) and its fill (Fill).
type Card struct {
	collection.Row

	// Item is the card's item, from the source.
	Item Item
}

// card returns the card for the collection's row r.
func (m *Model) card(r collection.Row) bloom.Child {
	st := &m.drawn
	c := Card{Row: r, Item: m.src.Item(r.Index)}
	box, ink := st.Card, st.Text
	switch {
	case c.Cursor && c.Focused:
		box, ink = st.Cursor, st.CursorText
	case c.Cursor:
		box = st.CursorBlurred
	case c.Hovered && !c.Item.Disabled:
		box = st.Hover
	case c.Selected:
		box = st.Marked
	}
	// Only the fill goes under the text, without the box's border.
	c.Fill = lipgloss.NewStyle().Background(box.GetBackground()).Reverse(box.GetReverse())
	c.Ink = ink.Onto(c.Fill)

	var content bloom.Child
	if m.render != nil {
		content = m.render(c)
	} else {
		content = m.Content(c)
	}
	if len(m.actions) > 0 && !st.TitleOnly {
		content = bloom.Column(bloom.Auto(content), bloom.Space(), bloom.Fixed(1, m.hints(&c)))
	}
	node := bloom.Box(box, content)
	if glyph, cs := m.check(&c); glyph != "" && box.GetBorderTop() {
		edge := lipgloss.NewStyle().Background(box.GetBorderTopBackground())
		node = node.Edge(bloom.Top, bloom.End, bloom.Text(glyph).Style(style.Onto(cs, edge)).NoWrap())
	}
	return node
}

// check returns the glyph that shows whether c is selected, and its style. It's
// empty for a card that shows none.
func (m *Model) check(c *Card) (string, lipgloss.Style) {
	st := &m.drawn
	switch m.sh.Selection() {
	case SelectMultiple:
		if c.Selected {
			return st.Check, st.CheckStyle
		}
		if !c.Item.Disabled {
			return st.Uncheck, st.UncheckStyle
		}
	case SelectSingle:
		if c.Selected {
			return st.Chosen, st.CheckStyle
		}
	case SelectNone:
	}
	return "", lipgloss.Style{}
}

// Content returns what's in card c without [Model.Render]. That is the item's
// title with the matched letters highlighted, its meta or the reason it's
// disabled, and its badges.
//
// Use it in [Model.Render] to draw the default content with more around it, for
// example a chart under it.
func (m *Model) Content(c Card) bloom.Child {
	it, st := &c.Item, &m.drawn
	base := c.TextStyle()
	title := bloom.Text(collection.Highlight(it.Title, c.Matches, base, c.Ink.Match)).Style(base).Truncate()
	if st.TitleOnly {
		if it.Disabled && it.Reason != "" {
			// There's no line for the reason, so it's the title's tooltip.
			lock := bloom.Text(st.Locked).Style(c.Ink.Disabled).NoWrap()
			return bloom.Row(bloom.Auto(lock), bloom.Fill(title)).Tooltip(it.Title + ": " + it.Reason)
		}
		if len(it.Badges) == 0 {
			return title
		}
		// The title keeps at least 12 cells, or its full width if that's less,
		// while the badges give way.
		least := min(m.method.StringWidth(it.Title), 12)
		return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			badges, w := m.badges(&c, ctx.Width()-least-1)
			return bloom.Row(bloom.Fill(title), bloom.Fixed(w, badges)).Gap(min(w, 1))
		})
	}

	meta, ms := it.Meta, c.Ink.Muted
	if it.Disabled && it.Reason != "" {
		meta, ms = st.Locked+it.Reason, c.Ink.Disabled
	}
	lines := make([]bloom.Child, 0, 3)
	lines = append(lines, bloom.Fixed(1, title))
	if meta != "" {
		lines = append(lines, bloom.Auto(fit.Lines(meta, ms, m.metaLines)))
	}
	if len(it.Badges) > 0 {
		lines = append(lines, bloom.Fixed(1, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			badges, _ := m.badges(&c, ctx.Width())
			return badges
		})))
	}
	return bloom.Column(lines...)
}

// badges returns the badges of c that fit in w cells, and how wide they are.
// The first is cut if it doesn't fit alone.
func (m *Model) badges(c *Card, w int) (line bloom.Child, width int) {
	if w <= 0 {
		return nil, 0
	}
	in := m.drawn.Badge
	if c.Cursor && c.Focused {
		in = m.drawn.CursorBadge
	}
	var b strings.Builder
	used := 0
	for i, badge := range c.Item.Badges {
		bs := c.Ink.Muted
		switch {
		case c.Item.Disabled:
			bs = c.Ink.Disabled
		case in != nil:
			bs = style.Onto(in(badge.Tone), c.Fill)
		}
		text := badge.Text
		if i == 0 {
			text = fit.Clip(text, w, "…", m.method)
		} else {
			text = "  " + text
		}
		wide := m.method.StringWidth(text)
		if used+wide > w {
			break
		}
		used += wide
		b.WriteString(bs.Render(text))
	}
	return bloom.Text(b.String()).NoWrap(), used
}

// hints returns the actions of c, which run when they're clicked. Under the
// cursor they have their keys. Elsewhere, only the labels show, under the
// pointer, because the keys act on the card under the cursor.
func (m *Model) hints(c *Card) bloom.Child {
	keyed := c.Cursor && c.Focused
	if !keyed && !c.Hovered || c.Item.Disabled || m.sh.Filtering() {
		return nil
	}
	e, at := m.event(c.Key, c.Index), c.At
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		st := &m.drawn
		left := ctx.Width()
		var cells []bloom.Child
		add := func(b key.Binding, run func() tea.Cmd) bool {
			if !keyed {
				b = key.Binding{Label: b.Label}
			}
			hint := st.Actions.Hint(b, feedback.Allowed, "")
			w := m.method.StringWidth(hint.String())
			if len(cells) > 0 {
				w += st.ActionGap
			}
			if left -= w; left < 0 {
				return false
			}
			cells = append(cells, bloom.Auto(hint.HoverStyle(st.ActionHover).On(on.Click(func() tea.Cmd {
				return m.act(e.Key, at, run)
			}))))
			return true
		}
		if b := m.sh.RowKeys().Activate; b.Enabled() && !add(b, m.rows.Activate) {
			return nil
		}
		for i := range m.actions {
			a := &m.actions[i]
			if a.on(e) && !add(a.Key, func() tea.Cmd { return m.run(a) }) {
				break
			}
		}
		return bloom.Row(cells...).Gap(st.ActionGap)
	})
}

// act moves the cursor to the item with key k, which was on row at when it was
// drawn, and then runs run, which acts on the item under the cursor. If another
// item is there now, or what runs as the cursor moves takes it elsewhere, it
// does nothing more.
func (m *Model) act(k string, at int, run func() tea.Cmd) tea.Cmd {
	if at >= m.rows.Len() || m.rows.Row(at).Key != k {
		return nil
	}
	moved := m.rows.MoveTo(at, 1)
	if e, ok := m.current(); !ok || e.Key != k {
		return moved
	}
	return tea.Batch(moved, run())
}
