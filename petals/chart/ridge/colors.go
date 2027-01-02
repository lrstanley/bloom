// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"image/color"
	"math"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/blend"
)

// rgb is a color to mix, with channels from 0 to 1.
type rgb [3]float64

func channels(c color.Color) rgb {
	r, g, b, _ := c.RGBA()
	return rgb{float64(r) / 0xffff, float64(g) / 0xffff, float64(b) / 0xffff}
}

// to returns the color that's t of the way to b.
func (a rgb) to(b rgb, t float64) rgb {
	for i := range a {
		a[i] += (b[i] - a[i]) * t
	}
	return a
}

// rampSteps is how many colors of a ramp there are at most.
const rampSteps = 48

// inks has the colors of a frame. They're mixed from few others, for each cell anew.
type inks struct {
	st    *Styles
	mixed bool

	page, glow  rgb
	depth, ramp [rampSteps + 1]rgb
	series      []rgb
	tones       [8]rgb // of ridges and of what's highlighted, once they're needed
	toned       [8]bool

	// known has the colors of cells that were drawn before, which spares making them.
	known map[[3]uint8]color.Color
}

// mostKnown is how many colors are kept at most.
const mostKnown = 1 << 13

func (k *inks) load(st *Styles) {
	k.st, k.mixed, k.toned = st, st.mixes(), [8]bool{}
	if !k.mixed {
		return
	}
	k.page = channels(st.Page)
	k.glow = channels(blend.Readable(st.Page, color.Black, color.White))
	k.series = k.series[:0]
	for _, c := range st.Series {
		if blend.Mixable(c) {
			k.series = append(k.series, channels(c))
		}
	}
	fill := func(out *[rampSteps + 1]rgb, r chart.Ramp) {
		for i := range out {
			c := st.Depth(1)
			if r != nil {
				if of := r(float64(i) / rampSteps); blend.Mixable(of) {
					c = of
				}
			}
			out[i] = channels(c)
		}
	}
	fill(&k.depth, st.Depth)
	fill(&k.ramp, st.Ramp)
	if k.known == nil || len(k.known) > mostKnown {
		k.known = make(map[[3]uint8]color.Color)
	}
}

// at returns the color at a place along a ramp.
func at(ramp *[rampSteps + 1]rgb, t float64) rgb {
	return ramp[int(math.Round(min(max(t, 0), 1)*rampSteps))]
}

// tone returns the color of a tone.
func (k *inks) tone(t style.Tone) rgb {
	i := int(t) % len(k.tones)
	if !k.toned[i] {
		k.toned[i], k.tones[i] = true, k.depth[rampSteps]
		if c := k.toneColor(t); blend.Mixable(c) {
			k.tones[i] = channels(c)
		}
	}
	return k.tones[i]
}

func (k *inks) toneColor(t style.Tone) color.Color {
	if k.st.Tone == nil {
		return nil
	}
	return shownColor(k.st.Tone(t))
}

// shownColor returns c, or nil if it's for where there are no colors.
func shownColor(c color.Color) color.Color {
	if !style.HasColor(c) {
		return nil
	}
	return c
}

// color returns c as a color for a cell.
func (k *inks) color(c rgb) color.Color {
	var key [3]uint8
	for i, v := range c {
		key[i] = uint8(min(max(v, 0), 1)*255 + 0.5)
	}
	known, ok := k.known[key]
	if !ok {
		known = color.RGBA{key[0], key[1], key[2], 0xff}
		k.known[key] = known
	}
	return known
}

// hue is the color of a part of a ridge before it fades.
type hue struct {
	c      rgb
	picked float64 // how far it's highlighted
}

// How much the parts of a ridge fade into the page.
const (
	fadeBack  = 0.6  // at the back
	fadeFloor = 0.5  // where it's flat
	fadeOther = 0.55 // while another is pointed at
	highAt    = 0.3  // the height from which on it doesn't fade for being flat
)

