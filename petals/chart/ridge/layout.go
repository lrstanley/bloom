// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"image"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/parts"
	"bloomfx.dev/petals/internal/safe"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// unlimited is the room of a chart without a limit to it, as when a [bloom.Scroll]
	// measures what's in it. It then takes usualWidth and usualHeight.
	unlimited   = 1 << 15
	usualWidth  = 60
	usualHeight = 16

	leastAxis   = 5 // the height from which on there's room for the axis
	leastLabels = 3 // the width of labels that are worth showing
)

// dims is where the parts of a chart are, in cells.
type dims struct {
	w, h int
	// body is where the ridges are, and labels how wide the labels beside them are, with a
	// gap.
	body   image.Rectangle
	labels int
	axis   bool

	across, down int // dots in a cell
}

// dims works out what fits in avail.
func (m *Model) dims(st *Styles, avail bloom.Size) dims {
	d := dims{w: avail.W, h: avail.H}
	d.across, d.down = dots(m.lookOf(st), st.Marker)
	if d.h >= unlimited {
		d.h = usualHeight
	}
	if m.labels > 0 && !m.unlabeled {
		d.labels = m.labels + 1
	}
	if d.w >= unlimited {
		d.w = usualWidth + d.labels
	}
	if len(m.entries) == 0 {
		return d
	}
	if room := d.w / 3; d.labels > room {
		if d.labels = room; room <= leastLabels {
			d.labels = 0
		}
	}
	bottom := d.h
	if d.axis = !m.unaxed && d.h >= leastAxis; d.axis {
		bottom--
	}
	d.body = image.Rect(d.labels, 0, d.w, bottom)
	return d
}

// lookOf returns the look that the colors can show.
func (m *Model) lookOf(st *Styles) Look {
	if st.Look != Lines && !st.mixes() {
		return Lines
	}
	return st.Look
}

// Measure implements [bloom.Measurer]. The chart takes all the room that there is.
func (m *Model) Measure(avail bloom.Size) bloom.Size {
	st := m.styles.Get()
	d := m.dims(&st, avail)
	return bloom.Size{W: d.w, H: d.h}
}

// Layout implements [bloom.Child]. If there's little room, the axis goes first, and then the
// labels. If the ridges would be too close together, those at the back don't show.
//
// Layout remembers where the ridges are, for the handlers it makes. It doesn't change the
// chart otherwise. The handlers do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	if ctx.Width() <= 0 || ctx.Height() <= 0 {
		return nil
	}
	if method := ctx.WidthMethod(); method != m.method {
		m.method, m.labels = method, 0
		for i := range m.entries {
			e := &m.entries[i]
			e.width = method.StringWidth(e.label)
			m.labels = max(m.labels, e.width)
		}
	}
	st, now := m.styles.Ref(ctx), m.now()
	p := &painter{dims: m.dims(st, ctx.Size()), Method: m.method, m: m, st: st, look: m.lookOf(st)}
	m.drawn = p.dims
	m.place(p, now)

	node := bloom.Drawable(p).ID(m.id).On(
		on.Hover(m.onHover), on.Mouse(m.onMouse), on.ClickAt(m.onClick), on.ScrollAt(m.onWheel),
	)
	// With the model's focus, the Root moves the focus to this node on a click, and
	// gives it keys while it has the focus. Without, the node would get keys wherever
	// the focus is, so it has them only while it's focused.
	if m.focus != nil || m.focused {
		node = node.Keys(m.handlers()...)
	}
	if m.focus != nil {
		node = node.Focusable()
	}
	placed := bloom.Column(bloom.Fixed(p.h, bloom.Row(bloom.Fixed(p.w, node))))
	tip := m.tipFor(p)
	if tip == nil {
		return placed
	}
	at := p.spot()
	return bloom.Overlay(placed, bloom.Layer(bloom.Box(st.Tip, tip)).
		AnchorTo(m.id, bloom.Top).AnchorIn(image.Rect(at.X, at.Y, at.X+1, at.Y+1)).AnchorAlign(bloom.Center).
		Float().Inert())
}

// place has p draw the ridges as they are at now.
func (m *Model) place(p *painter, now time.Time) {
	p.from, p.to = m.marked()
	p.scene = m.scene(p.st, m.buf.ridges, p.body.Dx()*p.across, p.body.Dy()*p.down, p.down, now)
	m.buf.ridges = p.scene.ridges
	if p.fades = p.scene.tilt; m.keep > 0 {
		p.fades = 1
	}
	i := m.pointed()
	if i < 0 {
		return
	}
	for k := range p.scene.ridges {
		if s := &p.scene.ridges[k]; s.e == &m.entries[i] {
			p.point, p.at = s, m.aim.at
			if n := len(s.e.Values); n > 0 { // in the middle of the value
				p.at = (float64(min(int(m.aim.at*float64(n)), n-1)) + 0.5) / float64(n)
			}
		}
	}
}

// tipFor returns what the box beside the point shows, or nil for none.
func (m *Model) tipFor(p *painter) bloom.Child {
	pt, ok := m.Pointed()
	if !ok || p.point == nil {
		return nil
	}
	if m.tip != nil {
		return m.tip(pt)
	}
	st := p.st
	type line struct{ name, value string }
	lines := []line{{m.fit.Text(pt.X), safe.Line(m.format(pt.Value))}}
	if m.highlight.on {
		lines = append(lines, line{m.picks(), parts.Percent(pt.Highlighted, 1)})
	}
	name, value := 0, 0
	for _, l := range lines {
		name, value = max(name, m.method.StringWidth(l.name)), max(value, m.method.StringWidth(l.value))
	}
	var rows []bloom.Child
	if p.point.e.label != "" {
		rows = append(rows, bloom.Text(st.TipTitle.Render(p.point.e.label)))
	}
	// in returns a style that puts s in w cells. Lip Gloss measures s with [ansi.GraphemeWidth].
	in := func(s string, w int) lipgloss.Style {
		return lipgloss.NewStyle().Width(w + ansi.StringWidth(s) - m.method.StringWidth(s))
	}
	for _, l := range lines {
		rows = append(rows, bloom.Text(in(l.name, name+2).Inherit(st.TipName).Render(l.name)+
			in(l.value, value).Align(lipgloss.Right).Inherit(st.TipValue).Render(l.value)))
	}
	return bloom.Column(rows...)
}

// picks returns what [Model.Highlight] is about, such as "≥ 500ms".
func (m *Model) picks() string {
	from, to := m.marked()
	h, write := m.highlight, m.fit.Text
	switch {
	case from <= 0 && to >= 1:
		return "all"
	case to >= 1:
		return "≥ " + write(h.from)
	case from <= 0:
		return "≤ " + write(h.to)
	}
	return write(h.from) + "–" + write(h.to)
}
