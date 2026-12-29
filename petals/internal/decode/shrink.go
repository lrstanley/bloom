// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package decode

import (
	"image"
	"image/color"
	"math"
)

// Factor returns by how much an image of size can be shrunk, and still have a
// pixel for each pixel of a box. All of the image is shown in the box, or with
// cover, as much of it as covers the box. A side of box that is zero has no
// limit. The factor is a power of 2, so that a box that grows a little doesn't
// need another image.
func Factor(size, box image.Point, cover bool) int {
	ratio := func(n, room int) float64 {
		if room <= 0 {
			return 0
		}
		return float64(n) / float64(room)
	}
	x, y := ratio(size.X, box.X), ratio(size.Y, box.Y)
	by := max(x, y)
	if cover && x > 0 && y > 0 {
		by = min(x, y)
	}
	if by < 2 {
		return 1
	}
	return 1 << min(int(math.Log2(by)), 16)
}

// samples is how many pixels along each side are averaged into one. It bounds
// the work for an image of any size.
const samples = 4

// Shrink returns img with each side a by-th of its length, rounded up. It
// returns img itself if by is 1.
func Shrink(img image.Image, by int) image.Image {
	if by <= 1 {
		return img
	}
	b := img.Bounds()
	at := reads(img)
	out := image.NewRGBA(image.Rect(0, 0, (b.Dx()+by-1)/by, (b.Dy()+by-1)/by))
	n := min(by, samples)
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			var r, g, bl, a, count uint32
			for j := range n {
				for i := range n {
					p := image.Pt(b.Min.X+x*by+i*by/n, b.Min.Y+y*by+j*by/n)
					if !p.In(b) {
						continue
					}
					// These have the alpha multiplied in, so that see-through
					// pixels don't count.
					c := at(p.X, p.Y)
					r, g, bl, a = r+uint32(c.R), g+uint32(c.G), bl+uint32(c.B), a+uint32(c.A)
					count++
				}
			}
			//nolint:gosec // an average of 16-bit numbers
			out.SetRGBA(x, y, color.RGBA{
				R: uint8(r / count >> 8), G: uint8(g / count >> 8), B: uint8(bl / count >> 8), A: uint8(a / count >> 8),
			})
		}
	}
	return out
}

// reads returns a function that reads a pixel of img.
func reads(img image.Image) func(x, y int) color.RGBA64 {
	if img, ok := img.(image.RGBA64Image); ok {
		return img.RGBA64At
	}
	return func(x, y int) color.RGBA64 {
		c, _ := color.RGBA64Model.Convert(img.At(x, y)).(color.RGBA64)
		return c
	}
}

// cropped is a part of an image that can't cut out a part of itself.
type cropped struct {
	image.Image

	rect image.Rectangle
}

// Bounds implements [image.Image].
func (c cropped) Bounds() image.Rectangle { return c.rect }

// RGBA64At implements [image.RGBA64Image].
func (c cropped) RGBA64At(x, y int) color.RGBA64 { return reads(c.Image)(x, y) }

// Crop returns the part of img in r, which shares its pixels.
func Crop(img image.Image, r image.Rectangle) image.Image {
	if s, ok := img.(interface {
		SubImage(r image.Rectangle) image.Image
	}); ok {
		return s.SubImage(r)
	}
	return cropped{img, r.Intersect(img.Bounds())}
}