// hue returns the color of a ridge at a place along the axis, at a height from 0 to 1.
func (p *painter) hue(s *shown, along, high float64) hue {
	k := &p.m.buf.inks
	var h hue
	switch {
	case s.e.Tone != style.Neutral:
		h.c = k.tone(s.e.Tone)
	case p.m.coloring == ByHeight:
		h.c = at(&k.ramp, high)
	case p.m.coloring == ByValue:
		h.c = at(&k.ramp, along)
	case p.m.coloring == ByRidge && len(k.series) > 0:
		h.c = k.series[s.e.turn%len(k.series)]
	default:
		h.c = at(&k.depth, p.near(s))
	}
	if along >= p.from && along <= p.to {
		h.picked = 0.2 + 0.8*blend.Smoothstep(high/0.12)
		h.c = h.c.to(k.tone(p.m.highlight.tone), h.picked)
	}
	return h
}

// near returns where the color of a ridge is along those of [ByDepth]. If all ridges matter
// as much, those at the back fade less.
func (p *painter) near(s *shown) float64 { return 1 - s.depth*(0.5+0.5*p.fades) }

// strength returns how much of its color a ridge has, rather than that of the page, at a
// height from 0 to 1.
func (p *painter) strength(s *shown, high float64, h hue) float64 {
	v := s.there
	if p.m.coloring != ByDepth || s.e.Tone != style.Neutral || h.picked > 0 {
		v *= 1 - fadeBack*s.depth*p.fades
	}
	v *= 1 - fadeFloor*(1-blend.Smoothstep(high/highAt))*(1-s.lift)
	return v * (1 - fadeOther*p.scene.dim*(1-s.lift))
}

// lineColor returns the color of the line of a ridge.
func (p *painter) lineColor(s *shown, along, high float64) color.Color {
	k := &p.m.buf.inks
	if !k.mixed {
		return p.plainColor(s, along, high)
	}
	h := p.hue(s, along, high)
	c := k.page.to(h.c, p.strength(s, high, h))
	return k.color(c.to(k.glow, s.lift*0.35*(1-h.picked)))
}

// bodyColor returns the color of what's under the line of a ridge, at a place in dots. much
// is how much of it there is.
func (p *painter) bodyColor(s *shown, x, y, much float64) color.Color {
	k := &p.m.buf.inks
	crest := p.scene.height(s, int(x))
	along, high := s.along(x), min(p.high(s, y), crest)
	h := p.hue(s, along, high)
	v := p.strength(s, high, h) * much
	if p.look == Solid {
		v *= 0.35 + 0.65*blend.Smoothstep(high/0.9)
	} else {
		// It glows where the ridge is high, and not at all where it's flat, so that the sides
		// of the cells don't show.
		v *= 0.55 * blend.Smoothstep(crest) * (0.3 + 0.7*high)
	}
	return k.color(k.page.to(h.c, v))
}

// plainColor is lineColor where colors can't be mixed.
func (p *painter) plainColor(s *shown, along, high float64) color.Color {
	st := p.st
	switch {
	case p.scene.dim > 0.5 && s.lift < 0.5:
		return ramp(st.Depth, 0)
	case along >= p.from && along <= p.to && high > 0.04:
		return p.m.buf.toneColor(p.m.highlight.tone)
	case s.e.Tone != style.Neutral:
		return p.m.buf.toneColor(s.e.Tone)
	case p.m.coloring == ByHeight:
		return ramp(st.Ramp, high)
	case p.m.coloring == ByValue:
		return ramp(st.Ramp, along)
	case p.m.coloring == ByRidge && len(st.Series) > 0:
		return shownColor(st.Series[s.e.turn%len(st.Series)])
	}
	return ramp(st.Depth, p.near(s))
}

func ramp(r chart.Ramp, t float64) color.Color {
	if r == nil {
		return nil
	}
	return shownColor(r(min(max(t, 0), 1)))
}
