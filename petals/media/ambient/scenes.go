// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"math"

	"bloomfx.dev/petals/internal/blend"
)

// drawRain draws streams of glyphs that fall, each led by a bright one. The glyphs behind it
// settle and fade.
func drawRain(f *field, t float64, seed uint32) {
	const density, speed, length = 0.85, 11, 18
	rows := f.h / 2
	for range f.w * rows {
		f.glyphs = append(f.glyphs, "")
	}
	for x := range f.w {
		// The streams of a column fall one after another, at a speed of its own.
		fall := speed * (0.5 + hash(x, 0, seed))
		span := float64(rows)*(1+hash(x, 1, seed)) + length
		in, turn := cycle(t*fall/span + hash(x, 2, seed))
		if hash(x, turn, seed+3) >= density {
			continue
		}
		bright := 0.45 + 0.55*hash(x, turn, seed+4) // some are further away
		head := int(in * span)
		for y := max(head-length, 0); y <= min(head, rows-1); y++ {
			behind := float64(head-y) / length
			every, amount, hue := 1.5, (1-behind)*(1.3-behind)*0.7, 0.0
			switch head - y {
			case 0:
				every, amount, hue = 16, 1, 1
			case 1:
				amount, hue = 0.9, 0.45
			}
			step := int(t*every + 7*hash(x, y, seed+5))
			f.glyphs[y*f.w+x] = glyphs[int(hash(x, y+turn*rows, seed+6+uint32(step))*float64(len(glyphs)))] //nolint:gosec // only a seed.
			f.add(x, 2*y, amount*bright, hue)
		}
	}
}

// glyphs are those of the rain.
var glyphs = [...]string{
	"0", "1", "2", "3", "5", "7", "8", "9", "Z", "T", "H", "E", "M", "A", "R", "X", "K", "Y",
	":", ".", "=", "*", "+", "-", "<", ">", "|", "/", "\\", "¦", "\"", "^",
}

// drawStarfield draws a flight through stars. They come from the middle, and get faster and
// brighter as they pass.
func drawStarfield(f *field, t float64, seed uint32) {
	w, h := float64(f.w), float64(f.h)
	size := math.Hypot(w, h) / 2
	// The middle wanders, so that the flight isn't dead straight.
	cx, cy := w/2+0.05*w*math.Sin(t*0.13), h/2+0.07*h*math.Sin(t*0.17+1)
	for i := range f.w*f.h/70 + 12 {
		in, turn := cycle(t*(0.03+0.05*hash(i, 1, seed)) + hash(i, 2, seed))
		angle := 2 * math.Pi * hash(i, turn, seed+3)
		// How far from the line of flight it is, in which there's nothing.
		off := 0.07 + 0.55*hash(i, turn, seed+4)
		far := 1.04 - in
		r := off * size / far * 0.5
		if r > size*1.1 {
			continue
		}
		near := in * in
		amount := (0.4 + 1.9*near) * min(in*5, 1)
		if i%5 == 0 {
			amount *= 0.65 + 0.35*math.Sin(t*(2+3*hash(i, 5, seed))+float64(i)) // it twinkles
		}
		hue := hash(i, 6, seed)
		hue *= hue // most are white
		dx, dy := math.Cos(angle), math.Sin(angle)
		// The tail is where it was a moment ago.
		tail := min(r-off*size/(far+0.035)*0.5, size*0.25)
		for s := 0.0; s <= tail; s++ {
			k := 1 - s/(tail+1)
			f.dot(cx+dx*(r-s), cy+dy*(r-s), amount*k*k, hue)
		}
	}
}

