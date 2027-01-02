// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/redraw"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// unlimited is the room of a list without a limit to it, as when a [bloom.Scroll]
	// measures what's in it.
	unlimited = 1 << 15

	gap        = 2  // between the columns
	naturalBar = 24 // the length of a bar with room to spare
	wideBar    = 16 // the length that a bar keeps while the labels are cut
	leastBar   = 4
	goodLabel  = 10 // before the ranks go
	leastLabel = 6  // before the bars go, and then the values
)

// drawn is what the rows of a frame are drawn with.
type drawn struct {
	styles Styles
	dims   dims
	t      float64 // how far the glide is
	sides  sides   // at that time
	marks  int     // how wide the marks of the tones are, with a space
}

// dims is how wide the columns of a row are. Those with 0 are left out.
type dims struct {
	look                    Look
	rank, label, bar, value int
}

// lines returns how many lines an item takes.
func (d *dims) lines() int {
	if d.look == Thin && d.bar > 0 {
		return 2
	}
	return 1
}

// Layout implements [bloom.Child].
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	m.frame = ctx.Frame
	if method := ctx.WidthMethod(); method != m.method {
		m.method = method
		m.size()
	}
	m.drawn.styles = m.styles.In(ctx)
	st := &m.drawn.styles
	m.drawn.t = redraw.Progress(st.Glide, m.since, m.now())
	m.drawn.sides = m.wasSides.at(m.sides, m.drawn.t)
	m.drawn.marks = 0
	for t, used := range m.tones {
		if mark := st.bar(style.Tone(t)).Mark; used && mark != "" { //nolint:gosec // few of them
			m.drawn.marks = max(m.drawn.marks, m.method.StringWidth(mark)+1)
		}
	}
	if !m.placed && !drawfocus.Shown(ctx, m.Focused(), m.focus) {
		st.Rows.CursorBlurred, st.Rows.CursorBlurredHover = st.Rows.Item, st.Rows.Hover
		st.Rows.Lead = strings.Repeat(" ", m.method.StringWidth(st.Rows.Lead))
		st.Rows.LeadTail = st.Rows.Lead
	}

	frame, w := m.method.StringWidth(st.Rows.Lead)+2*st.Rows.Pad, ctx.Width()
	free := w >= unlimited
	if free {
		w = frame + m.natural(st.Look)
	}
	m.drawn.dims = m.fit(st.Look, w-frame)
	if n := (rows{m}).Len(); n > 0 {
		h := m.shown()*m.drawn.dims.lines() + n - m.shown() + (n-1)*st.Rows.Gap
		over := h > ctx.Height()
		m.rows.HideScrollbar(!over)
		if over {
			m.drawn.dims = m.fit(st.Look, w-frame-1)
		}
	}

	var body bloom.Child = m.rows
	if free {
		body = bloom.Row(bloom.Fixed(w, body))
	}
	// This node is around the rows, so that the pointer is over it while it's over any of
	// them. By its ID, it's still the same one if it moves.
	node := bloom.Box(lipgloss.NewStyle(), body).ID(m.ID().Sub("hold")).On(on.Hover(m.hover))
	if m.Focused() {
		node = node.Keys(m.expander())
	}
	return node
}

// natural returns how wide the rows are with room to spare.
func (m *Model) natural(look Look) int {
	label := m.labels + gap + naturalBar
	switch look {
	case Inside:
		label = max(m.labels+2, naturalBar)
	case Thin:
		label = max(m.labels, naturalBar)
	case Columns:
	}
	return m.rankWidth() + label + gap + m.drawn.marks + m.values
}

// rankWidth returns how wide the ranks are, with the gap after them.
func (m *Model) rankWidth() int {
	if m.unranked {
		return 0
	}
	n := 1
	for i := m.shown(); i >= 10; i /= 10 {
		n++
	}
	return n + gap
}

// fit works out the columns that fit in w. With little room, the ranks go first, and then
// the bars. The label is the last.
func (m *Model) fit(look Look, w int) dims {
	d := dims{look: look, rank: m.rankWidth(), value: m.drawn.marks + m.values}
	d.split(w, m.labels)
	if d.rank > 0 && d.label < min(m.labels, goodLabel) {
		d.rank = 0
		d.split(w, m.labels)
	}
	if d.label >= min(m.labels, leastLabel) {
		return d
	}
	d.bar, d.label = 0, w-d.value-gap
	if d.label < min(m.labels, leastLabel) {
		d.value, d.label = 0, w
	}
	d.label = max(d.label, 0)
	return d
}

// split gives what the ranks and the values leave of w to the labels and the bars.
func (d *dims) split(w, labels int) {
	rest := w - d.rank - d.value - gap
	switch d.look {
	case Inside:
		d.label, d.bar = rest-1, rest
	case Thin:
		d.label, d.bar = rest, w-d.rank
	case Columns:
		keep := max(min((rest-gap)/2, wideBar), leastBar)
		d.label = min(labels, rest-gap-keep)
		d.bar = rest - gap - d.label
	}
}

