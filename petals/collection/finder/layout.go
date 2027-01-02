// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/decimal"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/safe"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// leastResults and leastPreview are how wide the results and the preview are at
	// least, for both to show.
	leastResults, leastPreview = 30, 24
	// leastText is how many cells of an item's text show at least, before its detail
	// makes room for it.
	leastText = 16
	// leastSide is how wide a row is at least, for details to show.
	leastSide = 24
)

// Measure implements [bloom.Measurer]. A finder is as wide as it can be. It's as tall as
// its results, or with [Model.Inline], as the most of them that it shows, and the lines
// around them.
func (m *Model) Measure(avail bloom.Size) bloom.Size {
	st := m.styles.Get()
	lines := m.rows.Len()
	if m.inline > 0 {
		lines = min(lines, m.inline)
		if m.PreviewShown() {
			lines = m.inline // so that the preview doesn't jump around
		}
	}
	h := m.tall(&st, max(lines, 1)) + st.Frame.GetVerticalFrameSize()
	if !m.detached {
		h++ // for the query
	}
	if m.err != nil {
		h++
	}
	if !edged(&st) {
		if m.title != "" {
			h++
		}
		if m.footer != nil {
			h++
		}
	}
	return bloom.Size{W: avail.W, H: min(h, avail.H)}
}

// tall returns how many lines n rows take.
func (m *Model) tall(st *Styles, n int) int { return n + max(st.Rows.Gap, 0)*max(n-1, 0) }

// edged reports whether the title and the footer go on the finder's border.
func edged(st *Styles) bool { return st.Frame.GetBorderTop() && st.Frame.GetBorderBottom() }

// Layout implements [bloom.Child].
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	m.drawn, m.frame, m.part, m.method = m.styles.In(ctx), ctx.Frame, nil, ctx.WidthMethod()
	st := &m.drawn
	hs := m.handlers() // first, as it brings the keys of the query up to date

	frame := st.Frame
	if drawfocus.Shown(ctx, m.Focused(), m.focus) {
		frame = st.FrameFocused
	}
	var body bloom.Child = bloom.LayoutFunc(m.results)
	if m.previewer != nil {
		body = m.split
	}
	edge := edged(st)
	if !edge && (m.title != "" || m.footer != nil) {
		parts := make([]bloom.Child, 0, 3)
		if m.title != "" {
			parts = append(parts, bloom.Fixed(1, bloom.Text(m.title).Style(st.Title).Truncate()))
		}
		parts = append(parts, bloom.Fill(body))
		if m.footer != nil {
			parts = append(parts, bloom.Fixed(1, m.footer).Collapsible(1))
		}
		body = bloom.Column(parts...)
	}

	node := bloom.Box(frame, body).ID(m.id)
	if edge {
		fill := lipgloss.NewStyle().Background(frame.GetBorderTopBackground())
		if m.title != "" {
			node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.title+" ").Style(style.Onto(st.Title, fill)).Truncate())
		}
		if s := m.markCount(); s != "" {
			node = node.Edge(bloom.Top, bloom.End, bloom.Text(" "+s+" ").Style(style.Onto(st.Marked, fill)).NoWrap())
		}
		if m.footer != nil {
			pad := bloom.Fixed(1, nil)
			node = node.Edge(bloom.Bottom, bloom.End, bloom.Row(pad, bloom.Auto(m.footer), pad))
		}
	}
	return m.node(node, hs)
}

// node adds what the finder's node needs, to take the focus and the keys.
func (m *Model) node(node bloom.BoxNode, hs []key.Handler) bloom.BoxNode {
	switch {
	case m.detached:
		return node
	case m.focus != nil:
		return node.Keys(hs...).Focusable()
	case m.focused:
		return node.Keys(hs...)
	}
	return node
}

// results returns the query and the results, which are all of the finder but for the
// preview.
func (m *Model) results(ctx bloom.Context) bloom.Child {
	st := &m.drawn
	var parts []bloom.Child
	if !m.detached {
		parts = append(parts, bloom.Fixed(1, m.queryRow()))
	}
	if m.err != nil {
		text := "Not everything could be read: " + safe.Reason(m.err)
		parts = append(parts, bloom.Fixed(1, m.padded(bloom.Text(text).Style(st.Failed).Truncate())))
	}
	parts = append(parts, bloom.Fill(m.list(ctx)))
	if m.reverse {
		slices.Reverse(parts)
	}
	return bloom.Column(parts...)
}

// padded returns c in line with the text of the rows.
func (m *Model) padded(c bloom.Child) bloom.Child {
	st := &m.drawn.Rows
	return bloom.Row(bloom.Fixed(m.method.StringWidth(st.Lead)+st.Pad, nil), bloom.Fill(c), bloom.Fixed(st.Pad, nil))
}

