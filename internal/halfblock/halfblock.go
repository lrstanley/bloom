// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package halfblock draws images with half-block characters. Each cell shows
// two pixels, one above the other, so any terminal with colors can show them.
package halfblock

import (
	"image"
	"image/color"
	"math"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// samples is how many pixels along each side are averaged into one, at most.
// It bounds the work for an image of any size.
const samples = 4

// Scale returns img fitted into a box of cols×rows cells, as fit says. The
// result has one pixel per column and two per row. cellW and cellH are the
// size of a cell in pixels, which gives the shape of a half block. What img
// doesn't cover is transparent.
func Scale(img image.Image, fit tea.Fit, cols, rows, cellW, cellH int) *image.NRGBA {
	w, h := max(cols, 0), 2*max(rows, 0)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	b := img.Bounds()
	if out.Rect.Empty() || b.Empty() || cellW <= 0 || cellH <= 0 {
		return out
	}

	// Where img goes in the box, in pixels of the result.
	x0, y0, dw, dh := 0.0, 0.0, float64(w), float64(h)
	sw, sh := float64(b.Dx()), float64(b.Dy())
	if fit != tea.FitStretch {
		aspect := 2 * float64(cellW) / float64(cellH) // of a half block
		scale := min(dw*aspect/sw, dh/sh)
		if fit == tea.FitCover {
			scale = max(dw*aspect/sw, dh/sh)
		}
		dw, dh = max(sw*scale/aspect, 1), max(sh*scale, 1)
		// In the middle. An image smaller than the box starts on a whole cell,
		// so that its edge isn't smeared over two.
		x0, y0 = (float64(w)-dw)/2, (float64(h)-dh)/2
		if x0 > 0 {
			x0 = math.Floor(x0)
		}
		if y0 > 0 {
			y0 = 2 * math.Floor(y0/2)
		}
	}
	at := reader(img)
	fx, fy := sw/dw, sh/dh // pixels of img per pixel of the result
	nx, ny := count(fx), count(fy)
	covered := image.Rect(
		int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x0+dw)), int(math.Ceil(y0+dh)),
	).Intersect(out.Rect)
	for y := covered.Min.Y; y < covered.Max.Y; y++ {
		for x := covered.Min.X; x < covered.Max.X; x++ {
			// The colors have the alpha multiplied in, so that transparent
			// pixels don't count.
			var r, g, bl, a, n uint64
			for j := range ny {
				sy := (float64(y) - y0 + (float64(j)+0.5)/float64(ny)) * fy
				if sy < 0 || sy >= sh {
					continue
				}
				for i := range nx {
					sx := (float64(x) - x0 + (float64(i)+0.5)/float64(nx)) * fx
					if sx < 0 || sx >= sw {
						continue
					}
					c := at(b.Min.X+int(sx), b.Min.Y+int(sy))
					r, g, bl, a, n = r+uint64(c.R), g+uint64(c.G), bl+uint64(c.B), a+uint64(c.A), n+1
				}
			}
			if a == 0 {
				continue
			}
			//nolint:gosec // no color is more than its alpha
			out.SetNRGBA(x, y, color.NRGBA{
				R: uint8(r * 255 / a), G: uint8(g * 255 / a), B: uint8(bl * 255 / a), A: uint8(a / n >> 8),
			})
		}
	}
	return out
}

// count returns how many samples to take along a side where one pixel of the
// result covers f of the image.
func count(f float64) int { return min(max(int(math.Ceil(f)), 1), samples) }

// reader returns a function that reads the pixels of img.
func reader(img image.Image) func(x, y int) color.RGBA64 {
	if img, ok := img.(image.RGBA64Image); ok {
		return img.RGBA64At
	}
	return func(x, y int) color.RGBA64 {
		r, g, b, a := img.At(x, y).RGBA()
		//nolint:gosec // RGBA returns 16 bits of each
		return color.RGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: uint16(a)}
	}
}

// Cell returns the cell that shows the pixels of column x and row y of an
// image made by [Scale]. bg is the background beneath, which shows through
// transparent pixels. If it's nil, a pixel is either drawn or not, because
// there is nothing to blend it with.
func Cell(img *image.NRGBA, x, y int, bg color.Color) uv.Cell {
	top, under := img.NRGBAAt(x, 2*y), img.NRGBAAt(x, 2*y+1)
	cell := uv.Cell{Content: " ", Width: 1, Style: uv.Style{Bg: bg}}
	if bg != nil {
		if top.A > 0 || under.A > 0 {
			cell.Content, cell.Style = "▀", uv.Style{Fg: over(top, bg), Bg: over(under, bg)}
		}
		return cell
	}
	const opaque = 0x80
	switch t, u := top.A >= opaque, under.A >= opaque; {
	case t && u:
		cell.Content, cell.Style = "▀", uv.Style{Fg: solid(top), Bg: solid(under)}
	case t:
		cell.Content, cell.Style = "▀", uv.Style{Fg: solid(top)}
	case u:
		cell.Content, cell.Style = "▄", uv.Style{Fg: solid(under)}
	}
	return cell
}

func solid(c color.NRGBA) color.Color { return color.RGBA{R: c.R, G: c.G, B: c.B, A: 255} }

// over returns c drawn over bg.
func over(c color.NRGBA, bg color.Color) color.Color {
	r, g, b, _ := bg.RGBA()
	mix := func(c8 uint8, under uint32, a uint8) uint8 {
		//nolint:gosec // between the two, so at most 255
		return uint8((uint32(c8)*uint32(a) + under>>8*uint32(255-a) + 127) / 255)
	}
	return color.RGBA{R: mix(c.R, r, c.A), G: mix(c.G, g, c.A), B: mix(c.B, b, c.A), A: 255}
}
