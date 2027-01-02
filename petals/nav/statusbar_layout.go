// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"cmp"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	textfit "bloomfx.dev/petals/internal/fit"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// placed is a segment as the bar draws it.
type placed struct {
	seg    *Segment
	in     section
	id     bloom.ID // the ID of its node, if it needs one
	st     lipgloss.Style
	filled bool // it has a fill, rather than being on the bar itself

	childW, textW, shortW int

	short, gone bool // it shows its short text, or is left out
	w           int  // the width it's given, with its padding
}

// natural returns the width of the segment uncut, with its padding.
func (p *placed) natural() int {
	w, text := p.childW, p.textW
	if p.short {
		text = p.shortW
	}
	if w > 0 && text > 0 {
		w++ // the space between them
	}
	return w + text + p.st.GetHorizontalPadding()
}

// least returns the width the segment can be cut to.
func (p *placed) least() int {
	n := p.natural()
	if p.seg.MinWidth > 0 {
		return min(n, p.seg.MinWidth+p.st.GetHorizontalPadding())
	}
	return n
}

// textWidth returns the width of s on one line, where each line break is drawn
// as a space.
func textWidth(s string, method ansi.Method) int {
	return method.StringWidth(s) + strings.Count(s, "\n")
}

// place returns the segments to show, from left to right, before any give
// way. sc is what their children are drawn with.
func (b *StatusBar) place(ctx bloom.Context, st *StatusBarStyles, sc style.Scope, width int) []placed {
	method := ctx.WidthMethod()
	items := make([]placed, 0, len(b.segments[left])+len(b.segments[center])+len(b.segments[right]))
	for in := left; in <= right; in++ {
		for i := range b.segments[in] {
			seg := &b.segments[in][i]
			if seg.Hidden {
				continue
			}
			p := placed{seg: seg, in: in, id: seg.ID, textW: textWidth(seg.Text, method), shortW: textWidth(seg.Short, method)}
			if p.id == "" && seg.OnClick != nil {
				p.id = b.id.Sub(int(in)).Sub(i)
			}
			if seg.Child != nil {
				p.childW = textfit.SizeOn(ctx, sc, max(width, 1), 1, seg.Child).W
			}
			if p.childW+p.textW == 0 {
				continue
			}
			look, filled := st.segment(seg, in)
			p.st, p.filled = look.Idle, filled
			if seg.OnClick != nil && b.over == p.id {
				p.st = look.Hover
			}
			items = append(items, p)
		}
	}
	return items
}

// least returns the width that the segments not left out need, cut as far as
// they can be.
func (s *StatusBarStyles) least(items []placed, method ansi.Method) int {
	var prev *placed
	w := 0
	for i := range items {
		p := &items[i]
		switch {
		case p.gone:
			continue
		case prev == nil:
			w += s.join(nil, p, method).w
		case prev.in == p.in:
			w += s.join(prev, p, method).w
		default:
			w += s.join(prev, nil, method).w + s.Gap + s.join(nil, p, method).w
		}
		w += p.least()
		prev = p
	}
	if prev != nil {
		w += s.join(prev, nil, method).w
	}
	return w
}

// yields returns the indexes of items in the order they give way.
func yields(items []placed) []int {
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	rank := [...]int{center: 0, right: 1, left: 2}
	slices.SortFunc(order, func(i, j int) int {
		a, b := &items[i], &items[j]
		switch {
		case a.seg.Weight != b.seg.Weight:
			return a.seg.Weight - b.seg.Weight
		case a.in != b.in:
			return rank[a.in] - rank[b.in]
		case a.in == right:
			return i - j
		}
		return j - i
	})
	return order
}

// fitSegments shortens items, and leaves them out, until they fit in width
// cells. It then sets the width of each. It returns those left, in order.
func (s *StatusBarStyles) fitSegments(items []placed, width int, method ansi.Method) []placed {
	if len(items) == 0 {
		return items
	}
	order := yields(items)
	need := s.least(items, method)
	for _, i := range order {
		if need <= width {
			break
		}
		if p := &items[i]; p.shortW > 0 && p.shortW < p.textW {
			p.short = true
			need = s.least(items, method)
		}
	}
	for _, i := range order[:len(order)-1] {
		if need <= width {
			break
		}
		items[i].gone = true
		need = s.least(items, method)
	}
	// Give the room that's left to the segments that were cut, those that
	// give way last first.
	room := width - need
	for _, i := range slices.Backward(order) {
		p := &items[i]
		if p.gone {
			continue
		}
		p.w = p.least()
		grow := min(room, p.natural()-p.w) // negative if the last one is cut
		p.w = max(p.w+grow, 0)
		room -= grow
		// Short text that fits says more than text that's cut.
		if p.w < p.natural() && !p.short && p.shortW > 0 {
			p.short = true
			if n := p.natural(); n <= p.w {
				room += p.w - n
				p.w = n
			} else {
				p.short = false
			}
		}
	}
	return slices.DeleteFunc(items, func(p placed) bool { return p.gone })
}

