// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"cmp"
	"math"
	"slices"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/safe"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Ridge is how values are spread at one moment, or for one of some things to compare.
type Ridge struct {
	// Key tells the ridge from the others when they're replaced. If it's empty, that's
	// Label, or without one, its place.
	Key string
	// Label is at the side of the ridge, such as a name or a time.
	Label string
	// Values are the heights, evenly spaced along the axis, such as the counts of a
	// [chart.Histogram]. What's below zero or isn't a number counts as zero.
	Values []float64
	// Tone gives the ridge a color that means something, whatever the [Coloring]. Zero,
	// which is [style.Neutral], is none.
	Tone style.Tone
}

// entry is a ridge, and what's worked out from it once.
type entry struct {
	Ridge

	seq    int // one more for each ridge that came in
	turn   int // which of the colors of [ByRidge] it has
	label  string
	width  int // of label
	curve  curve
	from   *curve // what it glides from with [Model.To], or nil
	total  float64
	picked float64 // how much of total is highlighted
	shift  float64 // how many steps further back it was before [Model.To]
}

func (e *entry) key(i int) any {
	if k := cmp.Or(e.Key, e.Label); k != "" {
		return k
	}
	return i
}

// curve is a smooth line through values. It doesn't go above or below the two values that
// it's between.
type curve struct {
	values, slopes []float64
	peak           float64 // the highest of values
}

// newCurve returns the curve through values, after Fritsch and Carlson.
func newCurve(values []float64) curve {
	n := len(values)
	c := curve{values: make([]float64, n), slopes: make([]float64, n)}
	for i, v := range values {
		if v > 0 && !math.IsInf(v, 1) {
			c.values[i] = v
			c.peak = max(c.peak, v)
		}
	}
	for i := 1; i < n-1; i++ {
		before, after := c.values[i]-c.values[i-1], c.values[i+1]-c.values[i]
		if before*after > 0 {
			c.slopes[i] = 2 * before * after / (before + after)
		}
	}
	return c
}

// at returns the height at a place between the values, which are at 0, 1, 2 and so on.
func (c *curve) at(x float64) float64 {
	n := len(c.values)
	switch {
	case n == 0:
		return 0
	case x <= 0:
		return c.values[0]
	case x >= float64(n-1):
		return c.values[n-1]
	}
	i := int(x)
	t := x - float64(i)
	a, b := c.values[i], c.values[i+1]
	if a == b {
		return a
	}
	s := t * t * (3 - 2*t)
	return a + (b-a)*s + t*(1-t)*((1-t)*c.slopes[i]-t*c.slopes[i+1])
}

// over returns the height of the part of the curve from one place along the axis to another,
// which are from 0 to 1. If there are values in it, it's the highest, so that no peak is lost.
func (c *curve) over(from, to float64) float64 {
	n := float64(len(c.values))
	if n == 0 {
		return 0
	}
	first, last := int(math.Ceil(from*n-0.5)), int(math.Ceil(to*n-0.5))
	if last-first < 2 {
		return c.at((from+to)/2*n - 0.5)
	}
	return slices.Max(c.values[max(first, 0):min(last, len(c.values))])
}

// height returns how high the ridge is over a part of the axis, once t of a glide has passed.
func (e *entry) height(from, to, t float64) float64 {
	v := e.curve.over(from, to)
	if e.from == nil || t >= 1 {
		return v
	}
	was := e.from.over(from, to)
	return was + (v-was)*t
}

// top returns the value that's as high as the ridge gets if it's normalized, once t of a glide
// has passed.
func (e *entry) top(t float64) float64 {
	switch {
	case e.from == nil || t >= 1 || e.from.peak == 0: // it rises from nothing
		return e.curve.peak
	case e.curve.peak == 0: // it sinks to nothing
		return e.from.peak
	}
	return e.from.peak + (e.curve.peak-e.from.peak)*t
}

// now returns the values that the ridge shows once t of a glide has passed, to glide on from.
func (e *entry) now(t float64) *curve {
	if e.from == nil || t >= 1 {
		c := e.curve // not a pointer into entries, which would keep all of them
		return &c
	}
	n := max(len(e.curve.values), len(e.from.values))
	out := make([]float64, n)
	for i := range out {
		out[i] = e.height(float64(i)/float64(n), float64(i+1)/float64(n), t)
	}
	c := newCurve(out)
	c.peak = e.top(t)
	return &c
}

// add puts a ridge at the front.
func (m *Model) add(r Ridge) {
	r.Values = slices.Clone(r.Values)
	e := entry{Ridge: r, seq: m.next, turn: m.next, label: safe.Line(r.Label), curve: newCurve(r.Values)}
	e.width = ansi.StringWidth(e.label)
	for _, v := range e.curve.values {
		e.total += v
	}
	m.next++
	m.entries = append(m.entries, e)
}

// SetRidges replaces the ridges, from the back to the front.
func (m *Model) SetRidges(ridges ...Ridge) *Model {
	m.replace(ridges)
	m.slide.Stop()
	m.glide.Stop()
	m.grow.Stop()
	return m
}

func (m *Model) replace(ridges []Ridge) {
	pointed, was := m.pointed(), any(nil)
	if pointed >= 0 {
		was = m.entries[pointed].key(pointed)
	}
	m.entries = nil
	for i, r := range ridges {
		m.add(r)
		if e := &m.entries[i]; was != nil && e.key(i) == was {
			m.aim.seq, m.was = e.seq, -1
		}
	}
	m.newest = m.next - 1
	m.drop(0)
	m.measure()
}

