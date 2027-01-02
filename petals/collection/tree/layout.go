// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tree

import (
	"strconv"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/shell"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Layout implements [bloom.Child]. In the tree's frame, it lays out the
// title and the count of selected items, the filter's line while it shows,
// the rows in sight, and the scrollbar. When there are no rows, text that
// says so goes in their place, with what to do about it.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	// The rows are drawn with the styles of this layout, which are built
	// once for it.
	m.drawn, m.method = m.styles.In(ctx), ctx.WidthMethod()
	st, k := m.drawn.shell(), m.keys.Get().shell()
	return m.sh.Layout(ctx, &st, &k, m.handlers(), shell.Around{})
}

// Scrollbar returns the tree's scrollbar, for placing somewhere other than
// where the tree puts it. For example, it can go on the edge of a box that
// the program draws around the tree. Use it with [Model.HideScrollbar]. ctx
// is the context of the layout the scrollbar is placed in.
//
// Dragging the scrollbar takes the cursor along, unless the tree is
// [Model.Free].
func (m *Model) Scrollbar(ctx bloom.Context) bloom.ScrollbarNode {
	return m.sh.Scrollbar(ctx, m.styles.Beside(ctx).Rows.Scrollbar)
}

// Row is a row of a tree as it's drawn, for [Model.Render]. It adds the
// tree's item to the collection's row. The collection's row has the row's
// position (Depth, and [collection.Row.Continues] for guides) and state, and
// whether it's a branch and expanded. It also has where the filter matched
// the text (Matches, for [collection.Highlight]), and the styles for the
// row's text (Ink).
type Row struct {
	collection.Row

	// Item is the row's item, from the tree's source.
	Item Item
	// Loading is set while a branch's children are being read. Failed is why
	// they couldn't be read, or empty.
	Loading bool
	Failed  string
}

// content returns the content of the collection's row cr, drawn by the
// program's Render function if it's set, and otherwise by the tree.
func (m *Model) content(cr collection.Row) bloom.Child {
	r := Row{Row: cr, Item: item(cr.Source, cr.Index), Loading: m.Loading(cr.Key), Failed: m.Failed(cr.Key)}
	if m.render != nil {
		return m.render(r)
	}
	return m.Content(r)
}

// Content returns the content that the tree draws in row r without
// [Model.Render]. From left to right, that is:
//
//   - the item's icon
//   - its text, with the matched letters highlighted
//   - its detail, or in place of it, why the item is disabled, that its
//     children are loading, or why they couldn't be read
//   - how many items are marked inside it, if it's a collapsed branch
//   - its hint, at the right edge
//
// Use it in [Model.Render] to draw the tree's content with more around it.
func (m *Model) Content(r Row) bloom.Child {
	it := r.Item
	st := &m.drawn
	base := r.TextStyle()
	switch {
	case r.Failed != "" && !it.Disabled:
		base = style.Onto(st.Failed, fillOf(r.Row))
	case r.Ancestor && !it.Disabled && !it.Danger:
		base = r.Ink.Muted
	}
	if r.Branch && st.BoldBranches {
		base = base.Bold(true)
	}

	line := make([]bloom.Child, 0, 6)
	if it.Icon != "" {
		is := st.Icon
		if r.Cursor && r.Focused {
			is = st.CursorIcon
		}
		ic := lipgloss.NewStyle()
		switch {
		case reversed(r.Row):
			// In reverse video, a glyph's own color would fill its cell.
			ic = r.Ink.Text.Bold(true)
		case is != nil:
			ic = is(it.Tone)
		}
		g := it.Icon + " "
		line = append(line, bloom.Fixed(m.method.StringWidth(g), bloom.Text(g).Style(style.Onto(ic, fillOf(r.Row))).NoWrap()))
	}
	// The text keeps at least 12 cells, or its full width if that's less,
	// while the other parts give way.
	text := bloom.Text(collection.Highlight(it.Text, r.Matches, base, r.Ink.Match)).Style(base).Truncate()
	line = append(line, bloom.Auto(text).Min(min(m.method.StringWidth(it.Text), 12)))

	detail, ds := it.Detail, r.Ink.Muted
	switch {
	case it.Disabled:
		ds = r.Ink.Disabled
		if it.Reason != "" {
			detail = st.Rows.Locked + it.Reason
		}
	case r.Loading:
		detail = "loading…"
	case r.Failed != "":
		detail = r.Failed
		if b := m.keys.Get().Retry; b.Enabled() && r.Cursor {
			detail += "  " + b.HelpKey() + " retry"
		}
	}
	if detail != "" {
		line = append(line, bloom.Auto(bloom.Text("  "+detail).Style(ds).Truncate()))
	}
	if r.Inside > 0 && r.Branch && !r.Expanded {
		mk := "  " + strconv.Itoa(r.Inside) + " marked"
		line = append(line, bloom.Fixed(m.method.StringWidth(mk), bloom.Text(mk).Style(style.Onto(st.Marked, fillOf(r.Row))).NoWrap()))
	}
	line = append(line, bloom.Space())
	if it.Hint != "" {
		h := "  " + it.Hint
		line = append(line, bloom.Fixed(m.method.StringWidth(h), bloom.Text(h).Style(r.Ink.Muted).NoWrap()))
	}
	return bloom.Row(line...)
}

// reversed reports whether row r is drawn in reverse video, as the cursor's
// row can be with 16 colors. A glyph's own color would then fill its cell,
// so glyphs are drawn in the row's text style instead, and stand out by
// weight.
func reversed(r collection.Row) bool { return r.Cursor && r.Ink.Text.GetReverse() }
