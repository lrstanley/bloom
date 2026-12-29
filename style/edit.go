// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"cmp"
	"image/color"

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
	if !shaded || t != Primary && t != Danger {
		return p
	}
	// Some shades outside of the sets of these two tones are made from them.
	d.tones[t] = d.tones[as]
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
	if t == Primary {
		p.SelectedRow = d.selectedRow()
	}
	p.snap()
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

// snap fits p's colors to the 256-color palette, if that is its depth.
func (p *Palette) snap() {
	if p.Depth != Depth256 {
		return
	}
	p.each(func(s *Swatch) {
		if c, ok := s.Color.(color.RGBA); ok {
			s.Color = index256(rgbOf(c))
		}
	})
}
