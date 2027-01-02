// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"math"
)

// u8 returns v, from 0 to 1, as a channel of a color.
func u8(v float64) uint8 { return uint8(min(max(v, 0), 1)*255 + 0.5) }

// vec is a point, a direction, or a color.
type vec struct{ x, y, z float64 }

func (a vec) add(b vec) vec            { return vec{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a vec) sub(b vec) vec            { return vec{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a vec) mul(s float64) vec        { return vec{a.x * s, a.y * s, a.z * s} }
func (a vec) times(b vec) vec          { return vec{a.x * b.x, a.y * b.y, a.z * b.z} }
func (a vec) dot(b vec) float64        { return a.x*b.x + a.y*b.y + a.z*b.z }
func (a vec) len() float64             { return math.Sqrt(a.dot(a)) }
func (a vec) unit() vec                { return a.mul(1 / max(a.len(), 1e-9)) }
func (a vec) mix(b vec, t float64) vec { return a.add(b.sub(a).mul(t)) }

// color returns a as a color with the given alpha, both of them from 0 to 1.
func (a vec) color(alpha float64) color.NRGBA {
	g := func(v float64) uint8 { return u8(v / (1 + 0.25*max(v, 0)) * 1.15) } // keeps highlights from clipping
	return color.NRGBA{R: g(a.x), G: g(a.y), B: g(a.z), A: u8(alpha)}
}

// clamp returns v, kept from 0 to 1.
func clamp(v float64) float64 { return min(max(v, 0), 1) }

// smooth goes from 0 to 1 as v goes from a to b, with no sharp turns.
func smooth(a, b, v float64) float64 {
	v = clamp((v - a) / (b - a))
	return v * v * (3 - 2*v)
}

// hash returns a number from 0 to 1 that looks random, but is always the same for
// the same place.
func hash(x, y, z int) float64 {
	n := uint32(x)*374761393 + uint32(y)*668265263 + uint32(z)*2147483647 //nolint:gosec // it may wrap around
	n = (n ^ n>>13) * 1274126177
	return float64(n^n>>16) / math.MaxUint32
}

// noise is smooth noise from 0 to 1.
func noise(x, y, z float64) float64 {
	fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
	ix, iy, iz := int(fx), int(fy), int(fz)
	s := func(t float64) float64 { return t * t * (3 - 2*t) }
	x, y, z = s(x-fx), s(y-fy), s(z-fz)
	l := func(a, b, t float64) float64 { return a + (b-a)*t }
	plane := func(z int) float64 {
		return l(l(hash(ix, iy, z), hash(ix+1, iy, z), x), l(hash(ix, iy+1, z), hash(ix+1, iy+1, z), x), y)
	}
	return l(plane(iz), plane(iz+1), z)
}

// fbm is noise with finer and finer noise on top, as in clouds and coastlines.
func fbm(x, y, z float64, octaves int) (v float64) {
	a := 0.5
	for range octaves {
		v += a * noise(x, y, z)
		x, y, z, a = x*2.03+7.1, y*2.03+3.7, z*2.03+1.3, a/2
	}
	return v
}