// row draws a row, inside its lead and its padding.
func (m *Model) row(r collection.Row) bloom.Child {
	st, d := &m.drawn.styles, &m.drawn.dims
	if r.Index >= m.shown() {
		more := st.More
		if r.Cursor && r.Focused {
			more = st.MoreCursor
		}
		return bloom.Text(r.Item.Text).Style(more.Inherit(r.Fill)).Truncate()
	}
	e := &m.entries[r.Index]
	bar := st.bar(e.Tone)
	if e.Tone == style.Neutral && e.Value < 0 && m.below != style.Neutral {
		bar = st.bar(m.below)
		bar.Mark = "" // the value has a sign
	}

	var b strings.Builder
	label := fit.Clip(e.label, d.label, "…", m.method)
	if d.rank > 0 {
		b.WriteString(r.Ink.Muted.Render(right(strconv.Itoa(r.Index+1), d.rank-gap, m.method) + spaces(gap)))
	}
	long, parts := e.length(m.drawn.t), eighths
	if d.look == Thin {
		parts = 1
	}
	from, to := m.drawn.sides.span(long, d.bar, parts)
	switch {
	case d.look == Inside && d.bar > 0:
		bar.inside(&b, label, d.bar, from, to, &r, m.method)
	case d.look == Columns && d.bar > 0:
		b.WriteString(r.Ink.Text.Render(left(label, d.label, m.method) + spaces(gap)))
		bar.beside(&b, d.bar, from, to, r.Fill)
	default:
		b.WriteString(r.Ink.Text.Render(left(label, d.label, m.method)))
	}
	if d.value > 0 {
		value := e.value
		if bar.Mark != "" {
			value = bar.Mark + " " + value
		}
		b.WriteString(st.Value.Inherit(r.Ink.Text).Render(spaces(gap) + right(value, d.value, m.method)))
	}
	if d.lines() == 2 {
		b.WriteString("\n" + r.Ink.Muted.Render(spaces(d.rank)))
		bar.thin(&b, st, d.bar, from, to, r.Fill)
	}

	text := bloom.Text(b.String()).NoWrap()
	switch {
	case d.value == 0 && d.label > 0:
		return text.Tooltip(e.label + "  " + e.value)
	case label != e.label:
		return text.Tooltip(e.label)
	}
	return text
}

// eighths is how many parts of a cell a bar can end at.
const eighths = 8

// beside draws a bar from one eighth to another in w cells.
func (b *Bar) beside(out *strings.Builder, w, from, to int, fill lipgloss.Style) {
	look := b.on(fill)
	first, last := (from+eighths-1)/eighths, to/eighths // which it fills
	before := first
	if part := from % eighths; part > 0 {
		// No glyphs fill a cell from the right, so this one fills what the bar doesn't.
		before--
		out.WriteString(look.Render(spaces(before)))
		out.WriteString(look.Reverse(!look.GetReverse()).Render(feedback.BlockBar.Partial[part-1]))
		before = 0
	}
	blocks := spaces(before) + strings.Repeat(feedback.BlockBar.Full, last-first)
	if part := to % eighths; part > 0 {
		blocks += feedback.BlockBar.Partial[part-1]
		last++
	}
	out.WriteString(look.Render(blocks + spaces(w-last)))
}

// inside draws the bar from one eighth to another in w cells, with the label on it.
func (b *Bar) inside(out *strings.Builder, label string, w, from, to int, r *collection.Row, method ansi.Method) {
	over, edge := b.over(r.Cursor && r.Focused, r.Fill)
	text := left(" "+label, w, method)
	// cut returns what's before the end of the bar that's at an eighth, and how many more
	// eighths there are in the next cell. Where there's a letter, the bar ends beside that.
	cut := func(at int) (before string, part int) {
		before, part = fit.Clip(text, at/eighths, "", method), at%eighths
		if part > 0 && !strings.HasPrefix(text[len(before):], " ") {
			if part >= eighths/2 {
				before = fit.Clip(text, at/eighths+1, "", method)
			}
			part = 0
		}
		return before, part
	}
	ground := r.Ink.Text
	write := func(st lipgloss.Style, from, to int) {
		if from < to {
			out.WriteString(st.Render(text[from:to]))
		}
	}
	before, off := cut(from)
	upTo, part := cut(to)
	start, end := len(before), len(upTo)
	write(ground, 0, start)
	if off > 0 {
		out.WriteString(edge.Reverse(!edge.GetReverse()).Render(feedback.BlockBar.Partial[off-1]))
		start++ // which is a space
	}
	write(over, start, end)
	if part > 0 {
		out.WriteString(edge.Render(feedback.BlockBar.Partial[part-1]))
		end++
	}
	write(ground, end, len(text))
}

// thin draws a thin bar from one cell to another in w cells, on the rest of its track.
func (b *Bar) thin(out *strings.Builder, st *Styles, w, from, to int, fill lipgloss.Style) {
	const glyph = "▔"
	track := ink(st.Track.GetForeground(), fill)
	rest := func(n int) string {
		if style.HasColor(st.Track.GetForeground()) {
			return track.Render(strings.Repeat(glyph, n))
		}
		return track.Render(spaces(n))
	}
	if from > 0 {
		out.WriteString(rest(from))
	}
	out.WriteString(b.on(fill).Render(strings.Repeat(glyph, to-from)))
	out.WriteString(rest(w - to))
}

func spaces(n int) string { return strings.Repeat(" ", max(n, 0)) }

// left and right return s in w cells, at either end of them.
func left(s string, w int, method ansi.Method) string { return s + spaces(w-method.StringWidth(s)) }

func right(s string, w int, method ansi.Method) string {
	return spaces(w-method.StringWidth(s)) + s
}
