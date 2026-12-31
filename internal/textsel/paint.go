// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package textsel

import (
	"image"
	"image/color"
	"math"

	"bloomfx.dev/bloom/canvas"
	uv "github.com/charmbracelet/ultraviolet"
)

const (
	// minContrast is the lowest contrast, as WCAG measures it, at which a
	// selected cell keeps its own foreground against the selection's
	// background.
	minContrast = 3
	// selectionTint is how far the default selection background is from the
	// terminal's default background toward its default foreground.
	selectionTint = 0.3
)

// Style is how selected cells are drawn. With Set, a cell takes the
// foreground and background that are not nil, and the attributes. Without
// Set, a cell gets a background between the terminal's default background
// and foreground.
type Style struct {
	Set       bool
	Fg, Bg    color.Color
	Attrs     uint8
	Underline bool
	Reverse   bool
}

// NewStyle returns the Style that draws selected cells as c, or the default
// Style when set is false.
func NewStyle(c uv.Style, set bool) Style {
	s := Style{Set: set}
	if !set {
		return s
	}
	s.Fg, s.Bg, s.Attrs = c.Fg, c.Bg, c.Attrs&^uv.AttrReverse
	s.Underline, s.Reverse = c.Underline != 0, c.Attrs&uv.AttrReverse != 0
	return s
}

// Painter draws cells as selected, in Style. Its methods take the default
// colors of the terminal from an env, and mix colors with a mixer.
type Painter struct {
	Style Style
	// NoColor is set for a terminal without colors. Selected cells are then
	// reversed, unless Style has attributes that tell them apart.
	NoColor bool
	memo    readMemo
}

// Highlight draws cell c as selected.
func (p *Painter) Highlight(c *uv.Cell, env *canvas.Env, mixer *canvas.Mixer) {
	s := &p.Style
	c.Style.Attrs &^= uv.AttrReverse
	bare := p.NoColor && s.Attrs == 0 && !s.Underline
	if bare || s.Reverse && s.Fg == nil && s.Bg == nil {
		c.Style.Attrs |= uv.AttrReverse | s.Attrs
		return
	}
	switch {
	case s.Bg != nil:
		c.Style.Bg = s.Bg
	case !s.Set:
		c.Style.Bg = mixer.Mix(env.Bg, env.Fg, selectionTint)
	}
	c.Style.Attrs |= s.Attrs
	if s.Underline {
		c.Style.Underline = uv.UnderlineSingle
	}
	if s.Fg != nil {
		c.Style.Fg = s.Fg
		return
	}
	p.readable(c, env)
}

// readable replaces the foreground of cell c when it is hard to read on the
// cell's background. The new foreground is the terminal's default foreground
// or background, whichever reads better.
func (p *Painter) readable(c *uv.Cell, env *canvas.Env) {
	fg, bg := c.Style.Fg, c.Style.Bg
	if fg == nil {
		fg = env.Fg
	}
	if bg == nil {
		bg = env.Bg
	}
	m := &p.memo
	key := [4][4]uint32{rgbaOf(fg), rgbaOf(bg), rgbaOf(env.Fg), rgbaOf(env.Bg)}
	if !m.ok || m.key != key {
		m.key, m.ok, m.swap = key, true, readKeep
		if Contrast(fg, bg) < minContrast {
			m.swap = readFg
			if Contrast(env.Bg, bg) > Contrast(env.Fg, bg) {
				m.swap = readBg
			}
		}
	}
	switch m.swap {
	case readFg:
		c.Style.Fg = env.Fg
	case readBg:
		c.Style.Fg = env.Bg
	case readKeep:
	}
}

// readMemo keeps what [Painter.readable] decided for the colors it was last
// given. Working out contrast is slow, and the cells of a selection tend to
// share their colors.
type readMemo struct {
	key  [4][4]uint32 // the cell's foreground and background, then the terminal's
	swap readSwap
	ok   bool
}

// readSwap is the foreground [Painter.readable] gives a cell.
type readSwap uint8

const (
	readKeep readSwap = iota // the cell's own foreground
	readFg                   // the terminal's foreground
	readBg                   // the terminal's background
)

func rgbaOf(c color.Color) [4]uint32 {
	r, g, b, a := c.RGBA()
	return [4]uint32{r, g, b, a}
}

// Flash draws cell c, at position at, as part of a band that sweeps
// diagonally across area, from its top-left to its bottom-right. t is the
// progress of the sweep, from 0 to 1. A cell under the band is drawn as
// selected, fading out to either side. It is used for example over text that
// was just copied.
func (p *Painter) Flash(c *uv.Cell, at image.Point, t float64, area image.Rectangle, env *canvas.Env, mixer *canvas.Mixer) {
	// A cell is about twice as tall as it is wide. A row therefore counts as
	// two columns, so that the band leans at 45 degrees.
	diagonal := func(p image.Point) float64 { return float64(p.X + 2*p.Y) }
	start, end := diagonal(area.Min), diagonal(area.Max.Sub(image.Pt(1, 1)))
	width := max((end-start)/4, 4)
	center := start - width + t*(end-start+2*width)
	k := 1 - math.Abs(diagonal(at)-center)/width
	if k <= 0 {
		return
	}
	plain := c.Style
	p.Highlight(c, env, mixer)
	if k >= 0.5 {
		return
	}
	// At the band's edges, blend the background back to the cell's own.
	from, to := plain.Bg, c.Style.Bg
	if from == nil {
		from = env.Bg
	}
	if to == nil {
		to = env.Bg
	}
	c.Style = plain
	c.Style.Bg = mixer.Mix(from, to, k*2)
	p.readable(c, env)
}
