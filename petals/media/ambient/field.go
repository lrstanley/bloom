// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import "slices"

// light is what a pixel of a scene shows: how much light there is over the page, where 1 and
// more hides it, and where along the colors of the scene it is, from 0 to 1. The colors
// themselves come later, from the theme (see [inks]).
type light struct{ amount, hue float32 }

// field is the pixels of a scene, two to a cell, one above the other. It's kept from frame
// to frame, so that drawing one allocates nothing.
type field struct {
	w, h   int // in pixels
	px     []light
	glyphs []string // for each cell, or empty for a scene of pixels

	coarse []float64 // for a scene that is worked out at every other pixel first
	tree   *tree     // that of [Blossom]
}

// reset makes f w×h dark pixels.
func (f *field) reset(w, h int) {
	f.w, f.h = w, h
	f.px = slices.Grow(f.px[:0], w*h)[:w*h]
	clear(f.px)
	f.glyphs = f.glyphs[:0]
}

func (f *field) in(x, y int) bool { return x >= 0 && y >= 0 && x < f.w && y < f.h }

// add shines light on the pixel at x, y.
func (f *field) add(x, y int, amount, hue float64) {
	if amount <= 0 || !f.in(x, y) {
		return
	}
	p := &f.px[y*f.w+x]
	sum := p.amount + float32(amount)
	p.hue += (float32(hue) - p.hue) * float32(amount) / sum
	p.amount = sum
}

// cover draws over the pixel at x, y, as far as amount goes.
func (f *field) cover(x, y int, amount, hue float64) {
	if amount <= 0 || !f.in(x, y) {
		return
	}
	p, a := &f.px[y*f.w+x], float32(min(amount, 1))
	if p.amount == 0 {
		p.hue = float32(hue)
	}
	p.hue += (float32(hue) - p.hue) * a
	p.amount = min(p.amount, 1)*(1-a) + a
}

// dot shines light on the point at x, y, which is shared by the pixels around it, so that
// what moves slowly does so smoothly.
func (f *field) dot(x, y, amount, hue float64) {
	x, y = x-0.5, y-0.5
	xi, yi := floor(x), floor(y)
	u, v := x-float64(xi), y-float64(yi)
	f.add(xi, yi, amount*(1-u)*(1-v), hue)
	f.add(xi+1, yi, amount*u*(1-v), hue)
	f.add(xi, yi+1, amount*(1-u)*v, hue)
	f.add(xi+1, yi+1, amount*u*v, hue)
}

// smooth sets every pixel to what at returns for a value that's worked out at every other
// pixel and mixed in between. That's for scenes that change slowly from pixel to pixel, and
// takes a quarter of the time.
func (f *field) smooth(value func(x, y float64) float64, at func(v float64) light) {
	w, h := f.w/2+2, f.h/2+2
	f.coarse = slices.Grow(f.coarse[:0], w*h)[:w*h]
	for y := range h {
		for x := range w {
			f.coarse[y*w+x] = value(float64(2*x), float64(2*y))
		}
	}
	for y := range f.h {
		row := f.coarse[y/2*w:]
		v := float64(y%2) / 2
		for x := range f.w {
			i, u := x/2, float64(x%2)/2
			f.px[y*f.w+x] = at(lerp(lerp(row[i], row[i+1], u), lerp(row[w+i], row[w+i+1], u), v))
		}
	}
}

func floor(v float64) int {
	i := int(v)
	if v < float64(i) {
		i--
	}
	return i
}
