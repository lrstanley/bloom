// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"image"
	"math"
	"time"
)

// body is a node of a graph without a direction. Its place is that of its middle, in cells
// across, and in halves of cells down, so that it's as far to the side as it looks.
type body struct {
	x, y   float64
	vx, vy float64
	w, h   float64
}

// forces moves nodes until they're at rest: they push each other apart, and edges pull them
// together. It starts from the same places each time, and does the same from there, so a graph
// always looks the same.
type forces struct {
	bodies  []body
	springs [][2]int
	pull    []float64 // how much each spring does
	lean    []float64 // how much of that moves its second end

	// heat is how much everything still moves. It cools down with each tick.
	heat float64
	last time.Time // when the last tick was, or zero if it's at rest

	held   int // the one that's dragged, or that was the last, which stays at hx and hy, or -1
	hx, hy float64
}

const (
	tick    = time.Second / 60
	cooling = 0.035 // how much of the heat goes with each tick
	cold    = 0.005 // the heat at which it's at rest

	length  = 6.0  // of an edge, besides what the nodes take of it
	push    = 21.0 // how strong nodes push each other apart
	squeeze = 0.8  // how much nearer than they are two beside each other count, as labels are wide
	drift   = 0.05 // how strong they're drawn to the middle
	flatten = 4.5  // how much more of that is up and down, as there's more room across
	keeps   = 0.62 // how much of its speed a node has left after a tick
	breathe = 2.0  // the room around a node that no other one gets into, in cells
)

// scattered returns where node i starts: on a spiral, from the middle.
func scattered(i int) (x, y float64) {
	const turn = 2.399963 // the golden angle
	far := 6 * math.Sqrt(float64(i)+0.5)
	sin, cos := math.Sincos(float64(i) * turn)
	return far * cos, far * sin
}

// join sets the edges.
func (f *forces) join(springs [][2]int) {
	f.springs = springs
	count := make([]float64, len(f.bodies))
	for _, s := range springs {
		count[s[0]]++
		count[s[1]]++
	}
	f.pull, f.lean = f.pull[:0], f.lean[:0]
	for _, s := range springs {
		a, b := count[s[0]], count[s[1]]
		f.pull = append(f.pull, 1/min(a, b))
		f.lean = append(f.lean, a/(a+b))
	}
}

// tick moves everything a little.
func (f *forces) tick() {
	f.heat -= f.heat * cooling
	b := f.bodies
	for i := range b {
		p := &b[i]
		for k := i + 1; k < len(b); k++ {
			q := &b[k]
			dx, dy := q.x-p.x, q.y-p.y
			dx *= squeeze
			by := push * f.heat / max(dx*dx+dy*dy, 4)
			p.vx -= dx * by
			p.vy -= dy * by
			q.vx += dx * by
			q.vy += dy * by
		}
		p.vx -= p.x * drift * f.heat
		p.vy -= p.y * flatten * drift * f.heat
	}
	for i, s := range f.springs {
		p, q := &b[s[0]], &b[s[1]]
		dx, dy := q.x-p.x, q.y-p.y
		d := max(math.Hypot(dx, dy), 0.01)
		by := (d - length - (p.w+q.w)/4) / d * f.heat * f.pull[i]
		p.vx += dx * by * (1 - f.lean[i])
		p.vy += dy * by * (1 - f.lean[i])
		q.vx -= dx * by * f.lean[i]
		q.vy -= dy * by * f.lean[i]
	}
	for i := range b {
		p := &b[i]
		if i == f.held {
			p.x, p.y, p.vx, p.vy = f.hx, f.hy, 0, 0
			continue
		}
		p.vx *= keeps
		p.vy *= keeps
		p.x += p.vx
		p.y += p.vy
	}
	f.part()
}

// part moves nodes that are over each other apart, the way that's shorter.
func (f *forces) part() {
	b := f.bodies
	for range 2 {
		for i := range b {
			p := &b[i]
			for k := i + 1; k < len(b); k++ {
				q := &b[k]
				dx, dy := q.x-p.x, q.y-p.y
				ox, oy := (p.w+q.w)/2+breathe-math.Abs(dx), (p.h+q.h)/2+breathe-math.Abs(dy)
				if ox <= 0 || oy <= 0 {
					continue
				}
				mx, my := 0.0, math.Copysign(oy, dy)
				if ox < oy {
					mx, my = math.Copysign(ox, dx), 0
				}
				half := 0.5
				switch f.held {
				case i:
					half = 0
				case k:
					half = 1
				}
				p.x -= mx * half
				p.y -= my * half
				q.x += mx * (1 - half)
				q.y += my * (1 - half)
			}
		}
	}
}

// left returns how long it takes until it's at rest.
func (f *forces) left() time.Duration {
	if f.heat <= cold {
		return 0
	}
	return time.Duration(math.Ceil(math.Log(cold/f.heat)/math.Log(1-cooling))+1) * tick
}

// settle is at rest at once.
func (f *forces) settle() {
	for f.heat > cold {
		f.tick()
	}
	f.last = time.Time{}
}

// warm has it move again, from now on.
func (f *forces) warm(heat float64, now time.Time) {
	f.heat = max(f.heat, heat)
	if f.last.IsZero() {
		f.last = now
	}
}

// catchUp does the ticks up to now.
func (f *forces) catchUp(now time.Time) {
	for !f.last.IsZero() && now.Sub(f.last) >= tick {
		if f.heat <= cold {
			f.last = time.Time{}
			return
		}
		f.last = f.last.Add(tick)
		f.tick()
	}
}

// rect returns the cells of a node that's so large.
func (b *body) rect(size image.Point) image.Rectangle {
	at := image.Pt(int(math.Round(b.x-float64(size.X)/2)), int(math.Round(b.y/2-float64(size.Y)/2)))
	return image.Rectangle{Min: at, Max: at.Add(size)}
}