// list returns the rows with their scrollbar, or the text that says there are none. In
// reverse, they're at the bottom.
func (m *Model) list(ctx bloom.Context) bloom.Child {
	st := &m.drawn
	n := m.rows.Len()
	var body bloom.Child
	if n == 0 {
		if body = m.none(); !m.reverse {
			return body
		}
		return bloom.Column(bloom.Space(), bloom.Fixed(1, body))
	}
	body = bloom.Row(bloom.Fill(m.rows), bloom.Fixed(1, m.rows.Scrollbar(ctx)))
	if !m.reverse {
		return body
	}
	return bloom.LayoutFunc(func(in bloom.Context) bloom.Child {
		if lines := m.tall(st, n); lines < in.Height() {
			return bloom.Column(bloom.Space(), bloom.Fixed(lines, body))
		}
		return body
	})
}

// none returns the text that shows when there are no results.
func (m *Model) none() bloom.Child {
	text := m.empty
	switch {
	case m.Loading() && len(m.items) == 0:
		return nil // the spinner says enough
	case m.Loading():
		text = "No matches so far"
	case len(m.items) > 0:
		text = "No matches"
	}
	return m.padded(bloom.Text(text).Style(m.drawn.Empty).Truncate())
}

// markCount returns the text that says how many items are marked, or "" if none are.
func (m *Model) markCount() string {
	if len(m.marks) == 0 {
		return ""
	}
	return grouped(len(m.marks)) + " marked"
}

func grouped(n int) string { return decimal.Group(strconv.Itoa(n), ",") }

// queryRow returns the prompt, the query, and after it whether items are loading and how
// many match.
func (m *Model) queryRow() bloom.Child {
	st := &m.drawn
	count := grouped(len(m.items))
	if m.match != nil {
		count = grouped(m.rows.Len()) + "/" + count
	}
	parts := []bloom.Child{
		bloom.Fixed(m.method.StringWidth(st.Prompt)+1, bloom.Text(st.Prompt).Style(st.PromptStyle).NoWrap()),
		bloom.Fill(m.in).Min(8),
	}
	if m.Loading() {
		parts = append(parts, bloom.Auto(m.spinner).Collapsible(1), bloom.Fixed(1, nil).Collapsible(1))
	}
	if s := m.markCount(); s != "" && !edged(st) {
		parts = append(parts, fit.Sep(" "+s+" ", st.Marked, m.method).Collapsible(2))
	}
	return bloom.Row(append(parts, fit.Sep("  "+count+" ", st.Count, m.method).Collapsible(3))...)
}

// Row is a result as it's drawn. Its Index is that of the item, among all those of the finder.
type Row struct {
	collection.Row

	// Item is the program's item.
	Item Item
	// Text is the item's text with nothing in it that could change the terminal. Matches
	// says where the query matched it. Draw both with [collection.Highlight].
	Text string
	// Marked is set if the item is marked.
	Marked bool

	m *Model
}

// MarkHandlers returns the handlers for what a program draws as the item's mark. A click on it
// marks the item, or takes the mark off.
func (r Row) MarkHandlers() []on.Handler {
	return []on.Handler{
		on.Click(func() tea.Cmd { return r.m.clickMark(r.Key) }),
		on.DoubleClick(func() tea.Cmd { return nil }), // don't let the row pick
	}
}

// row returns the content of a row of the collection: what the program draws from the
// [Parts], or else the mark, and what the program or the finder draws after it.
func (m *Model) row(cr collection.Row) bloom.Child {
	cr.Index = m.shown.index(cr.Index)
	r := Row{Row: cr, Item: m.shown.items[cr.Index], m: m}
	r.Text = safe.Line(r.Item.Text)
	_, r.Marked = m.marks[r.Key]
	if m.match != nil {
		if _, pos, ok := m.match(r.Text, m.pos[:0]); ok {
			r.Matches, m.pos = slices.Clone(pos), pos
		}
	}
	if m.part != nil {
		return m.part(r)
	}
	var content bloom.Child
	if m.render != nil {
		content = m.render(r)
	} else {
		content = m.Content(r)
	}
	if !m.multiple {
		return content
	}

	st := &m.drawn
	var glyph string
	var gs lipgloss.Style
	if r.Marked {
		glyph, gs = st.Mark, st.MarkStyle
		if r.Cursor && r.Focused {
			gs = st.CursorMarkStyle
		}
	} else if r.Hovered {
		glyph, gs = st.Markable, st.MarkableStyle
		if r.Cursor && r.Focused {
			gs = r.Ink.Muted
		}
	}
	w := max(m.method.StringWidth(st.Mark), m.method.StringWidth(st.Markable)) + 1
	cell := bloom.Box(r.Fill, bloom.Text(glyph).Style(style.Onto(gs, r.Fill)).NoWrap()).On(r.MarkHandlers()...)
	return bloom.Row(bloom.Fixed(w, cell), bloom.Fill(content))
}

