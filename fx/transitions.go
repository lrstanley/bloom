// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package fx

import (
	"cmp"
	"image"

	"bloomfx.dev/bloom/canvas"
)

// Fade crossfades a node in over the frame beneath it. At t=0 the node looks
// exactly like what is beneath it.
//
// Backgrounds blend from the one beneath to the node's own. Until t=0.5, each
// cell shows the glyph beneath, fading out into that background. After that,
// it shows the node's own glyph, fading in. Half of a wide glyph can't show, so
// where only part of one is beneath, the cells are blank until then. An emoji
// has its own colors, which don't fade, so it appears at t=0.5.
//
// A cell with no background of its own is left without one. It therefore
// stays on the background beneath, or on the terminal's own, translucent
// or not.
type Fade struct{}

// Apply implements [Effect].
func (Fade) Apply(s *canvas.Surface, t float64) {
	if t >= 1 {
		return
	}
	for at, c := range s.Cells() {
		under := s.Under(at.X, at.Y)
		if t < 0.5 && c.Width > 1 && (under == nil || under.Width != c.Width) {
			// Take the glyph apart, for each of its cells to show what's
			// beneath it. The loop comes to the others next.
			blank := *c
			blank.Content, blank.Width = " ", 1
			s.Set(at.X, at.Y, &blank)
		}
		// Only the first cell of a wide glyph has its background.
		behind := under
		for x := at.X - 1; behind != nil && behind.Width == 0; x-- {
			behind = s.Under(x, at.Y)
		}
		bg := s.Bg(behind)
		if c.Style.Bg != nil {
			bg = s.Mix(bg, c.Style.Bg, t)
			c.Style.Bg = bg
		}
		if t < 0.5 && under != nil && under.Width > 0 && under.Width == c.Width {
			c.Content, c.Link = under.Content, under.Link
			c.Style.Attrs, c.Style.Underline = under.Style.Attrs, under.Style.Underline
			c.Style.Fg = s.Mix(s.Fg(under), bg, 2*t)
		} else {
			c.Style.Fg = s.Mix(bg, s.Fg(c), max(2*t-1, 0))
		}
	}
}

// Slide moves a node in from a side or corner. By default it comes from
// beyond the edge of its viewport, for example a dialog rising from the
// bottom of the screen. With Cells, it comes from only a few cells away, for
// example a toast nudged in from the edge it sits on.
type Slide struct {
	// From is where the node comes from. The zero value is Bottom.
	From Direction
	// Cells is how many cells away the node starts, on each axis it moves
	// along. Zero means it starts beyond the viewport.
	Cells int
}

// Apply implements [Effect].
func (e Slide) Apply(s *canvas.Surface, t float64) {
	if t >= 1 {
		return
	}
	r, vp := s.Rect(), s.Viewport
	// dx and dy point away from the side or corner the node comes from, so
	// its starting offset is the opposite way.
	dx, dy := cmp.Or(e.From, Bottom).Vector()
	if e.Cells > 0 {
		k := lerpInt(e.Cells, 0, t)
		s.Offset = s.Offset.Add(image.Pt(-dx*k, -dy*k))
		return
	}
	var off image.Point
	switch {
	case dx > 0:
		off.X = lerpInt(vp.Min.X-r.Max.X, 0, t)
	case dx < 0:
		off.X = lerpInt(vp.Max.X-r.Min.X, 0, t)
	}
	switch {
	case dy > 0:
		off.Y = lerpInt(vp.Min.Y-r.Max.Y, 0, t)
	case dy < 0:
		off.Y = lerpInt(vp.Max.Y-r.Min.Y, 0, t)
	}
	s.Offset = s.Offset.Add(off)
}

// Wipe reveals a node from one side or corner to the opposite one.
type Wipe struct {
	// From is where the reveal starts. The zero value is Bottom.
	From Direction
}

// Apply implements [Effect].
func (e Wipe) Apply(s *canvas.Surface, t float64) {
	if t >= 1 {
		return
	}
	sw := newSweep(cmp.Or(e.From, Bottom), s.Width(), s.Height())
	shown := int(float64(sw.steps()) * t)
	for y := range s.Height() {
		along, dAlong, _, _ := sw.row(y)
		for x := range s.Width() {
			if along >= shown && s.Visible(x, y) {
				s.Hide(x, y)
			}
			along += dAlong
		}
	}
}

// Dissolve reveals a node's cells in a random order, which is the same for
// the same Seed.
type Dissolve struct {
	Seed uint32
}

// Apply implements [Effect].
func (e Dissolve) Apply(s *canvas.Surface, t float64) {
	if t >= 1 {
		return
	}
	for at := range s.Cells() {
		x, y := at.X, at.Y
		if hash(x, y, e.Seed) >= t {
			s.Hide(x, y)
		}
	}
}

// Typewriter reveals a node's cells in reading order.
type Typewriter struct{}

// Apply implements [Effect].
func (Typewriter) Apply(s *canvas.Surface, t float64) {
	if t >= 1 {
		return
	}
	shown := int(float64(s.Width()*s.Height()) * t)
	for at := range s.Cells() {
		x, y := at.X, at.Y
		if y*s.Width()+x >= shown {
			s.Hide(x, y)
		}
	}
}

// scrambleGlyphs are the glyphs [Scramble] shows in place of a cell's own.
const scrambleGlyphs = `!#$%&*+-/<=>?@\^_|~0123456789`

// Scramble shows random glyphs that settle into a node's own, in a random
// order. The glyphs and the order are the same for the same Seed. Only
// single-width glyphs are scrambled.
type Scramble struct {
	Seed uint32
}

// scrambleSteps is how many times per transition the random glyphs change.
const scrambleSteps = 24

// Apply implements [Effect].
func (e Scramble) Apply(s *canvas.Surface, t float64) {
	if t >= 1 {
		return
	}
	step := uint32(t * scrambleSteps)
	for at, c := range s.Cells() {
		x, y := at.X, at.Y
		if c.Width != 1 || c.Content == " " || hash(x, y, e.Seed) < t {
			continue
		}
		c.Content = flicker(scrambleGlyphs, x, y, e.Seed, step)
	}
}
