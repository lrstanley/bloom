// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/drawfocus"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// unlimited is the room of a chart without a limit to it, as when a [bloom.Scroll] measures
	// what's in it, and defaultWidth how wide it is then.
	unlimited    = 1 << 15
	defaultWidth = 80

	leastBars = 24 // before the names beside them go
	leastRows = 3  // before what's around the rows goes
	tall      = 16 // the height from which the overview has two lines
	wideFoot  = 64 // the room for all of the readout
)

// Layout implements [bloom.Child]. The chart fills the width it has, and is as high as it has
// rows. With little height, the readout goes first, then the overview, and then the ruler. With
// little width, the names beside the bars go.
//
// Layout remembers where the bars are, for the handlers it makes.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	if ctx.Width() <= 0 || ctx.Height() <= 0 {
		return nil
	}
	p := &m.paint
	p.st = m.styles.Ref(ctx)
	p.Method = ctx.WidthMethod()
	remeasure := p.Method != m.graph.method
	if remeasure {
		m.graph.measure(p.Method)
	}
	if remeasure || p.st.Look != m.scene.look {
		m.arrangeAs(p.st.Look)
	}
	p.shades.reset(p.st)
	p.mixes = blend.Mixable(p.st.Page, p.st.Glow)
	p.focused = drawfocus.Shown(ctx, m.Focused(), m.focus)
	if len(m.graph.spans) == 0 {
		return m.node(bloom.Text(p.st.Empty.Render(m.empty)))
	}
	w := ctx.Width()
	if w >= unlimited {
		w = defaultWidth
	}
	over := m.fit(w, ctx.Height())
	p.view = m.cam.At(m.now())
	m.scroll(p.body)
	p.ticks, p.base = ticks(p.ticks[:0], p.view, p.w, m.scene.whole.Size)
	if len(p.sums) != p.w {
		p.sums = make([]sum, p.w)
	}
	p.row, p.hover = m.row(), -1
	if i, ok := m.pointed(); ok {
		p.hover = i
	}

	lines := make([]bloom.Child, 0, 4)
	if p.head > 0 {
		lines = append(lines, bloom.Fixed(1, m.ruler()))
	}
	lines = append(lines, bloom.Fixed(p.body, m.body(over)))
	if p.over > 0 {
		lines = append(lines, bloom.Fixed(p.over, m.below()))
	}
	if p.foot > 0 {
		lines = append(lines, bloom.Fixed(1, m.readout()))
	}
	return m.node(bloom.Column(lines...))
}

// node is what takes the focus and the keys.
func (m *Model) node(c bloom.Child) bloom.Child {
	node := bloom.Box(lipgloss.NewStyle(), c).ID(m.id)
	// With the model's focus, the Root gives the node keys while it has the focus. Without, it
	// would get them wherever the focus is, so it has them only while it's focused.
	if m.focus != nil || m.focused {
		node = node.Keys(m.handlers()...)
	}
	if m.focus != nil {
		node = node.Focusable()
	}
	return node
}

// fit works out what fits in w×h cells, and reports whether the rows have to scroll.
func (m *Model) fit(w, h int) (over bool) {
	d := &m.paint.dims
	need := max(len(m.scene.rows), 1)
	*d = dims{head: 1, over: 1, foot: 1}
	if h >= tall {
		d.over = 2
	}
	if m.noOverview {
		d.over = 0
	}
	if m.unread {
		d.foot = 0
	}
	most := min(need, leastRows)
	for _, part := range []*int{&d.over, &d.foot, &d.over, &d.head} {
		if d.head+d.over+d.foot+most > h && *part > 0 {
			*part--
		}
	}
	d.body = max(min(need, h-d.head-d.over-d.foot), 1)
	if over = need > d.body; over {
		w-- // for the scrollbar
	}
	if m.scene.side > 0 {
		d.side = min(m.scene.side+1, max(w/3, marker+leastName+1))
		if w-d.side < leastBars {
			d.side = 0
		}
	}
	d.w = max(w-d.side, 1)
	return over
}

// scroll brings the cursor's row into sight, if it should be, with h rows.
func (m *Model) scroll(h int) {
	if at := m.row(); m.follow && at >= 0 {
		m.top = min(max(m.top, at-h+1), at)
	}
	m.top = max(min(m.top, len(m.scene.rows)-h), 0)
}

