// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"math"
	"time"

	"bloomfx.dev/bloom/anim"
	tea "charm.land/bubbletea/v2"
)

// glide springs the fractions that a gauge draws to new ones. They share their
// frames, so that a gauge with many values isn't drawn more often than one.
type glide struct {
	now     func() time.Time
	frames  anim.Ticker
	springs []anim.Value // one for each fraction
}

func newGlide() glide { return glide{now: time.Now, frames: anim.NewTicker()} }

// at returns fraction i as it's drawn now.
func (g *glide) at(i int) float64 { return min(max(g.springs[i].Float(), 0), 1) }

// set jumps to the fractions to.
func (g *glide) set(to []float64) {
	g.springs = make([]anim.Value, len(to))
	for i, f := range to {
		g.springs[i] = anim.NewValue(f)
	}
	g.frames.Stop()
}

// move moves springs, which take the place of those there were, to the fractions
// in to. Those already moving keep their speed. It jumps there if the spring has
// no frequency, or if the styles or the program allow less than full motion.
func (g *glide) move(springs []anim.Value, to []float64, spring [2]float64, level anim.MotionLevel) tea.Cmd {
	if spring[0] <= 0 || max(level, anim.Motion()) != anim.Full {
		g.set(to)
		return nil
	}
	now, moving := g.now(), false
	for i, f := range to {
		// Up to now, it moves to where it was going.
		if !springs[i].Advance(now) {
			springs[i] = anim.NewValue(springs[i].Float(), anim.Spring(spring[0], spring[1]))
		}
		springs[i].SetTarget(f, now)
		moving = moving || springs[i].Animating()
	}
	g.springs = springs
	if !moving {
		return nil
	}
	return g.frames.Start()
}

// update handles the frames of the move, and reports whether it used msg.
func (g *glide) update(msg tea.Msg) (tea.Cmd, bool) {
	was := g.frames.Animating()
	cmd := g.frames.Update(msg)
	if cmd == nil && was == g.frames.Animating() {
		return nil, false
	}
	if !g.advance(g.now()) {
		g.frames.Stop()
		return nil, true
	}
	return cmd, true
}

// advance moves the fractions to where they are at now, and reports whether any
// is still moving.
func (g *glide) advance(now time.Time) (moving bool) {
	for i := range g.springs {
		moving = g.springs[i].Advance(now) || moving
	}
	return moving
}

// fraction returns how much of most v is, from 0 to 1.
func fraction(v, most float64) float64 {
	f := v / most
	if math.IsNaN(f) {
		return 0
	}
	return min(max(f, 0), 1)
}

// maxRoom is a size that no screen has. A gauge given more than that is drawn at
// its natural size, such as in a [bloom.Scroll].
const maxRoom = 1 << 12

// within returns room, or natural if there's no limit on the room.
func within(room, natural int) int {
	if room > maxRoom {
		return natural
	}
	return room
}
