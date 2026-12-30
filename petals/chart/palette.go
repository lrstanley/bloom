// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"math"
	"slices"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
)

// fillMix is how far the fill of a pen is from the background to its color.
const fillMix = 0.35

// PenFor returns the pen of tone for drawing on sc.
func PenFor(sc style.Scope, tone style.Tone) Pen {
	c := sc.ToneText(tone).GetForeground()
	if !style.HasColor(c) {
		return Pen{}
	}
	p := Pen{Color: c, Fill: c}
	bg := sc.Fill().GetBackground()
	if !style.HasColor(bg) {
		bg = sc.Theme().Palette().Page // the terminal draws it
	}
	if blend.Mixable(bg, c) {
		p.Fill = blend.Mix(bg, c, fillMix)
	} else if soft := sc.Tone(tone, style.Soft, style.Idle).GetBackground(); blend.Mixable(soft) {
		p.Fill = soft // the theme's guess at what the terminal's color is
	}
	return p
}

// tellApart is the least [style.Distance] between the colors of two series.
const tellApart = 0.08

// SeriesPens returns the pens of a chart's series, in order, for drawing on
// sc. They are in the theme's tones, and those next to each other are as easy
// to tell apart as the theme allows, also for people who are color-blind. The
// danger tone is the last, because it looks like a warning.
//
// Themes have few hues, and some use one hue for two tones. A tone that looks
// like one before it is left out. Once the tones run out, the same colors come
// again with another [Dash] and another [Shape]. Without colors, there are only
// those.
func SeriesPens(sc style.Scope) []Pen {
	var colors []Pen
	for _, t := range seriesTones(sc) {
		colors = append(colors, PenFor(sc, t))
	}
	if len(colors) == 0 {
		colors = []Pen{{}}
	}
	// The shapes also differ from one series to the next, so that points can be
	// told apart by them alone.
	pens := make([]Pen, 0, len(colors)*numDashes)
	for d := range numDashes {
		for i, p := range colors {
			p.Dash, p.Shape = Dash(d), Shape((i+d)%numShapes) //nolint:gosec // few of them
			pens = append(pens, p)
		}
	}
	return pens
}

// seriesTones returns the tones of a chart's series, in order.
func seriesTones(sc style.Scope) []style.Tone {
	// In this order, neighbors have hues far apart with the terminal's 16
	// colors: blue, yellow, magenta, green, cyan and red.
	left := []style.Tone{style.Primary, style.Warning, style.Secondary, style.Success, style.Info}
	colorOf := func(t style.Tone) color.Color { return sc.ToneText(t).GetForeground() }
	mixable := blend.Mixable(blend.Tones(sc, left)...)
	var out []style.Tone
	var used []color.Color
	// apart returns how far t is from the nearest color used.
	apart := func(t style.Tone) float64 {
		d := math.Inf(1)
		for _, u := range used {
			switch {
			case mixable:
				d = min(d, style.Distance(colorOf(t), u))
			case blend.Same(colorOf(t), u):
				d = 0
			}
		}
		return d
	}
	take := func(t style.Tone) {
		if style.HasColor(colorOf(t)) && apart(t) >= tellApart {
			out, used = append(out, t), append(used, colorOf(t))
		}
	}
	for len(left) > 0 {
		next := 0
		if mixable && len(used) > 0 {
			for i := range left {
				if apart(left[i]) > apart(left[next]) {
					next = i
				}
			}
		}
		take(left[next])
		left = slices.Delete(left, next, next+1)
	}
	take(style.Danger)
	return out
}
