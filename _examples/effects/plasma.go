// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"math"

	"bloomfx.dev/bloom"
)

// plasma returns a node that draws a moving color field. t is the loop's phase,
// from 0 to 1.
func plasma(t float64) bloom.Child {
	phase := t * 20 * math.Pi // whole cycles of every wave, so the loop has no visible jump
	at := func(x, y, _, _ int) color.Color {
		// The field sums three waves: across, diagonal, and down.
		col, row := float64(x), float64(y)
		across := math.Sin(col/4 + phase)
		diagonal := math.Sin((col+row)/6 + phase*1.3)
		down := math.Sin(row/3 - phase)
		return hsv(math.Mod((across+diagonal+down+3)/6+t*6, 1))
	}
	return bloom.Drawable(bloom.Pixmap{At: at, Size: bloom.Size{W: 28, H: 4}})
}

// hsv returns a saturated color with hue h, from 0 to 1.
func hsv(h float64) color.Color {
	f := func(n float64) uint8 {
		k := math.Mod(n+h*6, 6)
		return uint8(255 * (1 - 0.65*max(0, min(k, 4-k, 1))))
	}
	return color.RGBA{R: f(5), G: f(3), B: f(1), A: 0xff}
}
