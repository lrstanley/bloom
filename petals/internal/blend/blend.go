// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package blend compares and mixes a theme's colors, such as for petals that
// draw gradients and moving light.
package blend

import (
	"image/color"
	"math"
	"sync"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Tones returns the text color of each of tones on sc.
func Tones(sc style.Scope, tones []style.Tone) []color.Color {
	out := make([]color.Color, len(tones))
	for i, t := range tones {
		out[i] = sc.ToneText(t).GetForeground()
	}
	return out
}

// PageOf returns the color of what sc draws on, or the theme's guess at it if
// the terminal draws it.
func PageOf(sc style.Scope) color.Color {
	if bg := sc.Fill().GetBackground(); style.HasColor(bg) {
		return bg
	}
	return sc.Theme().Palette().Page
}

// Mixable reports whether every one of cs is a color with a known value, so
// that it can be mixed with another. The terminal's 16 colors aren't,
// because the terminal decides what they look like.
func Mixable(cs ...color.Color) bool {
	for _, c := range cs {
		if !style.HasColor(c) {
			return false
		}
		switch c := c.(type) {
		case ansi.BasicColor:
			return false
		case ansi.IndexedColor:
			if c < 16 {
				return false
			}
		}
	}
	return true
}

// At returns the color at pos along stops, where pos goes from 0 to the
// last index. It's mixed from the stops on either side of pos, or is the
// nearest one if mixed is false.
func At(stops []color.Color, mixed bool, pos float64) color.Color {
	if !mixed {
		return stops[int(math.Round(pos))]
	}
	i := min(int(pos), len(stops)-2)
	return Mix(stops[i], stops[i+1], pos-float64(i))
}

// Along returns a function that gives the color at u along colors, where u
// goes from 0 to 1. The color is mixed from those on either side of u, or is
// the nearest of colors if they can't be mixed. It's nil if there are none.
func Along(colors []color.Color) func(u float64) color.Color {
	n := len(colors)
	mixed := Mixable(colors...)
	return func(u float64) color.Color {
		switch n {
		case 0:
			return nil
		case 1:
			return colors[0]
		}
		return At(colors, mixed, min(max(u, 0), 1)*float64(n-1))
	}
}

// Smoothstep eases k in and out, after limiting it to between 0 and 1.
func Smoothstep(k float64) float64 {
	k = min(max(k, 0), 1)
	return k * k * (3 - 2*k)
}

// mixSteps is how many colors a ramp from one color to another has.
const mixSteps = 32

// ramps caches the ramp between each pair of colors mixed so far, so each is
// computed once. There are few pairs, because the colors come from a theme.
var ramps struct {
	mu sync.Mutex
	m  map[[2]rgba][]color.Color
}

// rgba is a color's channels, as [color.Color.RGBA] returns them.
type rgba [4]uint32

func channels(c color.Color) rgba {
	r, g, b, a := c.RGBA()
	return rgba{r, g, b, a}
}

// Same reports whether a and b are the same color, or neither has a color
// (see [style.HasColor]).
func Same(a, b color.Color) bool {
	if !style.HasColor(a) || !style.HasColor(b) {
		return style.HasColor(a) == style.HasColor(b)
	}
	return channels(a) == channels(b)
}

// Apart reports whether a and b both have a color, and the colors differ, so
// that a fill of one shows on the other.
func Apart(a, b color.Color) bool {
	return style.HasColor(a) && style.HasColor(b) && !Same(a, b)
}

// Background returns the first of the backgrounds of sts that's a color, or nil.
func Background(sts ...*lipgloss.Style) color.Color {
	for _, st := range sts {
		if c := st.GetBackground(); style.HasColor(c) {
			return c
		}
	}
	return nil
}

// FillOf returns the color that fills the cells of st. In reverse video, that
// is its text color.
func FillOf(st lipgloss.Style) color.Color {
	if st.GetReverse() {
		return st.GetForeground()
	}
	return st.GetBackground()
}

// OnFill returns in, the style of text drawn on a fill, changed so that the
// fill has color c. c becomes the background of in, if it has one. If in
// uses reverse video, as with the terminal's 16 colors, c becomes the
// foreground instead, because reverse video draws that as the fill.
func OnFill(in lipgloss.Style, c color.Color) lipgloss.Style {
	switch {
	case !style.HasColor(c):
		return in
	case in.GetReverse():
		return in.Foreground(c)
	case style.HasColor(in.GetBackground()):
		return in.Background(c)
	}
	return in
}

// Mix returns the color that's t of the way from a to b. If either has no
// color, for example where colors aren't drawn, it returns b.
//
// It mixes with [lipgloss.Blend1D], which follows how colors are perceived.
// The colors between two bright colors therefore stay bright, rather than
// turning a muddy gray.
func Mix(a, b color.Color, t float64) color.Color {
	if !style.HasColor(a) || !style.HasColor(b) {
		return b
	}
	switch {
	case t <= 0:
		return a
	case t >= 1:
		return b
	}
	return Between(a, b).At(t)
}

// Steps are the colors on the way from one color to another.
type Steps []color.Color

// At returns the color that's t of the way, which is limited to between 0
// and 1.
func (s Steps) At(t float64) color.Color {
	return s[int(math.Round(min(max(t, 0), 1)*float64(len(s)-1)))]
}

// Between returns the colors from a to b that [Mix] picks from. It's for
// mixing the same two many times. Both must have a color.
func Between(a, b color.Color) Steps {
	key := [2]rgba{channels(a), channels(b)}
	ramps.mu.Lock()
	ramp, ok := ramps.m[key]
	if !ok {
		if len(ramps.m) >= 1024 {
			// Colors of themes no longer in use pile up, so start over.
			clear(ramps.m)
		}
		if ramps.m == nil {
			ramps.m = make(map[[2]rgba][]color.Color)
		}
		ramp = lipgloss.Blend1D(mixSteps, a, b)
		ramps.m[key] = ramp
	}
	ramps.mu.Unlock()
	return ramp
}

// Ink returns the color of text on bg that is on its way from color a to
// color b, with mixed being how far it is. That is mixed itself, unless bg
// lies between a and b, as when light text on a dark fill becomes dark text
// on a light one. The mix would then pass through bg and disappear, so Ink
// returns whichever of a and b is easier to read. All must be [Mixable].
func Ink(a, b, mixed, bg color.Color) color.Color {
	la, lb, l := luminance(a), luminance(b), luminance(bg)
	if (la > l) == (lb > l) {
		return mixed
	}
	if contrast(la, l) >= contrast(lb, l) {
		return a
	}
	return b
}

// Readable returns whichever of colors is easiest to read on bg. All must be
// [Mixable].
func Readable(bg color.Color, colors ...color.Color) color.Color {
	var best color.Color
	most, l := 0.0, luminance(bg)
	for _, c := range colors {
		if r := contrast(luminance(c), l); r > most {
			best, most = c, r
		}
	}
	return best
}

// legible is the least contrast of [Legible], that of WCAG for large text and lines.
const legible = 3

// Legible returns c as it is if it's easy to see on bg, and otherwise on its way to
// text, as far as it takes. All must be [Mixable].
func Legible(bg, c, text color.Color) color.Color {
	const steps = 8
	l := luminance(bg)
	for i := range steps {
		if m := Mix(c, text, float64(i)/steps); contrast(luminance(m), l) >= legible {
			return m
		}
	}
	return text
}

// luminance returns roughly how bright c is, from 0 to 1. It's the relative
// luminance of WCAG, with a gamma of 2 so that it's quick to compute.
func luminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	lin := func(v uint32) float64 { f := float64(v) / 0xffff; return f * f }
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// contrast returns the WCAG contrast ratio of two luminances.
func contrast(a, b float64) float64 { return (max(a, b) + 0.05) / (min(a, b) + 0.05) }
