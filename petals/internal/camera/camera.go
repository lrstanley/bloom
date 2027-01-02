// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package camera moves what's in sight of an axis, such as the time of a chart. It zooms around
// a place, flies to another one, and coasts when a drag lets go of it.
//
// It has no messages. The commands it returns draw the frames, and [Camera.At] says where it is
// in each of them, so a petal without an Update can move.
package camera

import (
	"math"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// View is the part of an axis that's in sight, in the units of the axis.
type View struct{ Lo, Size float64 }

// Hi returns where the view ends.
func (v View) Hi() float64 { return v.Lo + v.Size }

// Has reports whether some of what's between lo and hi is in v.
func (v View) Has(lo, hi float64) bool { return hi >= v.Lo && lo <= v.Hi() }

// alike is how far apart two views can be, in the size of one, and still count as the same.
// Rounding is how much of a number far from zero is lost to that, such as a time since 1970.
const (
	alike    = 1e-9
	rounding = 0x1p-50
)

// Near reports whether v and o are the same, but for rounding.
func (v View) Near(o View) bool {
	off := alike*o.Size + rounding*math.Abs(o.Lo)
	return math.Abs(v.Lo-o.Lo) <= off && math.Abs(v.Size-o.Size) <= off
}

type motion uint8

const (
	still motion = iota
	zooming
	sliding
	flying
	coasting
)

// Camera is what's in sight of an axis, and how that changes. Give it its limits with
// [Camera.Limit] before anything else. The zero value is at rest.
type Camera struct {
	whole View    // all of the axis
	least float64 // the least that can be in sight

	from, to View
	within   View // what was there as it began to move, which the way there stays in
	motion   motion
	began    time.Time
	takes    time.Duration
	ease     func(float64) float64
	until    time.Time // when the last frame that was asked for is due

	at, part float64 // zooming: the place that stays, and how far across the view it is
	path     path    // flying
	speed    float64 // coasting, in units per second
}

// Limit sets the whole of the axis, and the least of it that can be in sight.
func (c *Camera) Limit(whole View, least float64) { c.whole, c.least = whole, min(least, whole.Size) }

// Whole returns all of the axis.
func (c *Camera) Whole() View { return c.whole }

// fit returns the view nearest to v that's within the limits.
func (c *Camera) fit(v View) View { return v.fit(c.whole, c.least) }

func (v View) fit(whole View, least float64) View {
	size := min(max(v.Size, least), whole.Size)
	lo := v.Lo + (v.Size-size)/2
	return View{min(max(lo, whole.Lo), whole.Hi()-size), size}
}

// At returns what's in sight now.
func (c *Camera) At(now time.Time) View {
	if !c.Moving(now) {
		return c.fit(c.to)
	}
	return c.fit(c.way(now.Sub(c.began)).fit(c.within, 0))
}

// way returns where a moving camera is after a while, which can be past the end of the axis.
func (c *Camera) way(past time.Duration) View {
	if c.motion == coasting {
		return View{c.from.Lo + c.speed*drag.Seconds()*(1-math.Exp(-past.Seconds()/drag.Seconds())), c.from.Size}
	}
	t := min(max(float64(past)/float64(c.takes), 0), 1)
	if c.ease != nil {
		t = c.ease(t)
	}
	switch c.motion {
	case zooming:
		size := c.from.Size * math.Pow(c.to.Size/c.from.Size, t)
		return View{c.at - c.part*size, size}
	case flying:
		return c.path.at(t)
	case sliding, still, coasting:
	}
	return View{c.from.Lo + (c.to.Lo-c.from.Lo)*t, c.from.Size + (c.to.Size-c.from.Size)*t}
}

// Goal returns what's in sight once the camera is at rest.
func (c *Camera) Goal() View { return c.fit(c.to) }

// Moving reports whether the camera is still on its way.
func (c *Camera) Moving(now time.Time) bool {
	return c.motion != still && now.Before(c.began.Add(c.takes))
}

// Left returns how long it takes until the camera is at rest, for what moves several of them and
// draws the frames of all at once.
func (c *Camera) Left(now time.Time) time.Duration {
	if !c.Moving(now) {
		return 0
	}
	return c.began.Add(c.takes).Sub(now)
}

// Set is there at once.
func (c *Camera) Set(v View) { c.to, c.motion = c.fit(v), still }

// Follow keeps on to where the camera goes as that moves, such as with new data at the end of the
// axis. At rest, it's there at once.
func (c *Camera) Follow(to View, now time.Time) {
	if !c.Moving(now) {
		c.Set(to)
		return
	}
	was := c.Goal()
	if to = c.fit(to); to.Near(was) {
		return
	}
	by := to.Lo - was.Lo
	c.at += by + c.part*(to.Size-was.Size)
	c.from.Lo += by
	lo := min(c.within.Lo, to.Lo)
	c.within = View{lo, max(c.within.Hi(), to.Hi()) - lo}
	if c.to = to; c.motion == flying {
		c.path = newPath(c.from, to)
	}
}

// Join moves the way o does from now on, within the limits that c has. The frames that were asked
// for to draw o draw c too.
func (c *Camera) Join(o *Camera) {
	whole, least := c.whole, c.least
	*c = *o
	c.Limit(whole, least)
}

// Hold stops the camera where it is, such as when a button goes down.
func (c *Camera) Hold(now time.Time) { c.Set(c.At(now)) }

// start begins a motion from where the camera is, and returns the command that draws the frames
// of it.
func (c *Camera) start(m motion, to View, takes time.Duration, ease func(float64) float64, now time.Time) tea.Cmd {
	c.from, c.within = c.At(now), c.whole
	c.motion, c.to, c.began, c.takes, c.ease = m, to, now, takes, ease
	cmd := redraw.Frames(c.until.Sub(now), takes) // some are on their way already
	if end := now.Add(takes); end.After(c.until) {
		c.until = end
	}
	return cmd
}

// Zoom makes what's in sight so many times as long. What's at a place of the axis stays where it
// is on screen. Another step before it's there goes on from where the last one goes to.
func (c *Camera) Zoom(times, at float64, tr style.Transition, now time.Time) tea.Cmd {
	v := c.At(now)
	size := v.Size
	if c.motion == zooming && c.Moving(now) {
		size = c.to.Size
	}
	to, at, part := c.around(v, at, size*times)
	if to.Near(c.Goal()) {
		return nil
	}
	if !tr.Enabled() || !tr.Move {
		c.Set(to)
		return nil
	}
	cmd := c.start(zooming, to, tr.Duration, tr.Ease, now)
	c.at, c.part = at, part
	return cmd
}

// ZoomGoal is Zoom for a place in the view that the camera goes to, which needn't be in sight yet.
func (c *Camera) ZoomGoal(times, at float64, tr style.Transition, now time.Time) tea.Cmd {
	v := c.Goal()
	to, _, _ := c.around(v, at, v.Size*times)
	return c.Slide(to, tr, now)
}

// around returns a view that's so long, with a place as far across it as in v, and how far that
// is. A place outside of v is at the end that it's nearest to.
func (c *Camera) around(v View, at, size float64) (to View, place, part float64) {
	size = c.fit(View{Size: size}).Size
	part = min(max((at-v.Lo)/v.Size, 0), 1)
	place = v.Lo + part*v.Size
	return c.fit(View{place - part*size, size}), place, part
}

// Slide goes to a view in a straight line, such as for a key that scrolls.
func (c *Camera) Slide(to View, tr style.Transition, now time.Time) tea.Cmd {
	to = c.fit(to)
	if to.Near(c.Goal()) {
		return nil
	}
	if !tr.Enabled() || !tr.Move {
		c.Set(to)
		return nil
	}
	return c.start(sliding, to, tr.Duration, tr.Ease, now)
}

// Fly goes to a view that can be far away. It zooms out on the way, as far as it takes to see
// both ends of it, and in again, so it's clear where that is from here. The further it goes, the
// longer it takes.
func (c *Camera) Fly(to View, tr style.Transition, now time.Time) tea.Cmd {
	to = c.fit(to)
	if to.Near(c.Goal()) {
		return nil
	}
	if !tr.Enabled() || !tr.Move {
		c.Set(to)
		return nil
	}
	p := newPath(c.At(now), to)
	const most = 4
	takes := time.Duration(float64(tr.Duration) * min(1+p.length/2, most))
	cmd := c.start(flying, to, takes, tr.Ease, now)
	c.path = p
	return cmd
}

// Motions returns how a chart zooms and flies in a theme, and whether it coasts.
func Motions(th *style.Theme) (zoom, fly style.Transition, coast bool) {
	zoom, fly = th.Motion(style.MotionDialog), th.Motion(style.MotionFeedback)
	fly.Ease = blend.Smoothstep
	return zoom, fly, fly.Enabled() && fly.Move
}

// drag is how long it takes a coasting camera to lose about two thirds of its speed.
const drag = 220 * time.Millisecond

// Coast goes on at a speed, in units per second, and slows down. It's at rest once what's left
// is less than least units.
func (c *Camera) Coast(speed, least float64, now time.Time) tea.Cmd {
	v := c.At(now)
	// Never by more than what's in sight, or nothing of it would be left to follow.
	most := v.Size / drag.Seconds()
	speed = min(max(speed, -most), most)
	far := speed * drag.Seconds()
	to := c.fit(View{v.Lo + far, v.Size})
	if math.Abs(far) <= least || to.Near(v) {
		return nil
	}
	takes := time.Duration(math.Log(math.Abs(far)/least) * float64(drag))
	// It stops early at the end of the axis.
	if part := (to.Lo - v.Lo) / far; part < 1 {
		takes = min(takes, time.Duration(-math.Log(1-part)*float64(drag)))
	}
	cmd := c.start(coasting, to, takes, nil, now)
	c.speed = speed
	return cmd
}

// path is the way from one view to another that looks the smoothest: as even a change as
// possible of what's in sight, whether that's from zooming or moving. See van Wijk and Nuij,
// "Smooth and efficient zooming and panning", 2003.
type path struct {
	from, to View
	length   float64
	r0, sign float64
	apart    bool // or else it only zooms
}

// rho is how much a path zooms out rather than moves. About 1.4 looks the best to most people.
const rho = math.Sqrt2

func newPath(from, to View) path {
	p := path{from: from, to: to, sign: 1}
	u := (to.Lo + to.Size/2) - (from.Lo + from.Size/2)
	if u < 0 {
		u, p.sign = -u, -1
	}
	w0, w1 := from.Size, to.Size
	if u <= 1e-6*max(w0, w1) {
		p.length = math.Abs(math.Log(w1/w0)) / rho
		return p
	}
	p.apart = true
	const r2 = rho * rho
	p.r0 = -math.Asinh((w1*w1 - w0*w0 + r2*r2*u*u) / (2 * w0 * r2 * u))
	r1 := -math.Asinh((w1*w1 - w0*w0 - r2*r2*u*u) / (2 * w1 * r2 * u))
	p.length = (r1 - p.r0) / rho
	return p
}

// at returns the view that's t of the way, from 0 to 1.
func (p *path) at(t float64) View {
	if t >= 1 {
		return p.to
	}
	w, mid := p.from.Size*math.Pow(p.to.Size/p.from.Size, t), p.from.Lo+p.from.Size/2
	if p.apart {
		s := rho*t*p.length + p.r0
		w = p.from.Size * math.Cosh(p.r0) / math.Cosh(s)
		mid += p.sign * p.from.Size / (rho * rho) * (math.Cosh(p.r0)*math.Tanh(s) - math.Sinh(p.r0))
	} else {
		mid += (p.to.Lo + p.to.Size/2 - mid) * t
	}
	return View{mid - w/2, w}
}
