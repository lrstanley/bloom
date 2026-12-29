// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"image"
	"image/color"

	uv "github.com/charmbracelet/ultraviolet"
)

// thumbMax is how many pixels a thumbnail is on its longer side, at most. A
// pane is rarely that many cells wide.
const thumbMax = 320

// thumb is an image made small enough to keep. It draws itself in half blocks,
// each of which shows two pixels, one over the other.
type thumb struct {
	img   *image.NRGBA
	drawn *image.NRGBA // img at the size it was last drawn
}

func newThumb(img image.Image) *thumb {
	b := img.Bounds()
	w, h := fit(b.Dx(), b.Dy(), thumbMax, thumbMax)
	return &thumb{img: scale(img, w, h)}
}

// Draw implements [uv.Drawable]. It draws in the middle of area.
func (t *thumb) Draw(scr uv.Screen, area uv.Rectangle) {
	b := t.img.Bounds()
	w, h := fit(b.Dx(), b.Dy(), area.Dx(), 2*area.Dy())
	if w <= 0 || h <= 0 {
		return
	}
	area.Min.X += (area.Dx() - w) / 2
	area.Min.Y += (area.Dy() - (h+1)/2) / 2
	img := t.drawn
	if img == nil || img.Bounds() != image.Rect(0, 0, w, h) {
		img = scale(t.img, w, h)
		t.drawn = img
	}
	for y := 0; y < h; y += 2 {
		for x := range w {
			top, ok := opaque(img, x, y)
			under, ok2 := opaque(img, x, y+1)
			cell := uv.Cell{Width: 1}
			switch {
			case ok && ok2:
				cell.Content, cell.Style = "▀", uv.Style{Fg: top, Bg: under}
			case ok:
				cell.Content, cell.Style = "▀", uv.Style{Fg: top}
			case ok2:
				cell.Content, cell.Style = "▄", uv.Style{Fg: under}
			default:
				continue
			}
			scr.SetCell(area.Min.X+x, area.Min.Y+y/2, &cell)
		}
	}
}

// opaque returns the color of a pixel of img, and whether there is one that is
// more than half opaque.
func opaque(img *image.NRGBA, x, y int) (color.Color, bool) {
	if y >= img.Bounds().Dy() {
		return nil, false
	}
	c := img.NRGBAAt(x, y)
	if c.A < 128 {
		return nil, false
	}
	return color.RGBA{c.R, c.G, c.B, 255}, true
}

// fit returns the size of a w×h image that fits in maxW×maxH, no larger than it
// is.
func fit(w, h, maxW, maxH int) (fw, fh int) {
	if w <= 0 || h <= 0 || maxW <= 0 || maxH <= 0 {
		return 0, 0
	}
	if w <= maxW && h <= maxH {
		return w, h
	}
	if w*maxH > h*maxW {
		return maxW, max(h*maxW/w, 1)
	}
	return max(w*maxH/h, 1), maxH
}

// samples is how many pixels along each side are averaged into one. It bounds
// the work for an image of any size.
const samples = 4

// scale returns img at w×h, which is no larger than img is.
func scale(img image.Image, w, h int) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0, y1 := y*b.Dy()/h, max((y+1)*b.Dy()/h, y*b.Dy()/h+1)
		for x := range w {
			x0, x1 := x*b.Dx()/w, max((x+1)*b.Dx()/w, x*b.Dx()/w+1)
			ny, nx := min(y1-y0, samples), min(x1-x0, samples)
			var r, g, bl, a uint32
			for j := range ny {
				for i := range nx {
					// These have the alpha multiplied in, so that see-through
					// pixels don't count.
					cr, cg, cb, ca := img.At(b.Min.X+x0+i*(x1-x0)/nx, b.Min.Y+y0+j*(y1-y0)/ny).RGBA()
					r, g, bl, a = r+cr, g+cg, bl+cb, a+ca
				}
			}
			if a == 0 {
				continue
			}
			n := uint32(nx * ny) //nolint:gosec // at most samples²
			//nolint:gosec // no color is more than its alpha
			out.SetNRGBA(x, y, color.NRGBA{
				R: uint8(r * 255 / a), G: uint8(g * 255 / a), B: uint8(bl * 255 / a), A: uint8(a / n >> 8),
			})
		}
	}
	return out
}
