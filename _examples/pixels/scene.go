// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"math"
)

// scenes are what there is to look at. Each returns the color that is seen along
// r, t seconds in, which is transparent where there is nothing. px is how wide
// a pixel is at a distance of one. An edge that covers part of a pixel makes it
// transparent as far as it doesn't.
var scenes = []struct {
	name string
	at   func(r ray, view view, px, t float64) color.NRGBA
}{{"planet", planet}, {"rings", rings}, {"liquid metal", metal}, {"knot", knot}}

// ball returns where r enters a ball around the origin, and how much of the
// pixel the ball covers. miss is how far the ray passes outside it.
func ball(r ray, radius, px float64) (p vec, cover, miss float64) {
	b := -r.from.dot(r.dir)
	near := r.at(b).len()
	cover = clamp((radius-near)/(px*b) + 0.5)
	return r.at(b - math.Sqrt(max(radius*radius-near*near, 0))), cover, max(near-radius, 0)
}

// planet has seas, land, clouds, air around it, and cities on its night side.
func planet(r ray, view view, px, t float64) color.NRGBA {
	air := vec{0.3, 0.6, 1.2}
	p, cover, miss := ball(r, 1, px)
	n := p.unit()
	sun := n.dot(view.light)
	halo := math.Exp(-miss*13) * smooth(-0.5, 0.5, sun) * 0.85
	if cover == 0 {
		return air.color(halo)
	}
	land := fbm(n.x*2.1+4, n.y*2.1, n.z*2.1, 5)
	day := smooth(-0.08, 0.25, sun)
	var c vec
	if land > 0.5 {
		c = vec{0.1, 0.32, 0.09}.mix(vec{0.52, 0.42, 0.24}, smooth(0.52, 0.66, land))
		c = c.mix(vec{0.9, 0.95, 1}, smooth(0.72, 0.85, math.Abs(n.y)+0.3*(land-0.5)))
	} else {
		c = vec{0.01, 0.07, 0.25}.mix(vec{0.05, 0.35, 0.5}, smooth(0.38, 0.5, land))
		h := view.light.sub(r.dir).unit()
		c = c.add(vec{1, 0.9, 0.7}.mul(math.Pow(max(n.dot(h), 0), 50) * 0.9))
	}
	cloud := smooth(0.5, 0.72, fbm(n.x*3+t*0.05, n.y*5, n.z*3+9, 4)*1.15)
	c = c.mix(vec{1, 1, 1}, cloud*0.85).mul(0.02 + 1.25*max(sun, 0)*day)
	if land > 0.5 && day < 1 { // cities
		c = c.add(vec{1, 0.7, 0.3}.mul(smooth(0.66, 0.9, noise(n.x*26, n.y*26, n.z*26)) * (1 - day) * (1 - cloud)))
	}
	rim := math.Pow(1+min(n.dot(r.dir), 0), 3)
	c = c.add(air.mul(rim * day * 0.9))
	return c.color(max(cover, halo))
}

// rings is a planet of gas with rings, each in the other's shadow.
func rings(r ray, view view, px, t float64) color.NRGBA {
	const size = 0.72
	p, cover, _ := ball(r, size, px)
	n := p.unit()
	bands := n.y*9 + 1.3*fbm(n.x*3+t*0.1, n.y*9, n.z*3, 3)
	body := vec{0.95, 0.72, 0.45}.mix(vec{0.62, 0.36, 0.25}, 0.5+0.5*math.Sin(bands*2))
	body = body.mix(vec{1, 0.92, 0.75}, 0.5*noise(0, n.y*16, 3))

	// The ring's shadow falls on the planet, and the planet's on the ring.
	band := func(q vec) float64 {
		d := math.Hypot(q.x, q.z)
		if d < 0.95 || d > 1.62 || d > 1.34 && d < 1.38 {
			return 0
		}
		return (0.25 + 0.75*noise(d*34, 0, 0)) * smooth(0.95, 1.05, d) * (1 - smooth(1.55, 1.62, d))
	}
	shade := 1.0
	if k := -p.y / view.light.y; k > 0 {
		shade = 1 - 0.75*band(p.add(view.light.mul(k)))
	}
	body = body.mul(0.03 + 1.2*max(n.dot(view.light), 0)*shade)

	k := -r.from.y / r.dir.y
	q := r.at(k)
	a := band(q)
	if k < 0 || a == 0 {
		return body.color(cover)
	}
	ring := vec{0.95, 0.82, 0.65}.mix(vec{0.6, 0.6, 0.75}, noise(math.Hypot(q.x, q.z)*20, 5, 0))
	if b := -q.dot(view.light); b > 0 && q.add(view.light.mul(b)).len() < size {
		ring = ring.mul(0.1)
	}
	a *= 0.9
	front := k < p.sub(r.from).len()
	if front || cover == 0 { // the ring over the planet, or over nothing
		all := a + cover*(1-a)
		return body.mul(cover * (1 - a) / max(all, 1e-6)).add(ring.mul(a / max(all, 1e-6))).color(all)
	}
	return ring.mix(body, cover).color(max(cover, a))
}

