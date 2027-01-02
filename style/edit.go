// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"cmp"
	"image/color"
	"math"

	"github.com/charmbracelet/x/ansi"
)

// retone returns p with tone t drawn as the tone as.
func retone(p Palette, t, as Tone) Palette {
	if t == as {
		return p
	}
	d, shaded := p.deriver()
	for _, l := range Layers() {
		g := p.On(l)
		*g.Tone(t) = *g.Tone(as)
		if t == Danger {
			g.OnInsetDanger = g.Danger.Text
		}
	}
	if !shaded {
		return p
	}
	d.tones[t] = d.tones[as]
	return d.settle(p, t)
}

// recolor returns p with tone t drawn in c.
func recolor(p Palette, t Tone, c color.Color) Palette {
	if !HasColor(c) || p.Depth == DepthNone {
		return p
	}
	d, shaded := p.deriver()
	if !shaded {
		return retone(p, t, p.closest(c, t))
	}
	if s, ok := slotOfColor(c); ok {
		d.tones[t] = slotSrc(s)
	} else {
		d.tones[t] = d.filled(toneSrc{c: rgbOf(c).guard(d.bg, minColor)})
	}
	for _, l := range Layers() {
		g := p.On(l)
		*g.Tone(t) = d.toneSet(t, rgbOf(cmp.Or(g.Fill.Color, d.bg.color())))
	}
	return d.settle(p, t)
}

// closest returns the tone whose hue on p's background is the closest to that
// of c, for a depth that can only draw the terminal's own colors. That is
// [Neutral] if c is a gray. It returns t if no tone has a hue.
func (p *Palette) closest(c color.Color, t Tone) Tone {
	// hue returns the direction of a color's hue, or false for a gray.
	hue := func(c color.Color) (a, b float64, ok bool) {
		x := rgbOf(c)
		if s, basic := slotOfColor(c); basic {
			x = reference[s]
		}
		o, chroma := x.lab(), x.chroma()
		return o.a / chroma, o.b / chroma, chroma >= 0.04
	}
	a, b, ok := hue(c)
	if !ok {
		return Neutral
	}
	best, most := t, math.Inf(-1)
	for _, tn := range Tones() {
		x, y, hued := hue(p.Background.Tone(tn).Text.Color)
		if like := a*x + b*y; hued && like > most {
			best, most = tn, like
		}
	}
	return best
}

// settle returns p, which has the set of tone t from d, with the shades outside
// of that set that are made from the tone changed to match.
func (d *deriver) settle(p Palette, t Tone) Palette {
	// Nothing else is made from the other tones.
	if t == Primary || t == Danger {
		for _, l := range Layers() {
			g := p.On(l)
			fill := rgbOf(cmp.Or(g.Fill.Color, d.bg.color()))
			inset := rgbOf(cmp.Or(g.Inset.Color, fill.color()))
			g.InsetFocus = d.insetFocus(inset)
			if t == Danger {
				g.OnInsetDanger = d.dangerOn(inset)
				continue
			}
			sel := d.selected(fill)
			g.Selected, g.SelectedHover = Swatch{Color: sel.color()}, Swatch{Color: d.hover(sel).color()}
		}
	}
	if t == Primary {
		p.SelectedRow = d.selectedRow()
	}
	p.snap(p.inks())
	return p
}

// tint returns p shaded from a background with amount of tone t mixed in.
func tint(p Palette, t Tone, amount float64) Palette {
	d, shaded := p.deriver()
	if !shaded || amount <= 0 {
		return p
	}
	d.bg = d.bg.mix(d.tones[t].c, amount)
	d.fg = d.fg.guard(d.bg, minFg)
	d.dark, d.span, d.c.Paint = d.bg.dark(), d.bg.distance(d.fg), true
	for _, tn := range Tones() {
		if src := d.tones[tn]; src.slot == nil {
			src.c = src.c.guard(d.bg, minColor)
			d.tones[tn] = d.filled(src)
		}
	}
	return d.palette()
}

