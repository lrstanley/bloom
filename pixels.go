// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"cmp"
	"image"
	"image/color"
	"slices"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// Pixmap is a grid of pixels drawn by a function, two to a cell, one above the
// other. Place one with [Pixels], or with [Drawable] to also set its Size.
//
// It suits what is drawn anew every frame, such as a background, a game, or
// a live chart. To show an [image.Image], use [Image].
//
// The pixels are half blocks, which are ordinary cells, so effects work on
// them as on text. An effect changes or moves whole cells, so where a cell
// shows a pixel and one from beneath it, both of them change or move. Pixels
// need colors. In a terminal without any, a [Root]
// draws nothing for them. [ImageSupport.Depth] is then [style.DepthNone],
// which a component can check to show something else instead.
//
// The rows that a Pixmap is in are drawn again in every frame, even if its
// pixels are the same as in the last one.
type Pixmap struct {
	// At returns the color of the pixel at x, y in a grid of w×h pixels, where
	// 0, 0 is the top left. The grid has one pixel for each column of cells,
	// and two for each row, so h is always even. Nothing is drawn if At is nil.
	//
	// What's beneath a pixel shows if its color is nil, a [lipgloss.NoColor], or
	// wholly transparent. Where both pixels of a cell are like that, the cell is
	// left as it is, text included. Elsewhere, only the background beneath
	// shows, or the pixel beneath if there are others. A color that is partly
	// transparent is blended with that. If there is neither, the pixel is drawn
	// in full or not at all, because there is nothing to blend it with.
	//
	// At is called while the frame is drawn, once for each pixel in sight, and
	// in no particular order. It should only read the program's state.
	//
	// Colors can be made for each pixel. Putting one such as a [color.RGBA] in
	// a [color.Color] allocates a few bytes, which takes little time. Returning
	// a [color.Color] made before, as from a palette of them, allocates nothing.
	At func(x, y, w, h int) color.Color

	// Size is the natural size in cells. Without one, the pixels fill the space
	// they're given, but ask for none, so a row or column needs to place them
	// in a slot such as [Fill] or [Fixed].
	Size Size
}

// Pixels returns a node that draws pixels in the colors that at returns, two
// to a cell. They fill the space the node is given. at gets the position of a
// pixel, and the size of the whole grid in pixels. A nil color leaves what's
// beneath in sight. See [Pixmap] for the details, and to set a size.
//
// Example:
//
//	bloom.Fill(bloom.Pixels(func(x, y, w, h int) color.Color {
//		return color.NRGBA{R: uint8(255 * x / w), G: uint8(255 * y / h), B: 0x80, A: 0xff}
//	}))
func Pixels(at func(x, y, w, h int) color.Color) DrawableNode { return Drawable(Pixmap{At: at}) }

// Measure implements [Measurer]. It returns the Size of p.
func (p Pixmap) Measure(Size) Size { return p.Size }

// Draw implements [uv.Drawable]. Call it to draw the pixels as a part of
// another drawable. It draws them whatever colors the terminal has.
func (p Pixmap) Draw(scr uv.Screen, area uv.Rectangle) {
	p.draw(scr, area, func(x, y int) beneath {
		var b beneath
		b.add(scr, x, y)
		return b
	})
}

// draw draws the pixels in area. back returns what is beneath a cell of scr.
func (p Pixmap) draw(scr uv.Screen, area image.Rectangle, back func(x, y int) beneath) {
	if p.At == nil {
		return
	}
	vis := area
	if v, ok := scr.(interface{ Visible() image.Rectangle }); ok {
		vis = vis.Intersect(v.Visible())
	}
	w, h := area.Dx(), 2*area.Dy()
	cell := uv.Cell{Width: 1} // one for all, because it escapes
	for cy := vis.Min.Y; cy < vis.Max.Y; cy++ {
		y := 2 * (cy - area.Min.Y)
		for cx := vis.Min.X; cx < vis.Max.X; cx++ {
			x := cx - area.Min.X
			top, under := p.At(x, y, w, h), p.At(x, y+1, w, h)
			if a, b := alphaOf(top), alphaOf(under); a < opaque || b < opaque {
				if a == 0 && b == 0 {
					continue
				}
				on := back(cx, cy)
				top, under = pixelOver(top, a, on.top), pixelOver(under, b, on.under)
				if top == nil && under == nil {
					continue
				}
				bg := backAt(scr, cx, cy) // in an effect's own cells, this stays none
				if on.pixels {
					top, under = cmp.Or(top, on.top), cmp.Or(under, on.under)
				}
				if top == nil {
					cell.Content, cell.Style = "▄", uv.Style{Fg: under, Bg: bg}
					scr.SetCell(cx, cy, &cell)
					continue
				}
				if under == nil {
					under = bg
				}
			}
			cell.Content, cell.Style = "▀", uv.Style{Fg: top, Bg: under}
			scr.SetCell(cx, cy, &cell)
		}
	}
}

