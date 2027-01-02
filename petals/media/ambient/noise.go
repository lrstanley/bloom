// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"math"

	"bloomfx.dev/petals/internal/blend"
)

// hash returns a number from 0 to 1 that's always the same for x, y and seed.
func hash(x, y int, seed uint32) float64 {
	h := uint32(x)*0x8da6b343 ^ uint32(y)*0xd8163841 ^ seed*0xcb1ab31f //nolint:gosec // wrapping is fine for a hash.
	h = (h ^ h>>15) * 0x2c1b3c6d
	h = (h ^ h>>12) * 0x297a2d39
	return float64(h^h>>15) / (1 << 32)
}

// noise returns smooth noise at x, y, z, from 0 to 1.
func noise(x, y, z float64, seed uint32) float64 {
	xf, yf, zf := math.Floor(x), math.Floor(y), math.Floor(z)
	xi, yi, zi := int(xf), int(yf), uint32(int32(zf)) //nolint:gosec // wrapping is fine for a hash.
	u, v := blend.Smoothstep(x-xf), blend.Smoothstep(y-yf)
	plane := func(s uint32) float64 {
		return lerp(
			lerp(hash(xi, yi, s), hash(xi+1, yi, s), u),
			lerp(hash(xi, yi+1, s), hash(xi+1, yi+1, s), u), v)
	}
	seed *= 0x9e3779b9
	return lerp(plane(seed+zi), plane(seed+zi+1), blend.Smoothstep(z-zf))
}

// clouds returns the sum of octaves of [noise], each finer and fainter than the one before.
func clouds(x, y, z float64, octaves int, seed uint32) float64 {
	sum, amount, most := 0.0, 1.0, 0.0
	for i := range octaves {
		sum += amount * noise(x, y, z, seed+uint32(i)) //nolint:gosec // only a seed.
		most += amount
		x, y, amount = 2*x+17.3, 2*y-9.1, amount/2
	}
	return sum / most
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

// clamp limits v to between 0 and 1. What isn't a number is 0.
func clamp(v float64) float64 {
	if v > 0 {
		return min(v, 1)
	}
	return 0
}

// cycle returns how far t is into its current turn, from 0 to 1, and which turn that is.
func cycle(t float64) (at float64, turn int) {
	n := math.Floor(t)
	return t - n, int(n)
}
