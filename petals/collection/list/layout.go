// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package list

import (
	"strings"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/shell"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. In the list's frame, it lays out the
// title and the count of selected items, the filter's line while it shows,
// the rows in sight, and the scrollbar. When there are no rows, text that
// says so goes in their place, with what to do about it.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	// The rows are drawn with the styles of this layout, which are built
	// once for it.
	m.drawn = m.styles.In(ctx)
	st, k := m.drawn.shell(), m.keys.Get().shell()
	return m.sh.Layout(ctx, &st, &k, m.handlers(), shell.Around{})
}

// Row is a row of a list as it's drawn, for [Model.Render]. It adds the
// list's item to the collection's row. The collection's row has the row's
// position and state. It also has where the filter matched the title
// (Matches, for [collection.Highlight]), and the styles for the row's text
// (Ink).
type Row struct {
	collection.Row

	// Item is the row's item, from the list's source.
	Item Item
}

// content returns the content of the collection's row cr, drawn by the
// program's Render function if it's set, and otherwise by the list.
func (m *Model) content(cr collection.Row) bloom.Child {
	r := Row{Row: cr, Item: m.src.Item(cr.Index)}
	if m.render != nil {
		return m.render(r)
	}
	return m.Content(r)
}

// Content returns the content that the list draws in row r without
// [Model.Render]. That is the item's title with the matched letters
// highlighted, its badge, its detail or the reason it's disabled, and its
// hint at the right edge. The detail goes beside the title or under it (see
// [Model.DetailLines]).
//
// Use it in [Model.Render] to draw the list's content with more around it,
// for example an icon before it.
func (m *Model) Content(r Row) bloom.Child {
	it := r.Item
	st := &m.drawn
	base := r.TextStyle()
	title := bloom.Text(collection.Highlight(it.Title, r.Matches, base, r.Ink.Match)).Style(base).Truncate()

	detail, ds := it.Detail, r.Ink.Muted
	if it.Disabled {
		ds = r.Ink.Disabled
		if it.Reason != "" {
			detail = st.Rows.Locked + it.Reason
		}
	}

	// The title keeps at least 12 cells, or its full width if that's less,
	// while the other parts give way.
	line := make([]bloom.Child, 0, 5)
	line = append(line, bloom.Auto(title).Min(min(ansi.StringWidth(it.Title), 12)))
	if it.Badge != "" {
		bs := st.Badge
		if r.Cursor && r.Focused {
			bs = st.CursorBadge
		}
		badge := lipgloss.NewStyle()
		if bs != nil {
			badge = bs(it.Tone)
		}
		// Draw the badge on the row's fill, which the row's text styles
		// carry.
		fill := lipgloss.NewStyle().Background(r.Ink.Text.GetBackground()).Reverse(r.Ink.Text.GetReverse())
		b := " " + it.Badge
		line = append(line, bloom.Fixed(ansi.StringWidth(b), bloom.Text(b).Style(style.Onto(badge, fill))))
	}
	if detail != "" && m.detailLines == 0 {
		line = append(line, bloom.Auto(bloom.Text("  "+detail).Style(ds).Truncate()))
	}
	line = append(line, bloom.Space())
	if it.Hint != "" {
		h := "  " + it.Hint
		line = append(line, bloom.Fixed(ansi.StringWidth(h), bloom.Text(h).Style(ds)))
	}
	row := bloom.Row(line...)
	if m.detailLines == 0 || detail == "" {
		return row
	}
	return bloom.Column(bloom.Fixed(1, row), bloom.Auto(m.under(detail, ds)))
}

// under returns text for the lines under a row's title, in ts. It is wrapped
// at words to at most [Model.DetailLines] lines. If it doesn't fit, the last
// line is cut with "…", and the whole text shows as its tooltip.
func (m *Model) under(text string, ts lipgloss.Style) bloom.Child {
	n := m.detailLines
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w := max(ctx.Width(), 1)
		lines := strings.Split(ansi.Wrap(text, w, ""), "\n")
		if len(lines) <= n {
			return bloom.Text(strings.Join(lines, "\n")).Style(ts).NoWrap()
		}
		lines[n-1] = ansi.Truncate(strings.Join(lines[n-1:], " "), w, "…")
		return bloom.Text(strings.Join(lines[:n], "\n")).Style(ts).NoWrap().Tooltip(text)
	})
}
