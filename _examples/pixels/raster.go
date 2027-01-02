// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// raster is a grid of pixels that a scene is worked out in, and that a
// [bloom.Pixels] then reads. bloom asks for one pixel after another, so a
// scene that takes long to work out, as 3D does, is faster to fill in on
// several cores first. A simple one needs no raster: the function of its
// Pixels can work out each color itself, as that of the banner does.
type raster struct {
	w, h int
	px   []color.NRGBA // kept from frame to frame
	took time.Duration // how long the last fill took
}

// fill sizes r to w×h pixels, and sets each to what at returns for it. It calls
// at from several goroutines.
func (r *raster) fill(w, h int, at func(x, y int) color.NRGBA) {
	start := time.Now()
	r.w, r.h = w, h
	r.px = slices.Grow(r.px[:0], w*h)[:w*h]
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), 8) {
		wg.Go(func() {
			for y := int(next.Add(1)) - 1; y < h; y = int(next.Add(1)) - 1 {
				for x := range w {
					r.px[y*w+x] = at(x, y)
				}
			}
		})
	}
	wg.Wait()
	r.took = time.Since(start)
}

// at returns the color of a pixel, for [bloom.Pixels].
func (r *raster) at(x, y, _, _ int) color.Color { return r.px[y*r.w+x] }
