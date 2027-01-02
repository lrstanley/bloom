// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"image"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/safe"
)

const (
	// unlimited is the room of a map without a limit to it, as when a [bloom.Scroll]
	// measures what's in it. It then takes usualWidth and usualHeight.
	unlimited   = 1 << 15
	usualWidth  = 80
	usualHeight = 20

	leastLegend = 8  // the height from which on there's room for the legend
	legendBar   = 16 // the width of its colors
)

// dims is where the parts of a map are, in cells.
type dims struct {
	w, h   int
	body   image.Rectangle // where the earth is
	legend bool            // it's in the row under that

	across, down int // dots in a cell
}

// dims works out what fits in avail.
func (m *Model) dims(st *Styles, avail bloom.Size) dims {
	d := dims{w: avail.W, h: avail.H}
	d.across, d.down = st.Marker.Dots()
	if d.w >= unlimited {
		d.w = usualWidth
	}
	if d.h >= unlimited {
		d.h = usualHeight
	}
	bottom := d.h
	if d.legend = !m.unkeyed && m.valued() && d.h >= leastLegend && d.w >= legendBar*2; d.legend {
		bottom--
	}
	d.body = image.Rect(0, 0, d.w, bottom)
	return d
}

// valued reports whether some countries have a value that colors them.
func (m *Model) valued() bool {
	for _, i := range m.ranked {
		if e := &m.entries[i]; e.Tone == style.Neutral {
			return true
		}
	}
	return false
}

// Measure implements [bloom.Measurer]. The map takes all the room that there is.
func (m *Model) Measure(avail bloom.Size) bloom.Size {
	st := m.styles.Get()
	d := m.dims(&st, avail)
	return bloom.Size{W: d.w, H: d.h}
}

// Layout implements [bloom.Child]. The earth is as large as fits. If there's little room, the
// legend goes.
//
// Layout remembers what's where, for the handlers it makes. It doesn't change the map
// otherwise. The handlers do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	if ctx.Width() <= 0 || ctx.Height() <= 0 {
		return nil
	}
	st, now := m.styles.Ref(ctx), m.now()
	m.drawn = m.dims(st, ctx.Size())
	p := &m.buf.painter
	*p = painter{dims: m.drawn, lens: m.lensAt(now), m: m, st: st, now: now, mixes: st.mixes()}
	p.Method = ctx.WidthMethod()
	p.trace()
	p.pointed = m.pointed()

	node := bloom.Drawable(p).ID(m.id).On(
		on.Hover(m.onHover), on.Mouse(m.onMouse), on.ClickAt(m.onClick), on.ScrollAt(m.onWheel),
		on.Drag(m.onDrag), on.DoubleClick(m.onDoubleClick),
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
	at, ok := m.anchor(p)
	if !ok || m.grab != nil && m.grab.moved {
		return placed
	}
	tip := m.tipFor(p)
	if tip == nil {
		return placed
	}
	return bloom.Overlay(placed, bloom.Layer(bloom.Box(st.Tip, tip)).
		AnchorTo(m.id, bloom.Top).AnchorIn(image.Rect(at.X, at.Y, at.X+1, at.Y+1)).AnchorAlign(bloom.Center).
		Float().Inert())
}

// anchor returns the cell that the box is beside.
func (m *Model) anchor(p *painter) (at image.Point, ok bool) {
	switch {
	case p.pointed == nowhere:
		return at, false
	case m.aim.by == aimPointer:
		return image.Pt(m.aim.x, m.aim.y), true
	}
	x, y, ok := p.lens.to(m.spotOf(p.pointed), 0)
	if !ok || !p.lens.inside(x, y, 0) {
		return at, false
	}
	return p.body.Min.Add(image.Pt(int(x/p.lens.x), int(y/p.lens.y/2))), true
}

// tipFor returns what the box beside what's pointed at shows, or nil for none.
func (m *Model) tipFor(p *painter) bloom.Child {
	s, st := m.spot(p.pointed), p.st
	if m.tip != nil {
		return m.tip(s)
	}
	var rows []bloom.Child
	if s.AtPlace {
		if s.Place.Text != "" {
			rows = append(rows, bloom.Text(st.TipTitle.Render(s.Place.Text)))
		}
		if s.Place.Detail != "" {
			rows = append(rows, bloom.Text(st.TipValue.Render(s.Place.Detail)))
		}
		if s.Country.Name != "" {
			rows = append(rows, bloom.Text(st.TipText.Render(s.Country.Name)))
		}
		return bloom.Column(rows...)
	}
	rows = append(rows, bloom.Text(st.TipTitle.Render(s.Country.Name)))
	switch {
	case !math.IsNaN(s.Country.Value):
		rows = append(rows, bloom.Text(st.TipValue.Render(m.write(s.Country.Value))))
	case len(m.ranked) > 0 && m.empty != "" && s.Country.Tone == style.Neutral:
		rows = append(rows, bloom.Text(st.TipText.Render(m.empty)))
	}
	return bloom.Column(rows...)
}

func (m *Model) write(v float64) string { return safe.Line(m.format(v)) }
