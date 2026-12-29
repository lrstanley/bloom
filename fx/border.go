// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package fx

import (
	"image/color"
	"math"

	"bloomfx.dev/bloom/canvas"
	uv "github.com/charmbracelet/ultraviolet"
)

// The effects in this file change only the cells around the edge of their
// surface. For a box's border effects, those cells are the box's border. The
// effects loop, and t is the phase, for example from anim.NewLoop. Each
// effect looks the same at t=0 and t=1, so the loop has no visible jump.

// perimeter calls fn for each shown cell around the edge of s, clockwise from
// the top-left corner. i is the cell's index along the edge, and n is the
// number of cells in the whole edge.
func perimeter(s *canvas.Surface, fn func(c *uv.Cell, i, n int)) {
	w, h := s.Width(), s.Height()
	if w <= 0 || h <= 0 {
		return
	}
	n := 2*(w+h) - 4
	switch {
	case h == 1:
		n = w
	case w == 1:
		n = h
	}
	visit := func(x, y, i int) {
		if s.Visible(x, y) {
			fn(s.Cell(x, y), i, n)
		}
	}
	for x := range w {
		visit(x, 0, x)
	}
	for y := 1; y < h; y++ {
		visit(w-1, y, w-1+y)
	}
	if w > 1 && h > 1 {
		for x := w - 2; x >= 0; x-- {
			visit(x, h-1, w+h-2+w-1-x)
		}
		for y := h - 2; y > 0; y-- {
			visit(0, y, 2*w+h-3+h-1-y)
		}
	}
}

// phase returns how far t is through its loop, from 0 up to but not
// including 1.
func phase(t float64) float64 { return t - math.Floor(t) }

// Chase colors a border with a gradient that rotates clockwise. The gradient
// goes from From to To and back. As t goes from 0 to 1, it travels by its own
// length, which is once around the edge unless Cycles is more than 1.
type Chase struct {
	// From and To are the colors of the gradient. A nil From means each
	// cell's own color, and a nil To means the terminal's foreground.
	From, To color.Color
	// Cycles is how many times the gradient repeats around the edge. Zero
	// means 1. More cycles make a ripple of narrower bands.
	Cycles int
}

// Apply implements [Effect].
func (e Chase) Apply(s *canvas.Surface, t float64) {
	to, cycles, at := e.To, float64(max(e.Cycles, 1)), phase(t)
	if to == nil {
		to = s.Env.Fg
	}
	perimeter(s, func(c *uv.Cell, i, n int) {
		from := e.From
		if from == nil {
			from = s.Fg(c)
		}
		k := cycles*float64(i)/float64(n) - at
		c.Style.Fg = s.Mix(from, to, 0.5-0.5*math.Cos(2*math.Pi*k))
	})
}

// Pulse moves the color of the whole edge toward Color and back as t goes
// from 0 to 1. Use it, for example, for a border that should draw attention.
type Pulse struct {
	// Color is the color the edge moves toward, which it reaches at t=0.5.
	// Nil means the terminal's foreground.
	Color color.Color
}

// Apply implements [Effect].
func (e Pulse) Apply(s *canvas.Surface, t float64) {
	to, f := e.Color, math.Sin(math.Pi*phase(t))
	if to == nil {
		to = s.Env.Fg
	}
	if f *= f; f <= 0 {
		return
	}
	perimeter(s, func(c *uv.Cell, _, _ int) {
		c.Style.Fg = s.Mix(s.Fg(c), to, f)
	})
}

// Comet sends a bright head with a fading tail once around the edge as t goes
// from 0 to 1. It travels clockwise from the top-left corner. Use it, for
// example, for a box that is busy.
type Comet struct {
	// Color is the color of the head. Nil means the terminal's foreground.
	Color color.Color
	// Length is how many cells the tail fades over, including the head. Zero
	// means 8.
	Length int
	// Lead is how many cells ahead of the head brighten as it nears them. Zero
	// means none, so the head moves a whole cell at a time. With 1 or more, it
	// glides from cell to cell. A head that moves a cell or more each frame,
	// such as at a low frame rate, needs a longer lead to look smooth.
	Lead int
}

// Apply implements [Effect].
func (e Comet) Apply(s *canvas.Surface, t float64) {
	to, length, at := e.Color, e.Length, phase(t)
	if to == nil {
		to = s.Env.Fg
	}
	if length <= 0 {
		length = 8
	}
	perimeter(s, func(c *uv.Cell, i, n int) {
		behind := math.Mod(at*float64(n)-float64(i)+float64(n), float64(n))
		k := 1 - behind/float64(min(length, n))
		if e.Lead > 0 {
			ahead := float64(n) - behind
			k = max(k, 1-ahead/float64(min(e.Lead, n)))
		}
		if k > 0 {
			c.Style.Fg = s.Mix(s.Fg(c), to, smoothstep(k))
		}
	})
}

// dashed maps each line glyph that has a dashed form to that form.
var dashed = map[string]string{"─": "╌", "━": "╍", "│": "╎", "┃": "╏"}

// March draws the edge as marching ants: runs of its line glyphs alternate
// with runs of dashed ones. As t goes from 0 to 1, the runs travel clockwise
// by the length of one plain and one dashed run. Corners are left as they
// are, and so are glyphs with no dashed form, such as double lines.
type March struct {
	// Length is how many cells each run takes. Zero means 2.
	Length int
}

// Apply implements [Effect].
func (e March) Apply(s *canvas.Surface, t float64) {
	length := e.Length
	if length <= 0 {
		length = 2
	}
	period := 2 * length
	shift := int(phase(t) * float64(period))
	perimeter(s, func(c *uv.Cell, i, _ int) {
		if ((i-shift)%period+period)%period < length {
			return
		}
		if d, ok := dashed[c.Content]; ok {
			c.Content = d
		}
	})
}