// opaque is the alpha of a color that nothing shows through.
const opaque = 0xffff

// alphaOf returns the alpha of c, which is 0 if it's no color.
func alphaOf(c color.Color) uint32 {
	switch c := c.(type) {
	case nil, lipgloss.NoColor:
		return 0
	case color.RGBA:
		return uint32(c.A) * 0x101
	case color.NRGBA:
		return uint32(c.A) * 0x101
	}
	_, _, _, a := c.RGBA()
	return a
}

// pixelOver returns what shows of c, whose alpha is a, over bg. It's nil if c
// doesn't show. Without a bg, c is then either drawn in full or not at all, as
// in a [Picture].
func pixelOver(c color.Color, a uint32, bg color.Color) color.Color {
	switch {
	case a == 0 || bg == nil && a < opaque/2:
		return nil
	case a == opaque:
		return c
	}
	r, g, b, _ := c.RGBA() // with the alpha multiplied in
	if bg == nil {
		full := func(v uint32) uint8 { return uint8(v * opaque / a >> 8) } //nolint:gosec // v is at most a.
		return color.RGBA{R: full(r), G: full(g), B: full(b), A: 0xff}
	}
	onR, onG, onB, _ := bg.RGBA()
	mix := func(v, on uint32) uint8 { return uint8((v + on*(opaque-a)/opaque) >> 8) } //nolint:gosec // the sum is at most opaque.
	return color.RGBA{R: mix(r, onR), G: mix(g, onG), B: mix(b, onB), A: 0xff}
}

// beneath is what shows through the two pixels of a cell. It's the background
// for both, unless there are other pixels beneath.
type beneath struct {
	top, under color.Color
	pixels     bool // whether either is a pixel
}

// add adds what the cell of scr at x, y shows, where b has nothing yet.
func (b *beneath) add(scr uv.Screen, x, y int) {
	top := backAt(scr, x, y)
	under, pixels := top, false
	if c := scr.CellAt(x, y); c != nil && c.Style.Attrs&uv.AttrReverse == 0 {
		switch c.Content {
		case "▀":
			top, pixels = c.Style.Fg, true
		case "▄":
			under, pixels = c.Style.Fg, true
		}
	}
	if b.top == nil && top != nil {
		b.top, b.pixels = top, b.pixels || pixels
	}
	if b.under == nil && under != nil {
		b.under, b.pixels = under, b.pixels || pixels
	}
}

// backAt returns the background shown at x, y. The tail of a wide glyph shows that
// of its first cell.
func backAt(scr uv.Screen, x, y int) color.Color {
	c := scr.CellAt(x, y)
	for c != nil && c.Width == 0 {
		x--
		c = scr.CellAt(x, y)
	}
	return bgOf(c)
}

// executePixels draws op o, whose drawable is p, on t, unless there are no colors
// to draw with.
//
// For an effect or a transparent layer, t is separate cells, which start out
// without a background. The pixels are then blended with what's beneath those.
// Otherwise, faint ones would turn solid while, for example, a fade runs.
func (r *renderer) executePixels(o *op, p Pixmap, t target) {
	if r.images.Depth == style.DepthNone {
		return
	}
	scr := t.c.Screen(o.rect.Min.Sub(t.origin), o.rect.Size(), o.clip.Sub(t.origin))
	p.draw(scr, scr.Bounds(), func(x, y int) beneath {
		var b beneath
		at := o.rect.Min.Add(image.Pt(x, y))
		for _, t := range slices.Backward(r.targets) {
			in := at.Sub(t.origin)
			b.add(t.c, in.X, in.Y)
			if b.top != nil && b.under != nil {
				break
			}
		}
		return b
	})
}