func (m *Model) ruler() bloom.Child {
	p := &m.paint
	return bloom.Row(
		bloom.Fixed(p.side, bloom.Text(p.st.Base.Render(p.base)).NoWrap()),
		bloom.Fixed(p.w, bloom.Drawable(axis{p}).ID(m.id.Sub("ruler")).
			On(on.Drag(m.onDrag), on.ScrollAt(m.onWheel(false)))),
	)
}

func (m *Model) body(over bool) bloom.Child {
	p := &m.paint
	bars := bloom.Drawable(spans{p}).ID(m.id.Sub("spans")).On(
		on.Drag(m.onDrag), on.ClickAt(m.onClick), on.DoubleClick(m.open), on.ScrollAt(m.onWheel(false)),
		on.Mouse(m.onMouse(false)), on.Hover(m.onHover),
	)
	if p.hover >= 0 && !m.held.on && p.cut(p.hover) {
		bars = bars.Tooltip(m.graph.spans[m.scene.boxes[p.hover].span].label)
	}
	parts := make([]bloom.Child, 0, 3)
	if p.side > 0 {
		parts = append(parts, bloom.Fixed(p.side, bloom.Drawable(names{p}).ID(m.id.Sub("names")).On(
			on.ClickAt(m.onName), on.ScrollAt(m.onRows), on.Mouse(m.onMouse(true)), on.Hover(m.onHover),
		)))
	}
	parts = append(parts, bloom.Fixed(p.w, bars))
	if over {
		parts = append(parts, bloom.Fixed(1, bloom.Scrollbar(len(m.scene.rows), p.body, m.top).ID(m.id.Sub("bar")).
			Style(p.st.Scrollbar).HoverStyle(p.st.ScrollbarHover).
			OnScroll(func(to int) tea.Cmd { m.top, m.follow = to, false; return nil })))
	}
	return bloom.Row(parts...)
}

// cut reports whether the name of a box is on its bar, and doesn't fit.
func (p *painter) cut(i int32) bool {
	s := p.m.scene
	o := &s.boxes[i]
	if o.row < 0 || s.look == Waterfall && p.side > 0 {
		return false
	}
	scale := float64(p.w) / p.view.Size
	from, to := max((o.from-p.view.Lo)*scale, 0), min((o.to-p.view.Lo)*scale, float64(p.w))
	return int(to-from)-2 < s.g.spans[o.span].wide
}

// below lays out the overview, with how much time is in sight beside it.
func (m *Model) below() bloom.Child {
	p := &m.paint
	return bloom.Row(
		bloom.Fixed(p.side, bloom.Column(
			bloom.Fixed(p.over-1, nil),
			bloom.Fixed(1, bloom.Text(p.st.Detail.Render(readable(time.Duration(p.view.Size)))).NoWrap()),
		)),
		bloom.Fixed(p.w, bloom.Drawable(overview{p}).ID(m.id.Sub("overview")).
			On(on.Drag(m.onOverview), on.ScrollAt(m.onWheel(true)))),
	)
}

// readout lays out what there is to know about the span under the pointer, or the cursor.
func (m *Model) readout() bloom.Child {
	p := &m.paint
	i := p.hover
	if i < 0 {
		i = m.scene.boxOf[m.sel]
	}
	st, b, c := p.st, &m.scene.boxes[i], m.scene.call(i)
	e := &m.graph.spans[b.span]

	lane := lipgloss.NewStyle()
	if col := st.bar(b.lane, b.tone).Color; col != nil {
		lane = lane.Foreground(col)
	}
	name := st.Label.Render(e.label)
	if l := m.graph.lanes[b.lane]; l != "" && l != e.label {
		name = lane.Render(l) + " " + name
	}
	if b.up >= 0 {
		name += st.Detail.Render("  from " + m.graph.spans[m.scene.boxes[b.up].span].label)
	}

	out := st.Label.Render(readable(b.total))
	if m.scene.look != Flame {
		out += st.Detail.Render(" at " + readable(c.Start))
	}
	if c.Self != b.total && p.side+p.w >= wideFoot {
		out += st.Detail.Render(" · " + readable(c.Self) + " itself")
	}
	if c.Count > 1 {
		out += st.Detail.Render(" · ") + st.Repeat.Render("×"+strconv.Itoa(c.Count))
		if m.scene.look != Flame {
			out += st.Detail.Render(" " + readable(c.Total))
		}
	}
	return bloom.Row(
		bloom.Fill(bloom.Text(name).Truncate()),
		bloom.Fixed(2, nil),
		bloom.Fixed(min(ansi.StringWidth(out), p.side+p.w), bloom.Text(out).Truncate()),
	)
}