// deriver returns a deriver with the colors that p was made from, whether or
// not Derive made it. It returns false if nothing in p can be shaded.
func (p *Palette) deriver() (*deriver, bool) {
	// If the page's color is unknown, the surface has the closest one to it.
	bg := cmp.Or(p.Background.Fill.Color, p.Page, p.Surface.Fill.Color)
	fg := cmp.Or(p.Background.Text.Color, p.Surface.Text.Color)
	if p.Depth >= Depth16 || bg == nil || fg == nil {
		return nil, false
	}
	d := &deriver{depth: p.Depth, bg: rgbOf(bg), fg: rgbOf(fg)}
	d.dark, d.span = d.bg.dark(), d.bg.distance(d.fg)
	d.c.Flat = same(p.Background.Fill.Color, p.Surface.Fill.Color)
	for _, t := range Tones() {
		d.tones[t] = p.Background.Tone(t).source()
	}
	return d, true
}

// source returns the color that ts was made from.
func (ts *ToneSet) source() toneSrc {
	src := toneSrc{
		c:    rgbOf(cmp.Or(ts.Fill.Color, ts.OnFill.Color)),
		fill: [3]Swatch{ts.Fill, ts.FillHover, ts.FillActive},
		on:   [3]Swatch{ts.OnFill, ts.OnFillHover, ts.OnFillActive},
	}
	if slot, ok := ts.OnFill.Color.(ansi.BasicColor); ok && ts.Fill.Color == nil {
		// The fill is the terminal's own color, in reverse video.
		src.c, src.slot, src.other = reference[slot&15], slot, ts.OnFillHover.Color
	}
	return src
}

// lerp returns a palette t of the way from a to b, which are both shaded and at
// the same depth.
//
// Each color is mixed on its own, so the result starts out as exactly a and ends
// as exactly b, whichever source they came from. A color that is the terminal's
// own in either of them can't be mixed, and is b's from the start.
func lerp(a, b Palette, t float64) Palette {
	out := b
	for _, l := range Layers() {
		from, to := a.On(l).swatches(), out.On(l).swatches()
		for i, s := range to {
			if mixable(from[i].Color) && mixable(s.Color) {
				s.Color = rgbOf(from[i].Color).mix(rgbOf(s.Color), t).color()
			}
		}
	}
	// Halfway from a dark palette to a light one, the text and the background
	// are both gray. Keep as much contrast as both of the palettes have, up to
	// the minimum.
	from, to, inks := a.inks(), b.inks(), out.inks()
	for i := range inks {
		in := &inks[i]
		in.floor = min(in.floor, from[i].contrast(a.Page), to[i].contrast(b.Page))
		if under := in.under(out.Page); mixable(in.Color) && mixable(under) {
			in.Color = rgbOf(in.Color).guard(rgbOf(under), in.floor).color()
		}
	}
	if t < 0.5 {
		out.Dark = a.Dark
	}
	out.snap(inks)
	return out
}

// snap fits p's colors to the 256-color palette, if that is its depth. Those
// that are already in it stay as they are. inks are p's, with the contrast that
// each of them needs.
//
// An ink takes the closest color that is readable on its fill as the palette has
// it, because the two can otherwise move toward each other.
func (p *Palette) snap(inks []ink) {
	if p.Depth != Depth256 {
		return
	}
	for _, in := range inks {
		under := in.under(p.Page)
		if !mixable(in.Color) || !mixable(under) || !isExact(in.Color) && !isExact(in.on.Color) {
			continue
		}
		if isExact(in.on.Color) {
			under = index256(rgbOf(under))
		}
		in.Color = index256On(rgbOf(in.Color), rgbOf(under), in.floor)
	}
	p.each(func(s *Swatch) {
		if isExact(s.Color) {
			s.Color = index256(rgbOf(s.Color))
		}
	})
}

// isExact reports whether c is a color that isn't fitted to a palette of the
// terminal yet.
func isExact(c color.Color) bool {
	_, ok := c.(color.RGBA)
	return ok
}

// mixable reports whether c is a known color. It is false for nil, and for the
// terminal's 16 colors, which the terminal decides the look of.
func mixable(c color.Color) bool { return HasColor(c) && !basicColor(c) }
