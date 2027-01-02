// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"cmp"
	"math"
	"slices"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/petals/internal/blend"
)

// shown is a ridge as it is in a frame. Its places are in dots, from the top left of the
// ridges.
type shown struct {
	e *entry
	// place is how many steps it is from the front, and depth the same from 0 at the front
	// to 1 at the back.
	place, depth float64
	// left and right are its ends, base the row of a height of zero, and tall how many rows
	// the highest value takes.
	left, right, base int
	tall              float64
	// grown is how much of its height it has, and there how much of its color.
	grown, there float64
	// lift is how far it's at the front because it's pointed at.
	lift float64
}

// along returns where a column is along the axis, from 0 to 1.
func (s *shown) along(x float64) float64 { return (x - float64(s.left)) / float64(s.right-s.left) }

// scene is where the ridges of a frame are.
type scene struct {
	w, h   int // in dots
	places float64
	over   float64
	tilt   float64
	top    float64 // the value that's as high as they get
	normal bool    // whether each is as high as they get (see [Model.Normalize])
	blend  float64 // how much of Model.To has passed
	dim    float64 // how far the others make way for the one pointed at

	ridges []shown // from the front to the back
}

// leastApart returns how many dots two ridges are apart at least. If there's no room for
// that, those at the back don't show.
func (sc *scene) leastApart(down int) float64 {
	least := 2.0
	if down > 4 {
		least = float64(down) * 0.75 // a cell shows no more than two of them
	}
	return least * (1 + 0.8*sc.tilt) // those at the back are closer together than others
}

// room returns how many ridges there's room for.
func (sc *scene) room(down int) float64 {
	return max(float64(sc.h-1)/sc.leastApart(down)-min(sc.over, 3)+1, 1)
}

// last returns the place of the ridge at the back. Those further back are on their way out.
func (sc *scene) last() float64 { return sc.places - 1 + 1e-9 } // places may be rounded down

// scene works out where the ridges are, in w×h dots, with down of them to a
// row of cells. It puts them in buf.
func (m *Model) scene(st *Styles, buf []shown, w, h, down int, now time.Time) scene {
	lag := m.lag(st, now)
	sc := scene{
		w: w, h: h, over: m.overlap, tilt: m.tilt(st, now), top: m.top(st, now), normal: m.normal, blend: m.glide.At(1, st.Glide, now),
		dim: m.dimmed(st, now), ridges: buf[:0],
	}
	n := len(m.entries)
	sc.places = float64(m.places())
	if m.keep == 0 {
		sc.places -= lag // they move closer together to make room
	}
	if sc.blend < 1 {
		sc.places += m.spread * (1 - sc.blend)
	}
	sc.places = max(min(sc.places, sc.room(down)), 1)

	rise := m.rise.At(1, st.Rise, now)
	lifted := m.pointed()
	front := m.front.At(1, st.Hover, now)
	for i := n - 1; i >= 0; i-- {
		e := &m.entries[i]
		at := float64(n-1-i) - lag
		if sc.blend < 1 {
			at += e.shift * (1 - sc.blend)
		}
		if at <= -1 || at >= sc.places {
			continue
		}
		s := shown{e: e, place: at, grown: 1, there: 1}
		if at < 0 {
			s.grown = blend.Smoothstep(1 + at)
			s.there = min(2*(1+at), 1)
		}
		if left := sc.places - at; left < 1 {
			s.grown, s.there = s.grown*left, left
		}
		if rise < 1 {
			s.grown *= risen(rise, 1-at/max(sc.places-1, 1))
		}
		switch {
		case i == lifted:
			s.lift = front
		case e.seq == m.was:
			s.lift = 1 - front
		}
		sc.put(&s)
		if s.right-s.left > 0 {
			sc.ridges = append(sc.ridges, s)
		}
	}
	if sc.blend < 1 { // they may pass each other
		slices.SortStableFunc(sc.ridges, func(a, b shown) int { return cmp.Compare(a.place, b.place) })
	}
	return sc
}

// risen returns how high a ridge is once t of [Model.Rise] has passed. from is where it is,
// from 0 at the back to 1 at the front.
func risen(t, from float64) float64 {
	const each = 0.45 // how much of the time one takes
	return anim.OutCubic(min(max((t-from*(1-each))/each, 0), 1))
}

// In perspective, narrowing is how much smaller the ridges get towards the back, and crowding
// how much closer together.
const (
	narrowing = 0.75
	crowding  = 1.1
)

// receded returns how large what's at a depth is.
func receded(depth float64) float64 { return 1 / (1 + narrowing*depth) }

// put works out the place of a ridge.
func (sc *scene) put(s *shown) {
	steps := max(sc.places-1, 0)
	at := min(max(s.place, 0), steps)
	s.depth = at / max(steps, 1)
	base, tall, size := sc.at(at)
	s.base, s.tall = int(math.Round(base)), tall*s.grown
	s.left = sc.side(size)
	s.right = sc.w - s.left
}

// at returns the row of the base of a ridge that's so many steps from the front, how tall it
// is, and how wide, from 0 to 1. Steps can be past those that there's a place for.
func (sc *scene) at(place float64) (base, tall, size float64) {
	h, steps := float64(sc.h-1), max(sc.places-1, 0)
	apart := h / (steps + sc.over)
	base, tall, size = h-place*apart, apart*sc.over, 1
	if t := sc.tilt; t > 0 {
		depth := place / max(steps, 1)
		r := receded(depth)
		high := h * min(max(0.1*sc.over, sc.over/(steps+sc.over)), 0.75)
		far := (1 - 1/(1+crowding*depth)) / (1 - 1/(1+crowding))
		to := h - far*(h-high*receded(1))
		base += (to - base) * t
		tall += (high*r - tall) * t
		size += (r - size) * t
	}
	return base, tall, size
}

// side returns how many dots are beside a ridge of a width from 0 to 1.
func (sc *scene) side(size float64) int { return int(math.Round(float64(sc.w) * (1 - size) / 2)) }

// leftOf returns where a ridge starts whose base is in a row of dots.
func (sc *scene) leftOf(row int) int {
	if sc.tilt == 0 {
		return 0
	}
	near, far := 0.0, max(sc.places-1, 0)
	for range 16 {
		middle := (near + far) / 2
		if base, _, _ := sc.at(middle); base > float64(row) {
			near = middle
		} else {
			far = middle
		}
	}
	_, _, size := sc.at(far)
	return sc.side(size)
}

// height returns how high a ridge is in a column of dots, from 0 to 1.
func (sc *scene) height(s *shown, x int) float64 {
	top := sc.top
	if sc.normal {
		top = s.e.top(sc.blend)
	}
	if top <= 0 {
		return 0
	}
	return min(s.e.height(s.along(float64(x)), s.along(float64(x+1)), sc.blend)/top, 1)
}

// crest returns the row of a ridge in a column of dots.
func (sc *scene) crest(s *shown, x int) int {
	return max(s.base-int(math.Round(sc.height(s, x)*s.tall)), 0)
}

// under returns the ridge that's at a place, which may be a little above it.
func (sc *scene) under(x, y, slack int) *shown {
	for i := range sc.ridges {
		s := &sc.ridges[i]
		if x >= s.left && x < s.right && y >= sc.crest(s, x)-slack {
			return s
		}
	}
	return nil
}
