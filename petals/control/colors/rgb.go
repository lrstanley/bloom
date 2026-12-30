// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// errHex is the error of text that isn't a color.
var errHex = errors.New("not a color such as #ff6f91")

// RGB is a color with 8 bits for each of red, green and blue. It's
// a [color.Color], so it can be given to a style as it is.
type RGB struct{ R, G, B uint8 }

var _ color.Color = RGB{}

// Of returns c as an RGB, without its transparency. One of the terminal's 16
// colors has the value that xterm gives it, which isn't always what the terminal
// shows.
func Of(c color.Color) RGB {
	n, _ := color.NRGBAModel.Convert(c).(color.NRGBA)
	return RGB{n.R, n.G, n.B}
}

// Parse reads a color in hexadecimal, such as #ff6f91, or #f69 for #ff6699. The
// "#" can be left out.
func Parse(s string) (RGB, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = s[:1] + s[:1] + s[1:2] + s[1:2] + s[2:] + s[2:]
	}
	n, err := strconv.ParseUint(s, 16, 24)
	if len(s) != 6 || err != nil {
		return RGB{}, errHex
	}
	return RGB{uint8(n >> 16), uint8(n >> 8), uint8(n)}, nil //nolint:gosec // each keeps its own 8 bits
}

// RGBA implements [color.Color].
func (c RGB) RGBA() (r, g, b, a uint32) {
	return uint32(c.R) * 0x101, uint32(c.G) * 0x101, uint32(c.B) * 0x101, 0xffff
}

// String returns the color in hexadecimal, such as "#ff6f91".
func (c RGB) String() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// linear returns the light of channel v, from 0 to 1.
func linear(v uint8) float64 {
	f := float64(v) / 255
	if f <= 0.04045 {
		return f / 12.92
	}
	return math.Pow((f+0.055)/1.055, 2.4)
}

// luminance returns the relative luminance of the color, as WCAG defines it, from
// 0 to 1.
func (c RGB) luminance() float64 {
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

// Contrast returns the contrast ratio of a and b, as WCAG defines it. It goes from
// 1, for the same color, to 21, for black and white. Text needs 4.5 to be readable
// (AA), or 3 if it's large, and 7 to be easy to read (AAA).
func Contrast(a, b RGB) float64 {
	la, lb := a.luminance(), b.luminance()
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// oklab returns the color in OKLab, where the distance between two colors is how
// different they look.
func (c RGB) oklab() [3]float64 {
	r, g, b := linear(c.R), linear(c.G), linear(c.B)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return [3]float64{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// deltaE returns how different a and b look, from 0 to 100 for black and white.
// Below 2, they look the same. It isn't bloom's style.Distance, which is for telling
// colors apart, and so finds a red and a gray alike because some people do.
func deltaE(a, b RGB) float64 {
	p, q := a.oklab(), b.oklab()
	return 100 * math.Hypot(math.Hypot(p[0]-q[0], p[1]-q[1]), p[2]-q[2])
}

// ink returns black or white, whichever is easier to read on c.
func (c RGB) ink() RGB {
	white := RGB{255, 255, 255}
	if Contrast(c, white) >= Contrast(c, RGB{}) {
		return white
	}
	return RGB{}
}

// gray returns the gray that's as bright as c.
func (c RGB) gray() RGB {
	v := uint8(math.Round(0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)))
	return RGB{v, v, v}
}

// hsv is a color by its hue, from 0 to 360, and its saturation and value, from 0
// to 1. A picker keeps its color as one, because an RGB forgets the hue of a gray,
// and the saturation of black.
type hsv struct{ h, s, v float64 }

func (x hsv) rgb() RGB {
	h := math.Mod(x.h, 360) / 60
	channel := func(n float64) uint8 {
		k := math.Mod(n+h, 6)
		return uint8(math.Round(255 * x.v * (1 - x.s*max(0, min(k, 4-k, 1)))))
	}
	return RGB{channel(5), channel(3), channel(1)}
}

// hsv returns the color by its hue. A color without a hue or a saturation takes
// that of was.
func (c RGB) hsv(was hsv) hsv {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	d := hi - lo
	switch {
	case hi == 0:
		return hsv{was.h, was.s, 0}
	case d == 0:
		return hsv{was.h, 0, hi}
	}
	var h float64
	switch hi {
	case r:
		h = math.Mod((g-b)/d+6, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return hsv{60 * h, d / hi, hi}
}

// hsl returns the saturation and the lightness of HSL, from 0 to 1. The hue is
// the same.
func (x hsv) hsl() (s, l float64) {
	l = x.v * (1 - x.s/2)
	if l <= 0 || l >= 1 {
		return 0, l
	}
	return (x.v - l) / min(l, 1-l), l
}

// fromHSL returns the color with hue h, and with the saturation and the lightness
// of HSL.
func fromHSL(h, s, l float64) hsv {
	v := l + s*min(l, 1-l)
	if v == 0 {
		return hsv{h: h}
	}
	return hsv{h, 2 * (1 - l/v), v}
}

// ansiNames are the names of the terminal's 16 colors.
var ansiNames = [...]string{
	"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
	"bright black", "bright red", "bright green", "bright yellow",
	"bright blue", "bright magenta", "bright cyan", "bright white",
}

// degraded is what a color becomes where there are fewer of them.
type degraded struct {
	depth string
	color color.Color
	name  string // with how far off it is
	about string // says the same in words
}

// degrade returns what c becomes with 256 colors and with 16. It's converted as
// Bubble Tea does it.
func (c RGB) degrade() [2]degraded {
	as := func(depth, name string, to color.Color) degraded {
		shown := Of(to)
		off := deltaE(c, shown)
		return degraded{
			depth, to, fmt.Sprintf("%s ΔE %.0f", name, off),
			fmt.Sprintf("%s with %s colors, and %.1f of 100 off", shown, depth, off),
		}
	}
	of256, of16 := ansi.Convert256(c), ansi.Convert16(c)
	return [2]degraded{
		as("256", "ansi "+strconv.Itoa(int(of256)), of256),
		as("16", ansiNames[of16], of16),
	}
}

// shades are what stands in for a color where there are none, from the darkest to
// the brightest.
var shades = [...]string{" ", "░", "▒", "▓", "█"}

// shade returns the one of shades that's as bright as c.
func (c RGB) shade() string {
	return shades[int(math.Round(float64(c.gray().R)/255*float64(len(shades)-1)))]
}

// swatch returns n cells of c. Without colors, they're its shade, or the darkest
// one that shows.
func (c RGB) swatch(n int, colorless bool) string {
	if colorless {
		s := c.shade()
		if s == shades[0] {
			s = shades[1]
		}
		return strings.Repeat(s, n)
	}
	return lipgloss.NewStyle().Foreground(c).Render(strings.Repeat("█", n))
}
