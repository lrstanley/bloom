// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"image/color"
	"math"
	"sync"

	"github.com/charmbracelet/x/ansi"
)

// rgb is an opaque color in sRGB, with each channel from 0 to 1. The deriver
// works in rgb but mixes colors in OKLab, so that a mix halfway between two
// colors looks halfway between them.
type rgb struct{ r, g, b float64 }

// black and white are the ends of the lightness scale.
var (
	black = rgb{}
	white = rgb{1, 1, 1}
)

// rgbOf converts c, ignoring its alpha. A nil or fully transparent color
// is black.
func rgbOf(c color.Color) rgb {
	if c == nil {
		return black
	}
	r, g, b, a := c.RGBA()
	if a == 0 {
		return black
	}
	// Undo the premultiplied alpha, so that a translucent color keeps
	// its hue.
	return rgb{float64(r) / float64(a), float64(g) / float64(a), float64(b) / float64(a)}
}

// RGBA implements [color.Color].
func (c rgb) RGBA() (r, g, b, a uint32) {
	return uint32(math.Round(clamp01(c.r) * 0xffff)), uint32(math.Round(clamp01(c.g) * 0xffff)),
		uint32(math.Round(clamp01(c.b) * 0xffff)), 0xffff
}

// color returns c as a color for a style. It has 8 bits per channel, as the
// terminal draws it.
func (c rgb) color() color.Color {
	return color.RGBA{R: to8(c.r), G: to8(c.g), B: to8(c.b), A: 0xff}
}

func to8(v float64) uint8 { return uint8(math.Round(clamp01(v) * 0xff)) }

func clamp01(v float64) float64 { return min(max(v, 0), 1) }

func toLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func fromLinear(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// lab is a color in OKLab. l is the lightness, and a and b are the two axes
// that give the hue.
type lab struct{ l, a, b float64 }

func (c rgb) lab() lab { return c.light().lab() }

// light is a color as amounts of red, green and blue light.
type light [3]float64

func (c rgb) light() light { return light{toLinear(c.r), toLinear(c.g), toLinear(c.b)} }

func (c light) lab() lab {
	r, g, b := c[0], c[1], c[2]
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return lab{
		l: 0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		a: 1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		b: 0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

func (o lab) rgb() rgb {
	l := o.l + 0.3963377774*o.a + 0.2158037573*o.b
	m := o.l - 0.1055613458*o.a - 0.0638541728*o.b
	s := o.l - 0.0894841775*o.a - 1.2914855480*o.b
	l, m, s = l*l*l, m*m*m, s*s*s
	return rgb{
		r: clamp01(fromLinear(+4.0767416621*l - 3.3077115913*m + 0.2309699292*s)),
		g: clamp01(fromLinear(-1.2684380046*l + 2.6097574011*m - 0.3413193965*s)),
		b: clamp01(fromLinear(-0.0041960863*l - 0.7034186147*m + 1.7076147010*s)),
	}
}

// chroma returns how colorful c is, in OKLCh. It is about 0 for a gray.
func (c rgb) chroma() float64 {
	o := c.lab()
	return math.Hypot(o.a, o.b)
}

// mix returns c moved t of the way to o, in OKLab.
func (c rgb) mix(o rgb, t float64) rgb {
	switch {
	case t <= 0:
		return c
	case t >= 1:
		return o
	}
	a, b := c.lab(), o.lab()
	return lab{l: a.l + (b.l-a.l)*t, a: a.a + (b.a-a.a)*t, b: a.b + (b.b-a.b)*t}.rgb()
}

// distance returns how different c and o look, as their distance in OKLab.
func (c rgb) distance(o rgb) float64 { return c.lab().distance(o.lab()) }

func (o lab) distance(p lab) float64 {
	return math.Sqrt((o.l-p.l)*(o.l-p.l) + (o.a-p.a)*(o.a-p.a) + (o.b-p.b)*(o.b-p.b))
}

// colorBlind turns light into what someone sees of it without cones for red,
// and without those for green. They're from Machado, Oliveira and Fernandes,
// 2009.
var colorBlind = [2][3]light{
	{
		{0.152286, 1.052583, -0.204868},
		{0.114503, 0.786281, 0.099216},
		{-0.003882, -0.048116, 1.051998},
	},
	{
		{0.367322, 0.860646, -0.227968},
		{0.280085, 0.672501, 0.047413},
		{-0.011820, 0.042940, 0.968881},
	},
}

// through returns c as seen through m, one of colorBlind.
func (c light) through(m [3]light) (out light) {
	for i, row := range m {
		out[i] = row[0]*c[0] + row[1]*c[1] + row[2]*c[2]
	}
	return out
}

// Distance returns how different a and b look, from 0 for the same color to 1
// for black and white. It's their distance in OKLab, or that of how they look to
// someone who can't tell red from green, if it's less. Below about 0.08, people
// start to mix up the colors of small things, such as the lines of a chart.
//
// The terminal decides what its 16 colors look like, so for those it's a guess.
// Alpha is ignored, and a color that [HasColor] is false for counts as black.
func Distance(a, b color.Color) float64 {
	p, q := rgbOf(a).light(), rgbOf(b).light()
	d := p.lab().distance(q.lab())
	for _, m := range colorBlind {
		d = min(d, p.through(m).lab().distance(q.through(m).lab()))
	}
	return d
}

// Readable returns fg, or if text in fg would be hard to read on bg, the color
// nearest to it that isn't: fg mixed with as little white or black as it takes.
// ratio is the WCAG contrast to reach, from 1 to 21. 4.5 is enough for text, and
// 3 for text that says little, such as a line number. If no color has that much
// contrast on bg, it returns the one with the most.
//
// Use it for colors that a theme didn't choose for the background they're drawn
// on, such as those of a syntax highlighter on a marked line. The terminal
// decides what its 16 colors look like, so one of those is returned as it is,
// as is fg if [HasColor] is false for either.
func Readable(fg, bg color.Color, ratio float64) color.Color {
	if !HasColor(fg) || !HasColor(bg) || basicColor(fg) || basicColor(bg) {
		return fg
	}
	f, b := rgbOf(fg), rgbOf(bg)
	if f.contrast(b) >= ratio {
		return fg
	}
	to := white
	if black.contrast(b) > to.contrast(b) {
		to = black
	}
	lo, hi := 0.0, 1.0
	for range 12 {
		// As it will be drawn, which can be a little less than before rounding.
		if mid := (lo + hi) / 2; rgbOf(f.mix(to, mid).color()).contrast(b) >= ratio {
			hi = mid
		} else {
			lo = mid
		}
	}
	return f.mix(to, hi).color()
}

// basicColor reports whether c is one of the terminal's 16 colors.
func basicColor(c color.Color) bool {
	_, ok := slotOfColor(c)
	return ok
}

// luminance returns c's relative luminance, as WCAG defines it.
func (c rgb) luminance() float64 {
	return 0.2126*toLinear(c.r) + 0.7152*toLinear(c.g) + 0.0722*toLinear(c.b)
}

// contrast returns the WCAG contrast ratio between c and o, from 1 to 21.
func (c rgb) contrast(o rgb) float64 {
	return contrastOf(c.luminance(), o.luminance())
}

// contrastOf returns the WCAG contrast ratio between two relative luminances.
func contrastOf(x, y float64) float64 {
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// dark reports whether c is a dark color, which light text is readable on.
func (c rgb) dark() bool { return c.luminance() < 0.18 }

// guard returns c with its lightness changed until its contrast with under
// is at least ratio. The hue is kept. The lightness moves away from under
// first, and then the other way if there isn't enough room. A color that
// already passes is returned as is. If neither way reaches ratio, the result
// is black or white, whichever has the most contrast.
func (c rgb) guard(under rgb, ratio float64) rgb {
	if ratio <= 0 || c.contrast(under) >= ratio {
		return c
	}
	dir := 1.0
	if !under.dark() {
		dir = -1
	}
	for _, dir := range [2]float64{dir, -dir} {
		if out, ok := c.walk(under, ratio, dir); ok {
			return out
		}
	}
	if black.contrast(under) > white.contrast(under) {
		return black
	}
	return white
}

// walk returns c with its lightness moved in direction dir until its contrast
// with under is at least ratio, or false if it never is.
func (c rgb) walk(under rgb, ratio, dir float64) (rgb, bool) {
	o := c.lab()
	for range 100 {
		o.l += dir * 0.01
		if o.l < 0 || o.l > 1 {
			break
		}
		if out := o.rgb(); out.contrast(under) >= ratio {
			return out, true
		}
	}
	return rgb{}, false
}

// readable returns c mixed with the color toward, by a share of at most t.
// It uses a smaller share if text would otherwise fall below a contrast of
// ratio on the result, and returns c if no share works.
func (c rgb) readable(toward, text rgb, t, ratio float64) rgb {
	for ; t > 0.005; t -= 0.01 {
		if out := c.mix(toward, t); text.contrast(out) >= ratio {
			return out
		}
	}
	return c
}

// same reports whether a and b are drawn the same. They are if both are nil,
// the terminal's default, or if both are the same color.
func same(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

// index256 returns the color of the 256-color palette that looks closest to
// c. Only the palette's 240 fixed colors are used, because the first 16 are
// whatever the terminal makes them.
//
// Colors are compared in OKLab. A dark gray-blue then stays a gray, where a
// match by RGB can turn it navy. c is first rounded to 8 bits per channel,
// as a palette stores it, so that a color gives the same result before and
// after it is stored.
func index256(c rgb) ansi.IndexedColor {
	want := rgbOf(c.color()).lab()
	best, bestD := 16, math.Inf(1)
	for i, o := range colors256() {
		d := (want.l-o.l)*(want.l-o.l) + (want.a-o.a)*(want.a-o.a) + (want.b-o.b)*(want.b-o.b)
		if d < bestD {
			best, bestD = i+16, d
		}
	}
	return ansi.IndexedColor(best) //nolint:gosec // 16-255
}

// index256On is index256 for something drawn on under. If the closest color has
// less contrast with under than ratio, it returns the closest one that has
// enough, or the one with the most contrast if none has.
//
// That one is chosen by its hue more than its lightness, as [rgb.guard] does.
// Red text that has to be darker then becomes a dark red, and not the olive that
// is as far from it.
func index256On(c, under rgb, ratio float64) ansi.IndexedColor {
	const lightness = 0.2 // how much a difference in lightness counts
	best := index256(c)
	lum := under.luminance()
	if contrastOf(colors256()[best-16].lum, lum) >= ratio {
		return best
	}
	if most := max(contrastOf(0, lum), contrastOf(1, lum)); most < ratio {
		ratio = most - 1e-9 // black's or white's, which are both in the palette
	}
	want, bestD := rgbOf(c.color()).lab(), math.Inf(1)
	for i, o := range colors256() {
		d := lightness*(want.l-o.l)*(want.l-o.l) + (want.a-o.a)*(want.a-o.a) + (want.b-o.b)*(want.b-o.b)
		if d < bestD && contrastOf(o.lum, lum) >= ratio {
			best, bestD = ansi.IndexedColor(i+16), d //nolint:gosec // 16-255
		}
	}
	return best
}

// fixed256 is one of the fixed colors of the 256-color palette, in OKLab, with
// its relative luminance.
type fixed256 struct {
	lab

	lum float64
}

// colors256 holds colors 16 to 255 of the 256-color palette. They are the
// 6×6×6 cube followed by the gray ramp.
var colors256 = sync.OnceValue(func() *[240]fixed256 {
	var out [240]fixed256
	for i := range out {
		c := rgbOf(ansi.IndexedColor(i + 16)) //nolint:gosec // 16-255
		out[i] = fixed256{c.lab(), c.luminance()}
	}
	return &out
})