// march follows r until it hits what dist measures the distance to. If it
// misses, cover says how much of the pixel was hit anyway.
func march(r ray, px float64, dist func(vec) float64) (p vec, cover float64) {
	least, at := math.Inf(1), 0.0
	for d, i := 1.6, 0; i < 72 && d < 5.4; i++ {
		v := dist(r.at(d))
		if v < 0.4*px*d {
			return r.at(d), 1
		}
		if k := v / (px * d); k < least {
			least, at = k, d
		}
		d += v * 0.9
	}
	return r.at(at), clamp(1.2 - least)
}

// normal returns which way the surface at p faces.
func normal(p vec, dist func(vec) float64) vec {
	const e = 0.004
	return vec{
		dist(vec{p.x + e, p.y, p.z}) - dist(vec{p.x - e, p.y, p.z}),
		dist(vec{p.x, p.y + e, p.z}) - dist(vec{p.x, p.y - e, p.z}),
		dist(vec{p.x, p.y, p.z + e}) - dist(vec{p.x, p.y, p.z - e}),
	}.unit()
}

// metal is drops that flow into each other, and reflect a horizon that isn't there.
func metal(r ray, view view, px, t float64) color.NRGBA {
	var at [5]vec
	for i := range at {
		k := float64(i)
		at[i] = vec{math.Sin(t*0.7+k*2.1) * 0.75, math.Sin(t*0.9+k*1.3) * 0.6, math.Cos(t*0.6+k*1.7) * 0.6}
	}
	dist := func(p vec) float64 {
		d := math.Inf(1)
		for i, c := range at {
			b := p.sub(c).len() - 0.3 - 0.04*float64(i)
			const k = 0.38 // how far the drops pull on each other
			h := max(k-math.Abs(d-b), 0) / k
			if math.IsInf(d, 1) {
				h = 0
			}
			d = min(d, b) - h*h*k/4
		}
		return d
	}
	p, cover := march(r, px, dist)
	if cover == 0 {
		return color.NRGBA{}
	}
	n := normal(p, dist)
	ref := r.dir.sub(n.mul(2 * r.dir.dot(n)))
	// What it reflects: a bright horizon between two dark halves, and a lamp.
	sky := vec{0.08, 0.1, 0.25}.mix(vec{0.5, 0.75, 1.1}, math.Exp(-math.Abs(ref.y)*3.5))
	if ref.y < 0 {
		sky = vec{0.25, 0.08, 0.2}.mix(vec{1.1, 0.55, 0.35}, math.Exp(ref.y*4))
	}
	fresnel := 0.55 + 0.45*math.Pow(1-clamp(-n.dot(r.dir)), 4)
	c := sky.mul(fresnel * 1.2).add(vec{1, 1, 1}.mul(math.Pow(max(ref.dot(view.light), 0), 40) * 1.6))
	return c.add(vec{0.05, 0.06, 0.1}).color(cover)
}

// knot is two strands wound around each other in a ring.
func knot(r ray, view view, px, t float64) color.NRGBA {
	// Two strands that wind around a ring three times for every two turns.
	dist := func(p vec) float64 {
		a := math.Atan2(p.z, p.x)
		x, y := math.Hypot(p.x, p.z)-0.85, p.y
		s, c := math.Sincos(a * 1.5)
		x, y = x*c-y*s, x*s+y*c
		return (math.Hypot(math.Abs(x)-0.27, y) - 0.17) * 0.75
	}
	p, cover := march(r, px, dist)
	if cover == 0 {
		return color.NRGBA{}
	}
	angle := math.Atan2(p.z, p.x)
	n := normal(p, dist)
	hue := angle + p.y*1.5 + t*0.6
	base := vec{0.55 + 0.45*math.Sin(hue), 0.45 + 0.4*math.Sin(hue+2.1), 0.6 + 0.4*math.Sin(hue+4.2)}
	light := max(n.dot(view.light), 0)
	if light > 0 { // a shadow, if something is in the way of the light
		for d := 0.06; d < 1.6; {
			v := dist(p.add(n.mul(0.02)).add(view.light.mul(d)))
			if v < 0.004 {
				light *= 0.15
				break
			}
			d += max(v, 0.03)
		}
	}
	h := view.light.sub(r.dir).unit()
	c := base.mul(0.12 + light).add(vec{1, 1, 1}.mul(math.Pow(max(n.dot(h), 0), 60) * light))
	rim := math.Pow(1+min(n.dot(r.dir), 0), 3)
	return c.add(base.times(vec{0.5, 0.6, 1}).mul(rim)).color(cover)
}
