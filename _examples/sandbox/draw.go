// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"math"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// sandShades is how many shades each of sand's hues has, so that a band of
// one hue looks grainy.
const sandShades = 3

// palette holds the colors of each material's shades. They are made once and
// stored as interface values, so that drawing a frame doesn't allocate one
// for every cell. The colors belong to the materials and don't come from the
// theme: sand sweeps the hues, and water is blue.
var palette = func() (p [steam + 1][]color.Color) {
	for h := range hues {
		for _, l := range [sandShades]float64{0.62, 0.55, 0.48} {
			p[sand] = append(p[sand], hsl(float64(h)/hues, 0.7, l))
		}
	}
	p[water] = rgbs(0x2f6fd0, 0x3a7be0, 0x356fc8, 0x4688e6, 0x2c66c0)
	p[stone] = rgbs(0x6e6a86, 0x625e78, 0x58546c)
	p[lava] = rgbs(0xff5a1f, 0xff7a1a, 0xe8401a, 0xffa424, 0xd03010)
	p[steam] = rgbs(0xc8cad8, 0xb4b6c6, 0xdcdde6)
	return p
}()

// shadesOf returns how many shades material m has.
func shadesOf(m material) int { return max(len(palette[m]), 1) }

// worldView draws a world with a [bloom.Pixmap], two pixels to a cell. Empty
// pixels are left alone, so that what is behind the world shows through. Here
// that is the panel's background. Without the timing, [bloom.Pixels] would do.
//
// A worldView draws at whatever size it is given, and has no natural size.
// Place it in a slot that sizes it, for example Fill.
type worldView struct {
	w     *world
	brush brush
	ghost color.Color    // the color of the brush's outline
	took  *time.Duration // set to how long Draw took, for the meters
}

// brush is the pointer's position over the world, in pixels. While shown is
// set, it is drawn as a ring of radius r.
type brush struct {
	x, y, r int
	shown   bool
}

var _ uv.Drawable = worldView{}

func (v worldView) Draw(scr uv.Screen, area uv.Rectangle) {
	start := time.Now()
	bloom.Pixmap{At: v.color}.Draw(scr, area)
	if v.took != nil {
		*v.took = time.Since(start)
	}
}

// color returns the color of the pixel at x, y. It returns nil for an empty
// pixel, unless the brush's ring covers it. It also returns nil for a pixel
// past the world's edge, as every pixel is before the world is first sized.
func (v worldView) color(x, y, _, _ int) color.Color {
	wd := v.w
	if x >= wd.w || y >= wd.h {
		return nil
	}
	if p := wd.px[y*wd.w+x]; p.mat != empty {
		return palette[p.mat][p.shade] // set keeps shade within the palette
	}
	if b := v.brush; b.shown {
		dx, dy := x-b.x, y-b.y
		if d := dx*dx + dy*dy; d <= b.r*b.r && d > (b.r-1)*(b.r-1) {
			return v.ghost
		}
	}
	return nil
}

// graphScale is the frame time at the top of the graph. A slower frame's bar
// is clipped to the graph's height, so that the scale never changes.
const graphScale = 4 * time.Millisecond

// graph draws the last frame times as bars, with the newest on the right. A
// bar's height runs from nothing at 0 to the graph's full height at
// graphScale.
//
// A gradient runs up the graph, from ramp's first color at the bottom to its
// last at the top. Each bar shows the part of the gradient it covers, so a
// slow frame's bar reaches the hotter colors.
type graph struct {
	samples []time.Duration // oldest first
	ramp    []color.Color   // bottom to top, made once
}

var _ bloom.Measurer = graph{}

// Measure asks for one column for each sample, and four rows. A cell holds
// eight levels of bar, so four rows give 32 levels. Given more rows, the
// graph draws taller bars.
func (g graph) Measure(avail bloom.Size) bloom.Size {
	return bloom.Size{W: min(avail.W, len(g.samples)), H: min(avail.H, 4)}
}

var eighths = [...]string{"", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

func (g graph) Draw(scr uv.Screen, area uv.Rectangle) {
	h := area.Dy()
	samples := g.samples[max(len(g.samples)-area.Dx(), 0):]
	x0 := area.Max.X - len(samples)
	cell := uv.Cell{Width: 1}
	for i, d := range samples {
		// Draw at least one level, so that a fast frame still shows.
		level := min(max(int(math.Round(float64(d)/float64(graphScale)*float64(h*8))), 1), h*8)
		for row := range h {
			n := min(max(level-row*8, 0), 8)
			if n == 0 {
				break
			}
			// A cell can have only one foreground color. Use the ramp's color
			// at the middle of the part of the bar in this cell.
			cell.Style.Fg = g.ramp[(16*row+n)*(len(g.ramp)-1)/(16*h)]
			cell.Content = eighths[n]
			scr.SetCell(x0+i, area.Max.Y-1-row, &cell)
		}
	}
}

// heat returns n colors for the frame time graph, from 0 to graphScale. They
// come from the theme's tones: success up to 1ms, warning at 2ms, halfway
// from warning to danger at 3ms, and danger at 4ms.
func heat(t *style.Theme, n int) []color.Color {
	g := t.Palette().Background
	good, warn, bad := g.Success.Text.Color, g.Warning.Text.Color, g.Danger.Text.Color
	return lipgloss.Blend1D(n, good, good, warn, lipgloss.Blend1D(3, warn, bad)[1], bad)
}

// hsl returns the color of hue h, saturation s, and lightness l, each from
// 0 to 1.
func hsl(h, s, l float64) color.Color {
	f := func(n float64) uint8 {
		k := math.Mod(n+h*12, 12)
		a := s * min(l, 1-l)
		return uint8(math.Round(255 * (l - a*max(-1, min(k-3, 9-k, 1)))))
	}
	return color.RGBA{R: f(0), G: f(8), B: f(4), A: 0xff}
}

// rgbs returns colors for hex values such as 0xff8800.
func rgbs(hex ...uint32) []color.Color {
	out := make([]color.Color, len(hex))
	for i, v := range hex {
		out[i] = color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff} //nolint:gosec // bytes of the value.
	}
	return out
}
