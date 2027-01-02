// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package alert

import (
	"cmp"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/unfold"
	"charm.land/lipgloss/v2"
)

// Slot returns the alert for a column or a row with a gap. While the alert is
// hidden, there's no gap for it either:
//
//	bloom.Column(m.expired.Slot(), m.outage.Slot(), bloom.Fill(page)).Gap(1)
func (a *Alert) Slot() bloom.SlotNode {
	p := a.fold.At(a.styles.Get().Motion, a.now())
	return bloom.Auto(bloom.Present(p, a)) // which is absent once it has folded
}

// Layout implements [bloom.Child]. A [Line] is as wide as it needs, and any
// other alert is as wide as it's given. While the alert is hidden, it takes no
// room.
func (a *Alert) Layout(ctx bloom.Context) bloom.Child {
	st := a.styles.Ref(ctx)
	a.drawn = st
	a.frame = ctx.Frame
	p := a.fold.At(st.Motion, a.now())
	if !p.Visible() {
		return bloom.Column()
	}

	body := a.box(ctx, st, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		switch st.Look {
		case Banner:
			return a.banner(ctx, st)
		case Line:
			return a.line(ctx, st)
		case Titled:
			if a.titled(st) {
				return a.under(st, nil)
			}
		case Soft, Filled, Bar, Bordered:
		}
		return a.block(ctx, st)
	}))
	// The rest of the page glides as the alert unfolds.
	return bloom.Column(unfold.Layout(ctx, p, st.Motion, body))
}

// titled reports whether the title goes on the top line of the alert's box.
func (a *Alert) titled(st *Styles) bool {
	return st.Look == Titled && st.Box.GetBorderTopSize() > 0 &&
		a.title != "" && (a.text != "" || len(a.actions) > 0)
}

// box returns the alert's node, with content in its box.
func (a *Alert) box(ctx bloom.Context, st *Styles, content bloom.Child) bloom.Child {
	box, titled := st.Box, a.titled(st)
	if a.closes() && !titled {
		// The padding of the × is there to be clicked, and is at the edge.
		box = box.PaddingRight(max(box.GetPaddingRight()-st.Close.Idle.Face.GetPaddingRight(), 0))
	}
	node := bloom.Box(box, content).ID(a.id)
	if titled {
		// The × is placed first, so that a long title leaves it its room.
		if a.closes() {
			node = node.Edge(bloom.Top, bloom.End, a.closer.Label(st.CloseGlyph))
		}
		// The spaces are drawn, or the line would show through them.
		space := bloom.Fixed(1, bloom.Text(" "))
		parts, _ := a.lead(ctx, st)
		if len(parts) > 0 {
			parts[len(parts)-1] = space
		}
		parts = append(append([]bloom.Child{space}, parts...), bloom.Auto(bloom.Text(a.title).Style(st.Title).Truncate()), space)
		node = node.Edge(bloom.Top, bloom.Start, bloom.Row(parts...))
	}
	if a.Visible() {
		node = node.Keys(a.handlers()...)
	}
	return node
}

// lead returns the row's first parts, which are the glyph and a space, or none
// without a glyph.
func (a *Alert) lead(ctx bloom.Context, st *Styles) (parts []bloom.Child, width int) {
	return fit.Lead(cmp.Or(a.glyph, st.Glyph), st.Mark, ctx.WidthMethod())
}

// tail returns parts with the × after them, if the alert has one. It's opaque for
// the same reason as the buttons of actionRow, while it's hovered or pressed.
func (a *Alert) tail(ctx bloom.Context, st *Styles, parts []bloom.Child) []bloom.Child {
	if !a.closes() {
		return parts
	}
	x := a.closer.Label(st.CloseGlyph)
	// The column keeps the rows under the × from being opaque too.
	cell := bloom.Column(bloom.Fixed(1, bloom.Box(lipgloss.NewStyle(), x).Opaque()))
	return append(parts, bloom.Fixed(fit.Size(ctx.Theme(), 0, 1, x).W, cell))
}