// drawFire draws flames along the bottom, and embers that rise from them.
func drawFire(f *field, t float64, seed uint32) {
	h := float64(f.h)
	scale := 1 / max(h, 36) // the flames of a low one aren't squashed
	f.smooth(func(x, y float64) float64 {
		u, v := x*scale, (h-y)*scale
		sway := 0.5 * noise(u*3, v*3-t*1.1, t*0.6, seed)
		n := clouds(u*5.5+sway, v*3-t*1.6, t*0.45, 4, seed+1)
		// Some parts of the fire are higher than others for a while.
		tall := 0.75 + 0.9*noise(u*1.7, t*0.35, 0, seed+9)
		return clamp(1.5*n + 0.2 - v*2.1/tall)
	}, func(heat float64) light {
		return light{amount: float32(blend.Smoothstep(heat * 1.5)), hue: float32(clamp(heat*1.15 - 0.3))}
	})
	for i := range f.w/7 + 2 {
		in, turn := cycle(t*(0.16+0.2*hash(i, 1, seed)) + hash(i, 2, seed))
		x := float64(f.w)*hash(i, turn, seed+3) + 3.5*math.Sin(t*1.3+float64(i)) + 8*in*(hash(i, turn, seed+4)-0.3)
		y := h * (0.85 - 0.9*in*(0.5+0.5*hash(i, turn, seed+5)))
		flicker := 0.6 + 0.4*math.Sin(t*11+float64(3*i))
		f.dot(x, y, 1.3*(1-in)*min(in*6, 1)*flicker, 0.75-0.5*in)
	}
}

// drawPlasma draws a sum of waves, which pick the color.
func drawPlasma(f *field, t float64, seed uint32) {
	shift := 20 * hash(0, 0, seed)
	t += shift
	w, h := float64(f.w), float64(f.h)
	cx, cy := w*(0.5+0.35*math.Sin(t*0.21)), h*(0.5+0.4*math.Cos(t*0.27))
	f.smooth(func(x, y float64) float64 {
		return math.Sin(x/17+t*0.5) + math.Sin((x*0.6+y)/15-t*0.4) +
			math.Sin(math.Hypot(x-cx, y-cy)/13-t*0.7) + math.Sin(y/11+1.4*math.Sin(x/29+t*0.3))
	}, func(s float64) light {
		return light{amount: float32(0.62 + 0.38*math.Sin(s*1.7+1)), hue: float32(0.5 + 0.5*math.Sin(s*1.15))}
	})
}

// drawAurora draws curtains of light in the night sky, over hills.
func drawAurora(f *field, t float64, seed uint32) {
	h := float64(f.h)
	for i := range f.w * f.h / 110 { // stars
		at := hash(i, 2, seed)
		f.add(int(hash(i, 0, seed)*float64(f.w)), int(at*h), (1-at)*(0.25+0.3*math.Sin(t*(0.5+hash(i, 3, seed))+float64(i))), 1)
	}
	for x := range f.w {
		u := float64(x) / max(h, 40)
		for i := range 3 {
			k := float64(i)
			s := seed + uint32(10*i) //nolint:gosec // only a seed.
			// The lower edge of the curtain, and the rays that it's made of.
			edge := h * (0.34 + 0.15*k + 0.36*(noise(u*1.2+5*k, t*0.1, k, s)-0.5))
			folds := noise(u*2.2-t*0.05, t*0.12, 0, s+1)
			rays := noise(u*13+t*0.12, t*0.45, 0, s+2)
			bright := (0.12 + 1.7*folds*folds) * (0.35 + 1.1*rays*rays) * (1.1 - 0.22*k)
			// It fades out quickly below the edge, and slowly above it.
			low, fade := floor(edge), math.Exp(-(4.2+1.5*k-2*rays)/h)
			for y, a := low, bright; y >= 0 && a > 0.01; y, a = y-1, a*fade {
				f.add(x, y, a, clamp((edge-float64(y))/h*2.4))
			}
			fade = math.Exp(-34 / h)
			for y, a := low+1, bright*fade; y < f.h && a > 0.01; y, a = y+1, a*fade {
				f.add(x, y, a, 0)
			}
		}
		// The hills hide what's behind them, with a faint light on the ridge.
		for i := range 2 {
			k := float64(i)
			top := h * (0.84 + 0.11*k - 0.2*(clouds(u*(1.6+2*k)+20*k, k, 0, 4, seed+50)-0.35))
			for y := max(floor(top), 0); y < f.h; y++ {
				f.px[y*f.w+x] = light{amount: float32(0.16-0.09*k) * float32(math.Exp(-(float64(y)-top)*9/h)), hue: 0.3}
			}
		}
	}
}
