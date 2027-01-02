// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"math"
	"math/rand/v2"
	"slices"

	"bloomfx.dev/bloom"
)

// kind is what became of an event.
type kind int

const (
	served kind = iota
	cached
	slow
	failed // which stops partway, and goes out
)

// speeds is how much of the strip each kind of event crosses in a second.
var speeds = [failed + 1]float64{served: 0.45, cached: 0.8, slow: 0.16, failed: 0.35}

// failsAt is where on the strip an event that fails stops.
const failsAt = 0.6

// event crosses the strip from left to right.
type event struct {
	kind  kind
	at    float64 // how far across it is, from 0 to 1
	speed float64
	lane  float64 // from 0 at the top to 1
}

// flow is a strip of events with fading tails. A tail is easier to draw as a
// whole than pixel by pixel, so Layout draws them into a slice, which the
// pixels then read.
type flow struct {
	st     *styles
	rand   *rand.Rand
	events []event
	due    float64 // events to add, of which whole ones are added
	px     []color.NRGBA
}

func newFlow(st *styles) flow {
	return flow{st: st, rand: rand.New(rand.NewPCG(4, 2))} //nolint:gosec // it's to be the same each time
}

// burst adds n events, spread out over what comes before the strip.
func (f *flow) burst(n int) {
	for range n {
		k := served
		switch r := f.rand.Float64(); {
		case r > 0.94:
			k = failed
		case r > 0.82:
			k = slow
		case r > 0.5:
			k = cached
		}
		f.events = append(f.events, event{
			kind:  k,
			at:    -f.rand.Float64() * float64(n) / 400,
			speed: speeds[k] * (0.8 + 0.4*f.rand.Float64()),
			lane:  f.rand.Float64(),
		})
	}
}

// step moves the events on by dt seconds, drops those that are done, and adds
// new ones, more or fewer as time goes on.
func (f *flow) step(t, dt float64) {
	for f.due += dt * (22 + 16*math.Sin(t*0.7)); f.due >= 1; f.due-- {
		f.burst(1)
	}
	kept := f.events[:0]
	for _, e := range f.events {
		e.at += e.speed * dt
		end := 1.4 // its tail is past the edge too
		if e.kind == failed {
			end = 0.9
		}
		if e.at < end {
			kept = append(kept, e)
		}
	}
	f.events = kept
}

// Layout implements [bloom.Component].
func (f *flow) Layout(ctx bloom.Context) bloom.Child {
	w, h := ctx.Width(), 2*ctx.Height()
	f.px = slices.Grow(f.px[:0], w*h)[:w*h]
	clear(f.px) // to transparent
	for _, e := range f.events {
		f.draw(e, w, h)
	}
	return bloom.Pixels(func(x, y, _, _ int) color.Color { return f.px[y*w+x] })
}

// draw draws e and its tail, which is longer the faster e is. Where it crosses
// another, the brighter one shows.
func (f *flow) draw(e event, w, h int) {
	at, glow, c := e.at, 1.0, f.st.events[e.kind]
	if e.kind == failed && at > failsAt {
		at, glow = failsAt, 1-(at-failsAt)/(0.9-failsAt)
	}
	y := int(e.lane * float64(h))
	head, tail := int(math.Floor(at*float64(w))), max(e.speed*0.28*float64(w), 3)
	for i := range int(tail) + 1 {
		x := head - i
		if x < 0 || x >= w {
			continue
		}
		left := 1 - float64(i)/(tail+1)
		if c.A = u8(left * left * glow); c.A > f.px[y*w+x].A {
			f.px[y*w+x] = c
		}
	}
}
