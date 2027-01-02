// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

// Crosshair is a place on the axis that the data of several plots go along, which all of
// them show. Keep one in the model, and give it to each with [Plot.CrosshairFrom]:
//
//	m.cpu.CrosshairFrom(&m.cross)
//	m.memory.CrosshairFrom(&m.cross)
//
// Once the pointer or the keys move the crosshair of one, the others have theirs at the
// same value, each with its own data there. They follow one with [ReachNear] too, but don't
// show one if they have that or [ReachNone] themselves. Its zero value is ready to use.
type Crosshair struct {
	over, keys *Plot // the last ones that the pointer and the keys moved it in
	value      float64
	set        bool
}

// Set puts the crosshair at a value, such as the time of the line of a log that's under the
// cursor. It's there while the user doesn't move it, and again once they're done.
func (c *Crosshair) Set(v float64) { c.value, c.set = v, finite(v) }

// Clear takes away the crosshair of [Crosshair.Set].
func (c *Crosshair) Clear() { c.set = false }

// At returns the value that the crosshair is at, for example to show what else happened
// then. It reports false if it isn't anywhere.
func (c *Crosshair) At() (v float64, ok bool) {
	_, v, ok = c.lead()
	return v, ok
}

// lead returns the plot that the others follow, or nil if it's the program that they do, and
// where its crosshair is.
func (c *Crosshair) lead() (from *Plot, v float64, ok bool) {
	for _, p := range [...]*Plot{c.over, c.keys} {
		if p == nil {
			continue
		}
		if p.focus != nil { // it may have moved since that one was drawn
			p.drawn.away = !p.Focused()
		}
		if hits := p.hitsAt(p.aim, nil); len(hits) > 0 {
			return p, hits[0].place(p.drawn.main), true
		}
	}
	return nil, c.value, c.set
}

// CrosshairFrom makes the plot share its crosshair with the others that have c. Without it,
// the plot has one of its own.
func (m *Plot) CrosshairFrom(c *Crosshair) *Plot { m.cross = c; return m }

// aimAt moves the crosshair.
func (m *Plot) aimAt(a aim) {
	m.aim = a
	switch c := m.cross; {
	case c == nil:
	case a.by == aimPointer:
		c.over = m
	case a.by == aimKeys:
		c.over, c.keys = nil, m
	}
}

// aimed returns where the crosshair is meant to be: where the user has it in this plot, or
// else in another one.
func (m *Plot) aimed() aim {
	if m.aim.by == aimPointer || m.cross == nil || m.reach != ReachColumn {
		return m.aim
	}
	from, v, ok := m.cross.lead()
	if from == m || from == nil && m.aim.by == aimKeys && !m.drawn.away {
		return m.aim
	}
	if s := [2]*Scale{&m.drawn.area.XScale, &m.drawn.area.YScale}[m.drawn.main]; !ok || s.At(v) < 0 || s.At(v) > 1 {
		return m.aim
	}
	return aim{by: aimShared, at: hit{x: v, y: v}}
}