// Layout implements [bloom.Child].
func (b *StatusBar) Layout(ctx bloom.Context) bloom.Child {
	st := b.styles.In(ctx)
	sc := ctx.Theme().Theme().On(st.Layer)
	method := ctx.WidthMethod()
	width := max(ctx.Width()-st.Bar.GetHorizontalFrameSize(), 0)
	items := st.fitSegments(b.place(ctx, &st, sc, width), width, method)

	var rows [right + 1][]bloom.Child
	var widths [right + 1]int
	for i := range items {
		p := &items[i]
		add := func(j joint) {
			if j.w == 0 {
				return
			}
			var c bloom.Child
			if j.glyph != "" {
				c = bloom.Text(j.glyph).Style(j.st).NoWrap()
			}
			rows[p.in] = append(rows[p.in], bloom.Fixed(j.w, c))
			widths[p.in] += j.w
		}
		if i == 0 || items[i-1].in != p.in {
			add(st.join(nil, p, method))
		}
		rows[p.in] = append(rows[p.in], b.node(p, sc))
		widths[p.in] += p.w
		var next *placed
		if i+1 < len(items) && items[i+1].in == p.in {
			next = &items[i+1]
		}
		add(st.join(p, next, method))
	}

	// The space around the center is in slots that fill it, in proportion to
	// the cells each should have, so that the bar's natural size is that of
	// its segments, and of the gaps between its sections.
	space := func(n int, between bool) bloom.Child {
		slot := bloom.Grow(n, nil)
		if between {
			slot = slot.Min(min(st.Gap, n))
		}
		return slot
	}
	free := max(width-widths[left]-widths[center]-widths[right], 0)
	parts := rows[left]
	if len(rows[center]) > 0 {
		before := min(max((width-widths[center])/2-widths[left], 0), free)
		if widths[left] > 0 {
			before = min(max(before, st.Gap), free)
		}
		if widths[right] > 0 {
			before = min(before, max(free-st.Gap, 0))
		}
		if before > 0 {
			parts = append(parts, space(before, len(rows[left]) > 0))
		}
		parts = append(parts, rows[center]...)
		free -= before
	}
	if free > 0 {
		parts = append(parts, space(free, len(rows[right]) > 0 && items[0].in != right))
	}
	parts = append(parts, rows[right]...)
	return bloom.Box(st.Bar, bloom.Row(parts...)).ID(b.id)
}

// node returns p as a node of the bar.
func (b *StatusBar) node(p *placed, sc style.Scope) bloom.Child {
	seg := p.seg
	text := seg.Text
	if p.short {
		text = seg.Short
	}
	body := bloom.Child(bloom.Text(text).Style(p.st).Truncate())
	if p.childW > 0 {
		// The padding is text of its own here, because the padding of a box
		// isn't underlined, as the segment under the pointer can be.
		pl, pr := p.st.GetPaddingLeft(), p.st.GetPaddingRight()
		plain := p.st.UnsetPadding()
		blank := func(n int) bloom.Child {
			return bloom.Fixed(n, bloom.Text(strings.Repeat(" ", n)).Style(plain).NoWrap())
		}
		child := bloom.Box(plain, seg.Child).Theme(sc)
		if text == "" {
			body = bloom.Row(blank(pl), bloom.Fill(child), blank(pr))
		} else {
			body = bloom.Row(blank(pl), bloom.Fixed(p.childW, child),
				bloom.Fill(bloom.Text(text).Style(plain.Padding(0, pr, 0, 1)).Truncate()))
		}
	}
	slot := bloom.Fixed(p.w, body)
	if p.id != "" {
		slot = slot.ID(p.id)
	}
	switch {
	case seg.Tip != "":
		slot = slot.Tooltip(seg.Tip)
	case p.short:
		slot = slot.Tooltip(ansi.Strip(seg.Text))
	}
	if seg.OnClick != nil {
		id := p.id
		slot = slot.On(on.Click(seg.OnClick), on.Hover(func(over bool) tea.Cmd {
			if over {
				b.over = id
			} else if b.over == id {
				b.over = ""
			}
			return nil
		}))
	}
	return slot
}

// joint is what goes between two segments. Without a glyph, it is w cells of
// the bar.
type joint struct {
	glyph string
	st    lipgloss.Style
	w     int
}

// join returns what goes between p and next, neighbors in one section. Either
// is nil past an end of the section, where a fill has only the bar beside it.
func (s *StatusBarStyles) join(p, next *placed, method ansi.Method) joint {
	draw := func(glyph string, st lipgloss.Style) joint { return joint{glyph, st, method.StringWidth(glyph)} }
	filled, nextFilled := p != nil && p.filled, next != nil && next.filled
	end := p == nil || next == nil
	in := cmp.Or(next, p).in
	switch {
	case !s.arrows(in):
		switch {
		case end:
			return joint{}
		case s.Sep != "" && !filled && !nextFilled:
			return draw(s.Sep, s.SepStyle)
		}
		return joint{w: s.Gap}
	case end && (!filled && !nextFilled || p == nil && in == left || next == nil && in == right):
		// The ends of the bar have no arrows, and neither has bare text.
		return joint{}
	case filled == nextFilled && (!filled || blend.Same(blend.FillOf(p.st), blend.FillOf(next.st))):
		thin := s.ThinRight
		if in == right {
			thin = s.ThinLeft
		}
		st := s.SepStyle
		switch {
		case p.seg.Badge:
			st = p.st.UnsetPadding()
		case filled:
			st = style.Onto(st, p.st)
		}
		return draw(thin, st)
	// A fill next to the bar itself points out onto it. Of two fills, the
	// one nearer the bar's end points at the other.
	case !nextFilled:
		return draw(s.ArrowRight, arrow(p.st, s.Bar))
	case !filled:
		return draw(s.ArrowLeft, arrow(next.st, s.Bar))
	case in == right:
		return draw(s.ArrowLeft, arrow(next.st, p.st))
	}
	return draw(s.ArrowRight, arrow(p.st, next.st))
}

// arrow returns the style of an arrow in the color that fills from, on what
// fills onto.
func arrow(from, onto lipgloss.Style) lipgloss.Style {
	st := lipgloss.NewStyle()
	if c := blend.FillOf(from); style.HasColor(c) {
		st = st.Foreground(c)
	}
	if c := blend.FillOf(onto); style.HasColor(c) {
		st = st.Background(c)
	}
	return st
}
