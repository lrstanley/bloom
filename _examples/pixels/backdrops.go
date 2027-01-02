// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"math"
)

// backdrops are what can fill the screen. Each returns the color of a pixel of
// w×h, t seconds in.
var backdrops = []struct {
	name string
	at   func(x, y, w, h int, t float64) color.NRGBA
}{{"aurora", aurora}, {"stars", stars}, {"fire", fire}, {"plasma", plasma}}

// aurora is three curtains of light in the night sky, over hills.
func aurora(x, y, _, h int, t float64) color.NRGBA {
	u, v := float64(x)/float64(h), float64(y)/float64(h)
	c := vec{0.015, 0.02, 0.07}.mix(vec{0.03, 0.09, 0.16}, v)
	if s := hash(x, y, 7); s > 0.992 {
		c = c.add(vec{1, 1, 1}.mul((s - 0.992) * 90 * (0.6 + 0.4*math.Sin(t*3+s*9000))))
	}
	for i := range 3 {
		k := float64(i)
		edge := 0.42 + 0.13*k + 0.28*(noise(u*1.3+k*9, t*0.13, k)-0.5)
		d := edge - v
		glow := math.Exp(-d * (4 + k))
		if d < 0 {
			glow = math.Exp(d * 38)
		}
		glow *= 0.15 + 1.1*math.Pow(noise(u*9+k*5+t*0.15, t*0.5, k), 2)
		c = c.add(vec{0.1, 1, 0.45}.mix(vec{0.65, 0.15, 1}, clamp(d*2.6)).mul(glow * (0.8 - 0.15*k)))
	}
	for i := range 2 { // hills
		k := float64(i)
		if v > 0.97-0.13*fbm(u*(2+k*2)+k*20+t*0.01*(k+1), k, 0, 4)*2+0.09*k {
			c = vec{0.02, 0.05, 0.08}.mul(1 - 0.6*k)
		}
	}
	return c.color(1)
}

// stars is a flight through stars, which come from the middle and speed up.
func stars(x, y, w, h int, t float64) color.NRGBA {
	px, py := (float64(x)-float64(w)/2)/float64(h), (float64(y)-float64(h)/2)/float64(h)
	r, a := math.Hypot(px, py), math.Atan2(py, px)/(2*math.Pi)+0.5
	c := vec{0.25, 0.1, 0.5}.mul(0.5 * fbm(px*3+t*0.1, py*3, t*0.15, 3) * math.Exp(-r))
	for i := range 3 {
		n := 90 + 70*i
		lane := int(a*float64(n)) % n
		z := math.Mod(hash(lane, i, 1)*7+t*(0.25+0.5*hash(lane, i, 2)), 1)
		head := z * z * 1.4
		if d := head - r; d > 0 && d < 0.02+head*0.3 {
			c = c.add(vec{0.6, 0.75, 1}.mix(vec{1, 0.7, 0.9}, hash(lane, i, 3)).mul((1 - d/(0.02+head*0.3)) * z * 1.3))
		}
	}
	return c.color(1)
}

// fire is noise that rises, and is colder the higher it gets.
func fire(x, y, _, h int, t float64) color.NRGBA {
	u, v := float64(x)/float64(h), 1-float64(y)/float64(h)
	n := fbm(u*5+0.6*noise(u*3, v*3-t, t), v*3.2-t*1.7, t*0.5, 5)
	f := clamp(n*1.9 - v*1.15)
	c := vec{0.03, 0.01, 0.03}.add(vec{2.4 * f, 1.7 * f * f, 1.3 * f * f * f * f})
	return c.color(1)
}

// plasma is the sum of a few waves, which picks the color.
func plasma(x, y, _, _ int, t float64) color.NRGBA {
	u, v := float64(x), float64(y)
	s := math.Sin(u/14+t) + math.Sin((u+v)/19-t*0.7) + math.Sin(math.Hypot(u-80, v-40)/11+t*1.2)
	wave := func(o float64) float64 { return 0.24 + 0.22*math.Sin(s*1.6+o) }
	return vec{wave(0), wave(2.1) * 0.7, wave(4.2) + 0.1}.color(1)
}