// actionRow returns the buttons beside each other, or on more rows if they
// don't fit in one. They're opaque, because some stand out from a banner in
// reverse video only by not being reversed.
func (a *Alert) actionRow() bloom.Child {
	bs := make([]bloom.Child, len(a.actions))
	for i, b := range a.actions {
		bs[i] = bloom.Box(lipgloss.NewStyle(), b).Opaque()
	}
	return bloom.Wrap(bs...).Gap(1, 0)
}

// block lays the title, the text and the buttons under each other, in line
// beside the glyph.
func (a *Alert) block(ctx bloom.Context, st *Styles) bloom.Child {
	var rows []bloom.Child
	if a.title != "" {
		rows = append(rows, bloom.Auto(bloom.Text(a.title).Style(st.Title)))
	}
	parts, _ := a.lead(ctx, st)
	return bloom.Row(a.tail(ctx, st, append(parts, bloom.Fill(a.under(st, rows))))...)
}

// under returns rows with what goes under the title of a block after them: the
// text and the buttons.
func (a *Alert) under(st *Styles, rows []bloom.Child) bloom.Child {
	if a.text != "" {
		rows = append(rows, bloom.Auto(bloom.Text(a.text).Style(st.Text)))
	}
	if len(a.actions) > 0 {
		if len(rows) > 0 && st.Gap > 0 {
			rows = append(rows, bloom.Fixed(st.Gap, nil))
		}
		rows = append(rows, bloom.Auto(a.actionRow()))
	}
	return bloom.Column(rows...)
}

// message returns the title and the text on one line.
func (a *Alert) message(st *Styles) string {
	var sb strings.Builder
	sb.WriteString(st.Title.Render(a.title))
	if a.text != "" {
		if a.title != "" {
			sb.WriteString(st.SepStyle.Render(st.Sep))
		}
		sb.WriteString(st.Text.Render(a.text))
	}
	return sb.String()
}

// banner lays everything out in a row. If it doesn't fit, the buttons go under
// the message, and the message wraps.
func (a *Alert) banner(ctx bloom.Context, st *Styles) bloom.Child {
	parts, indent := a.lead(ctx, st)
	// The text's style also fills the row after the message, which a fill in
	// reverse video needs.
	message := a.message(st)
	parts = append(parts, bloom.Fill(bloom.Text(message).Style(st.Text)))
	if len(a.actions) == 0 {
		return bloom.Row(a.tail(ctx, st, parts)...)
	}
	actions := a.actionRow()
	end := a.tail(ctx, st, []bloom.Child{bloom.Fixed(1, nil), bloom.Auto(actions)})
	w, _ := canvas.Measure(message, ctx.WidthMethod())
	w += indent + st.Text.GetHorizontalFrameSize() + fit.Size(ctx.Theme(), 0, 0, bloom.Row(end...)).W
	if ctx.Width() <= 0 || w <= ctx.Width() {
		return bloom.Row(append(parts, end...)...)
	}
	return bloom.Column(
		bloom.Auto(bloom.Row(a.tail(ctx, st, parts)...)),
		bloom.Auto(bloom.Row(bloom.Fixed(indent, nil), bloom.Fill(actions))),
	)
}

// line lays everything out in one row, as wide as it needs (see [fit.Line]).
func (a *Alert) line(ctx bloom.Context, st *Styles) bloom.Child {
	parts, _ := a.lead(ctx, st)
	said := a.title != "" || a.text != ""
	var end []bloom.Child
	for i, b := range a.actions {
		if said || i > 0 {
			end = append(end, fit.Sep(st.Sep, st.SepStyle, ctx.WidthMethod()))
		}
		end = append(end, bloom.Fixed(fit.Size(ctx.Theme(), 0, 1, b).W, b))
	}
	return fit.Line{
		Lead: parts, End: a.tail(ctx, st, end),
		Title: a.title, Text: a.text, Sep: st.Sep,
		TitleStyle: st.Title, TextStyle: st.Text, SepStyle: st.SepStyle,
	}
}