// To is [Model.SetRidges], but the ridges glide to their new shapes and places, and new ones
// rise from nothing. It tells by [Ridge.Key] which ridge is which, so they can be in another
// order, for example sorted by something else. Run the command that it returns, which draws the frames of that.
func (m *Model) To(ridges ...Ridge) tea.Cmd {
	st := m.styles.Get()
	now, tr := m.now(), st.Glide
	if !moves(tr) {
		m.SetRidges(ridges...)
		return nil
	}
	t, top := m.glide.At(1, tr, now), m.top(&st, now)
	type old struct {
		curve *curve
		at    float64
		turn  int
	}
	lag, n := m.lag(&st, now), len(m.entries)
	was := make(map[any]old, n)
	for i := range m.entries {
		e := &m.entries[i]
		at := float64(n-1-i) - lag
		was[e.key(i)] = old{e.now(t), at + e.shift*(1-t), e.turn}
	}
	places := float64(m.places()) + m.spread*(1-t)
	if m.keep == 0 {
		places -= lag
	}
	m.replace(ridges)
	if m.spread = 0; n > 0 {
		m.spread = places - float64(m.places())
	}
	for i := range m.entries {
		e := &m.entries[i]
		if o, ok := was[e.key(i)]; ok {
			e.from, e.shift, e.turn = o.curve, o.at-float64(len(m.entries)-1-i), o.turn
		} else {
			e.from = &curve{}
		}
	}
	m.slide.Stop()
	m.rescale(&st, top, now) // takes as long, so the frames of one are enough
	return m.glide.Start(0, tr, now)
}

// Push adds a ridge at the front, and the others move back. With [Model.Keep], the last one
// goes. Run the command that it returns, which draws the frames of that. If they aren't to
// move (see [bloomfx.dev/bloom/anim.SetMotion]), they're a step further back at once.
func (m *Model) Push(r Ridge) tea.Cmd {
	st := m.styles.Get()
	now, tr := m.now(), m.step(&st)
	top, lag := m.top(&st, now), min(m.lag(&st, now)+1, mostBehind)
	if !moves(tr) {
		lag = 0
	}
	pointed := m.pointed() >= 0
	m.add(r)
	m.drop(lag)
	m.measure()
	var cmds []tea.Cmd
	if grow := m.rescale(&st, top, now); lag == 0 || tr.Duration < st.Glide.Duration {
		cmds = append(cmds, grow) // otherwise the frames of the slide are enough
	}
	m.slide.Stop()
	if lag > 0 {
		cmds = append(cmds, m.slide.Start(lag, tr, now))
	}
	if pointed && m.pointed() < 0 && st.Hover.Enabled() { // it was the last one
		cmds = append(cmds, m.dim.Start(1, st.Hover, now))
	}
	return tea.Batch(cmds...)
}

// mostBehind is how many steps the ridges have left to go at most. If more come in faster
// than that, some skip ahead.
const mostBehind = 3

// moves reports whether tr can move cells.
func moves(tr style.Transition) bool { return tr.Enabled() && tr.Move }

// step returns how the ridges move back by one.
func (m *Model) step(st *Styles) style.Transition {
	tr := st.Slide
	if m.pace > 0 && moves(tr) {
		tr.Duration, tr.Ease = m.pace, nil
	}
	return tr
}

// lag returns how many steps the ridges still have to go back.
func (m *Model) lag(st *Styles, now time.Time) float64 { return m.slide.At(0, m.step(st), now) }

// drop removes the ridges that there's no place for. With a lag, some are still leaving.
func (m *Model) drop(lag float64) {
	if m.keep == 0 {
		return
	}
	if n := len(m.entries) - m.keep - int(math.Ceil(lag)); n > 0 {
		// An append to what's left copies only that once it needs more memory.
		clear(m.entries[:n])
		m.entries = m.entries[n:]
	}
}

// places returns how many ridges there's a place for.
func (m *Model) places() int {
	if m.keep > 0 {
		return m.keep
	}
	return len(m.entries)
}

// measure works out what's the same for all ridges.
func (m *Model) measure() {
	m.peak, m.labels, m.fit = 0, 0, m.scale()
	from, to := m.marked()
	for i := range m.entries {
		e := &m.entries[i]
		m.peak = max(m.peak, e.curve.peak)
		m.labels = max(m.labels, e.width)
		e.picked = 0
		for k, v := range e.curve.values {
			if at := (float64(k) + 0.5) / float64(len(e.curve.values)); at >= from && at <= to {
				e.picked += v
			}
		}
	}
	if m.most > 0 {
		m.peak = m.most
	}
}

// rescale has the heights glide to those for a new highest value, from those for the one
// before.
func (m *Model) rescale(st *Styles, from float64, now time.Time) tea.Cmd {
	tr := st.Glide
	if from == m.peak || from == 0 || !moves(tr) {
		if from != m.peak {
			m.grow.Stop()
		}
		return nil
	}
	return m.grow.Start(from, tr, now)
}

// top returns the value that's as high as ridges get.
func (m *Model) top(st *Styles, now time.Time) float64 { return m.grow.At(m.peak, st.Glide, now) }

// Ridges returns the ridges from the back to the front, without any that are on their way
// out.
func (m *Model) Ridges() []Ridge {
	all := m.entries[max(len(m.entries)-m.places(), 0):]
	out := make([]Ridge, len(all))
	for i := range all {
		out[i] = all[i].Ridge
	}
	return out
}
