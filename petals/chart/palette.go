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

// tellApart is how far apart the colors of two series are at least, as
// [distance] measures it. It's about where people start to mix them up.
const tellApart = 8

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
				d = min(d, distance(colorOf(t), u))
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

// These turn colors into how someone without red or green cones sees them.
// They're from Machado, Oliveira and Fernandes, 2009.
var (
	protan = [9]float64{
		0.152286, 1.052583, -0.204868,
		0.114503, 0.786281, 0.099216,
		-0.003882, -0.048116, 1.051998,
	}
	deutan = [9]float64{
		0.367322, 0.860646, -0.227968,
		0.280085, 0.672501, 0.047413,
		-0.011820, 0.042940, 0.968881,
	}
)

// distance returns how different a and b look, from 0 to about 100. For people
// who are color-blind, it's how different they look to them, if that's less.
func distance(a, b color.Color) float64 {
	p, q := linear(a), linear(b)
	return min(labDistance(p, q),
		labDistance(times(protan, p), times(protan, q)),
		labDistance(times(deutan, p), times(deutan, q)))
}

// linear returns the channels of c as amounts of light.
func linear(c color.Color) [3]float64 {
	r, g, b, _ := c.RGBA()
	var out [3]float64
	for i, v := range [3]uint32{r, g, b} {
		if f := float64(v) / 0xffff; f <= 0.04045 {
			out[i] = f / 12.92
		} else {
			out[i] = math.Pow((f+0.055)/1.055, 2.4)
		}
	}
	return out
}

func times(m [9]float64, v [3]float64) [3]float64 {
	var out [3]float64
	for i := range out {
		out[i] = m[3*i]*v[0] + m[3*i+1]*v[1] + m[3*i+2]*v[2]
	}
	return out
}

// labDistance returns 100 times the distance of two colors in OKLab.
func labDistance(p, q [3]float64) float64 {
	a, b := oklab(p), oklab(q)
	return 100 * math.Hypot(math.Hypot(a[0]-b[0], a[1]-b[1]), a[2]-b[2])
}

func oklab(c [3]float64) [3]float64 {
	lms := times([9]float64{
		0.4122214708, 0.5363325363, 0.0514459929,
		0.2119034982, 0.6806995451, 0.1073969566,
		0.0883024619, 0.2817188376, 0.6299787005,
	}, c)
	for i, v := range lms {
		lms[i] = math.Cbrt(v)
	}
	return times([9]float64{
		0.2104542553, 0.7936177850, -0.0040720468,
		1.9779984951, -2.4285922050, 0.4505937099,
		0.0259040371, 0.7827717662, -0.8086757660,
	}, lms)
}