// Content returns what the finder draws in row r, as [Model.Render] gets it, without a
// Render function: the text of the item with the matched letters highlighted, and its
// detail or its score at the right edge. Use it to draw more around that, for example an
// icon before it:
//
//	m.finder.Render(func(r finder.Row) bloom.Child {
//		return bloom.Row(bloom.Fixed(2, icon(r.Item)), bloom.Fill(m.finder.Content(r)))
//	})
//
// If the text doesn't fit, the part that matched stays in sight, and the whole text is in
// a tooltip.
func (m *Model) Content(r Row) bloom.Child {
	detail := safe.Line(r.Item.Detail)
	if m.scores && m.match != nil {
		score, _, _ := m.match(r.Text, m.pos[:0])
		detail = strconv.Itoa(score)
	}
	base := r.TextStyle()
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w, side := ctx.Width(), 0
		if detail != "" {
			if side = m.method.StringWidth(detail) + 2; w < leastSide || w-side < leastText {
				side = 0
			}
		}
		text, pos := clip(r.Text, r.Matches, w-side, m.method)
		node := bloom.Text(collection.Highlight(text, pos, base, r.Ink.Match)).Style(base).NoWrap()
		if text != r.Text {
			node = node.Tooltip(r.Text)
		}
		if side == 0 {
			return node
		}
		return bloom.Row(bloom.Fill(node), bloom.Fixed(side, bloom.Text("  "+detail).Style(r.Ink.Muted).NoWrap()))
	})
}

// clip returns text cut to w cells, and where pos, the matches in it, are in that.
// It's cut at its end, and at its start too if the last match wouldn't show otherwise.
func clip(text string, pos []int, w int, method ansi.Method) (cut string, kept []int) {
	total := method.StringWidth(text)
	if w <= 0 || total <= w {
		return text, pos
	}
	const dots = "…"
	from, lead := 0, ""
	if len(pos) > 0 {
		last := pos[len(pos)-1]
		end := method.StringWidth(text[:last]) + 2 // the cell after the match, if it's wide
		if end > w-1 {
			// Show a little of what's after the match too.
			right, room := min(total, end+w/4), w-1
			if right < total {
				room-- // for the dots at its end
			}
			lead, from = dots, len(fit.Clip(text, max(right-room, 0), "", method))
		}
	}
	cut = fit.Clip(text[from:], w-method.StringWidth(lead), dots, method)
	until := len(text)
	if cut != text[from:] {
		until = from + len(strings.TrimSuffix(cut, dots))
	}
	kept = make([]int, 0, len(pos))
	for _, p := range pos {
		if p >= from && p < until {
			kept = append(kept, p-from+len(lead))
		}
	}
	return lead + cut, kept
}

// previewPane returns the preview, with its title above it.
func (m *Model) previewPane(bloom.Context) bloom.Child {
	st, p := &m.drawn, &m.pv
	if !p.ready && p.slow {
		return m.note("Reading…")
	}
	if p.of == "" {
		return nil
	}
	pad := bloom.Fixed(1, nil)
	title := []bloom.Child{pad, bloom.Auto(bloom.Text(p.got.Title).Style(st.PreviewTitle).Truncate())}
	if p.got.Detail != "" {
		title = append(title, fit.Sep("  "+p.got.Detail, st.PreviewDetail, m.method).Collapsible(1))
	}
	var body bloom.Child
	switch {
	case p.failed != "":
		body = m.note("Can't be previewed: " + p.failed)
	case p.got.Child != nil:
		body = p.got.Child
	case p.buf.Len() == 0 || p.buf.Len() == 1 && p.buf.Text(0) == "":
		body = m.note("Empty")
	default:
		body = m.text()
	}
	return bloom.Column(bloom.Fixed(1, bloom.Row(append(title, pad)...)), bloom.Fill(body))
}

// text returns the text of the preview, with its scrollbar.
func (m *Model) text() bloom.Child {
	st, p := &m.drawn, &m.pv
	view := bloom.Viewport(p.buf).ID(m.textID()).At(p.pos).Style(st.PreviewText).Selectable().
		OnScroll(func(pos bloom.ViewportPos) tea.Cmd { m.pv.pos = pos; return nil })
	if p.got.Numbers {
		view = view.LineNumbers(st.LineNumber)
	}
	bar := bloom.ScrollbarOf(m.textID()).Style(st.Rows.Scrollbar).HoverStyle(st.Rows.ScrollbarHover).
		OnScroll(func(at int) tea.Cmd {
			m.pv.pos = bloom.ViewportPos{Line: at, X: m.pv.pos.X}
			return nil
		})
	return bloom.Row(bloom.Fixed(1, nil), bloom.Fill(view), bloom.Fixed(1, bar))
}

// note returns text in the middle of the preview's pane.
func (m *Model) note(text string) bloom.Child {
	return bloom.Centered(bloom.Text(text).Style(m.drawn.Note.Align(lipgloss.Center)))
}
