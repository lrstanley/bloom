// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package alert

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Slot returns the alert for a column or a row with a gap. While the alert is
// hidden, there's no gap for it either:
//
//	bloom.Column(m.expired.Slot(), m.outage.Slot(), bloom.Fill(page)).Gap(1)
func (a *Alert) Slot() bloom.SlotNode {
	p := a.presence
	p.Advance(a.now())
	return bloom.Auto(bloom.Present(p, a)) // which is absent once it has folded
}

// Layout implements [bloom.Child]. A [Line] is as wide as it needs, and any
// other alert is as wide as it's given. While the alert is hidden, it takes no
// room.
func (a *Alert) Layout(ctx bloom.Context) bloom.Child {
	st := a.styles.Ref(ctx)
	a.drawn = st
	a.frame = ctx.Frame
	p := a.presence
	p.Advance(a.now())
	if p.Animating() && !st.Motion.Enabled() {
		p = resting(a.Visible(), st.Motion, a.now())
	}
	if !p.Visible() {
		return bloom.Column()
	}

	body := a.box(st, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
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
	if !p.Animating() {
		return bloom.Column(body)
	}
	if st.Motion.Move {
		// The rest of the page glides as the alert unfolds from its top.
		h := measure(ctx, ctx.Width(), 0, body).H
		body = bloom.Column(bloom.Fixed(int(math.Ceil(float64(h)*p.Progress())), bloom.Scroll(body, 0)))
	}
	return bloom.Column(bloom.Present(p, body, fx.Fade{}))
}

// measure returns the size c takes in a w×h space, when it's drawn with the theme
// of ctx. With another theme, the styles would be made again for every frame.
func measure(ctx bloom.Context, w, h int, c bloom.Child) bloom.Size {
	return bloom.Measure(w, h, bloom.Box(lipgloss.NewStyle(), c).Theme(ctx.Theme()))
}

// titled reports whether the title goes on the top line of the alert's box.
func (a *Alert) titled(st *Styles) bool {
	return st.Look == Titled && st.Box.GetBorderTopSize() > 0 &&
		a.title != "" && (a.text != "" || len(a.actions) > 0)
}

// box returns the alert's node, with content in its box.
func (a *Alert) box(st *Styles, content bloom.Child) bloom.Child {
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
		parts, _ := a.lead(st)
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
func (a *Alert) lead(st *Styles) (parts []bloom.Child, width int) {
	g := cmp.Or(a.glyph, st.Glyph)
	if g == "" {
		return nil, 0
	}
	w := ansi.StringWidth(g)
	return []bloom.Child{bloom.Fixed(w, bloom.Text(g).Style(st.Mark).NoWrap()), bloom.Fixed(1, nil)}, w + 1
}

// tail returns parts with the × after them, if the alert has one.
func (a *Alert) tail(ctx bloom.Context, st *Styles, parts []bloom.Child) []bloom.Child {
	if !a.closes() {
		return parts
	}
	x := a.closer.Label(st.CloseGlyph)
	return append(parts, bloom.Fixed(measure(ctx, 0, 1, x).W, x))
}

// actionRow returns the buttons beside each other, or on more rows if they
// don't fit in one.
func (a *Alert) actionRow() bloom.Child {
	bs := make([]bloom.Child, len(a.actions))
	for i, b := range a.actions {
		bs[i] = b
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
	parts, _ := a.lead(st)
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
	parts, indent := a.lead(st)
	// The text's style also fills the row after the message, which a fill in
	// reverse video needs.
	parts = append(parts, bloom.Fill(bloom.Text(a.message(st)).Style(st.Text)))
	if len(a.actions) == 0 {
		return bloom.Row(a.tail(ctx, st, parts)...)
	}
	actions := a.actionRow()
	beside := a.tail(ctx, st, append(slices.Clip(parts), bloom.Fixed(1, nil), bloom.Auto(actions)))
	if ctx.Width() <= 0 || measure(ctx, 0, 0, bloom.Row(beside...)).W <= ctx.Width() {
		return bloom.Row(beside...)
	}
	return bloom.Column(
		bloom.Auto(bloom.Row(a.tail(ctx, st, parts)...)),
		bloom.Auto(bloom.Row(bloom.Fixed(indent, nil), bloom.Fill(actions))),
	)
}

// minText is the fewest cells of a [Line]'s text that show.
const minText = 8

// line lays everything out in one row, as wide as it needs. If it doesn't fit,
// the text is cut. Once less than minText cells of it would show, it's in the
// title's tooltip instead, and the title is cut.
func (a *Alert) line(ctx bloom.Context, st *Styles) bloom.Child {
	parts, _ := a.lead(st)
	sepW := ansi.StringWidth(st.Sep)
	sep := func() bloom.Child { return bloom.Fixed(sepW, bloom.Text(st.Sep).Style(st.SepStyle).NoWrap()) }

	said := a.title != "" || a.text != ""
	var end []bloom.Child
	for i, b := range a.actions {
		if said || i > 0 {
			end = append(end, sep())
		}
		end = append(end, bloom.Fixed(measure(ctx, 0, 1, b).W, b))
	}
	end = a.tail(ctx, st, end)

	titleW, least := ansi.StringWidth(a.title), min(ansi.StringWidth(a.text), minText)
	taken := measure(ctx, 0, 1, bloom.Row(slices.Concat(parts, end)...)).W
	fits := ctx.Width() <= 0 || taken+titleW+sepW+least <= ctx.Width()
	title := bloom.Text(a.title).Style(st.Title).Truncate()
	text := bloom.Text(a.text).Style(st.Text).Truncate()
	switch {
	case a.title == "":
		parts = append(parts, bloom.Auto(text))
	case a.text == "":
		parts = append(parts, bloom.Auto(title))
	case fits:
		parts = append(parts, bloom.Fixed(titleW, title), sep(), bloom.Auto(text))
	default:
		parts = append(parts, bloom.Auto(title.Tooltip(a.title+st.Sep+a.text)))
	}
	return bloom.Row(append(parts, end...)...)
}
