// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour

import (
	"image"
	"image/color"
	"strings"

	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/petals/internal/redraw"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// light is the backdrop of a callout. It dims the page except for the target of
// the step, and draws a ring around that.
type light struct {
	// from and to are the targets of the last step and of this one, in frame
	// coordinates, and at is how far the light has moved between them. An empty
	// one lights nothing.
	from, to image.Rectangle
	at       float64

	dim   float64
	soft  int
	faint bool
	ring  lipgloss.Border
	line  color.Color // of the ring, or nil without color
}

// still reports whether the light has nowhere to move, or has got there.
func (l light) still() bool { return l.at >= 1 || l.from.Empty() || l.to.Empty() }

// target returns the rectangle the light is on, which can be between two targets.
func (l light) target() image.Rectangle {
	if l.still() {
		return l.to
	}
	return redraw.Between(l.from, l.to, l.at)
}

// Apply implements [fx.Effect].
func (l light) Apply(s *canvas.Surface, t float64) {
	lit := l.around(s, l.to)
	still := l.still()
	if !still {
		lit = redraw.Between(l.around(s, l.from), lit, l.at)
	}
	if l.dim > 0 { // zero is the default of the spotlight
		fx.Spotlight{Rect: lit, Amount: l.dim, Soft: l.soft}.Apply(s, t)
	}
	// What can't fade in shows from halfway.
	if t < 0.5 {
		return
	}
	in := lit.Sub(s.Rect().Min)
	if l.faint {
		for p, c := range s.Cells() {
			if !p.In(in) {
				c.Style.Attrs = c.Style.Attrs&^uv.AttrBold | uv.AttrFaint
			}
		}
	}
	if l.ring != (lipgloss.Border{}) && !lit.Empty() {
		l.draw(s, in, still && lit == l.to, 2*t-1)
	}
}

// around returns the area to light for target r. That's r with the ring around
// it, unless the ring is drawn on the border of r.
func (l light) around(s *canvas.Surface, r image.Rectangle) image.Rectangle {
	if r.Empty() || l.ring == (lipgloss.Border{}) || bordered(s, r.Sub(s.Rect().Min)) {
		return r
	}
	return r.Inset(-1)
}

// draw draws the ring at the edge of r, faded in to t. If own is set, the target
// has a border there. What's on that, such as a title, stays.
func (l light) draw(s *canvas.Surface, r image.Rectangle, own bool, t float64) {
	put := func(x, y int, glyph, line string) {
		if x < 0 || y < 0 || x >= s.Width() || y >= s.Height() || !s.Visible(x, y) {
			return
		}
		c := s.Cell(x, y)
		if c == nil || c.Width != 1 {
			return
		}
		switch {
		case !own:
			c.Style.Attrs, c.Style.Underline, c.Link = 0, 0, uv.Link{}
			c.Content = glyph
		case isOneOf(c.Content, line):
			c.Content = glyph
		case !isLine(c.Content):
			return
		}
		if l.line == nil {
			c.Style.Attrs |= uv.AttrBold
			return
		}
		c.Style.Fg = s.Mix(s.Bg(c), l.line, t)
	}
	x0, y0, x1, y1 := r.Min.X, r.Min.Y, r.Max.X-1, r.Max.Y-1
	for x := x0 + 1; x < x1; x++ {
		put(x, y0, l.ring.Top, flat)
		put(x, y1, l.ring.Bottom, flat)
	}
	for y := y0 + 1; y < y1; y++ {
		put(x0, y, l.ring.Left, upright)
		put(x1, y, l.ring.Right, upright)
	}
	put(x0, y0, l.ring.TopLeft, corners)
	put(x1, y0, l.ring.TopRight, corners)
	put(x0, y1, l.ring.BottomLeft, corners)
	put(x1, y1, l.ring.BottomRight, corners)
}

// The glyphs of a border that the ring can take the place of.
const (
	flat    = "─━═╌╍┄┅┈┉"
	upright = "│┃║╎╏┆┇┊┋"
	corners = "┌┐└┘┏┓┗┛╔╗╚╝╭╮╰╯"
)

// isOneOf reports whether glyph is one of those of set.
func isOneOf(glyph, set string) bool { return glyph != "" && strings.Contains(set, glyph) }

// isLine reports whether glyph is part of a line, such as a tee.
func isLine(glyph string) bool {
	for _, r := range glyph {
		return r >= '─' && r <= '╿'
	}
	return false
}

// bordered reports whether what's at r has a border, going by its corners.
func bordered(s *canvas.Surface, r image.Rectangle) bool {
	if r.Dx() < 2 || r.Dy() < 2 {
		return false
	}
	for _, p := range [...]image.Point{r.Min, {r.Max.X - 1, r.Min.Y}, {r.Min.X, r.Max.Y - 1}, r.Max.Sub(image.Pt(1, 1))} {
		if !p.In(image.Rect(0, 0, s.Width(), s.Height())) {
			return false
		}
		if c := s.Cell(p.X, p.Y); c == nil || !isOneOf(c.Content, corners) {
			return false
		}
	}
	return true
}
