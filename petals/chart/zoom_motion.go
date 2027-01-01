// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"time"

	"bloomfx.dev/petals/internal/camera"
	tea "charm.land/bubbletea/v2"
)

// lens is the camera of an axis, in the spots of its scale (see [Scale.spot]). It goes to the
// part that's in sight, and is what the plot is drawn from on the way.
type lens struct {
	camera.Camera

	kind scaleKind // whose spots they are
}

// travel is how the plot gets to what comes into sight.
type travel uint8

const (
	jump  travel = iota // at once
	slide               // in a straight line
	fly                 // from further away on the way, for what can be far
)

// leastRatio is the least that can be in sight, for each unit that the spots are from zero. Any
// closer, numbers can't tell them apart.
const leastRatio = 2e-12

// moving reports whether what's in sight of an axis is still on its way.
func (m *Plot) moving(axis int) bool {
	d := &m.drawn
	return !d.ahead && (axis == d.main || m.zoom == ZoomBoth) && m.cams[axis].Moving(d.now)
}

// view returns a part of an axis as its camera has it, and seen the other way around.
func (m *Plot) view(axis int, in section) camera.View {
	s := m.whole(axis)
	lo := s.spot(in.lo)
	return camera.View{Lo: lo, Size: s.spot(in.hi) - lo}
}

func (m *Plot) seen(axis int, v camera.View) section {
	s := m.whole(axis)
	return section{s.valueOf(v.Lo), s.valueOf(v.Hi())}
}

// follow keeps the camera of an axis on what's in sight, which new data can move. If the program
// asked for that, it's there at once, or along with the plot that leads.
func (m *Plot) follow(axis int, asked *request) {
	d, c := &m.drawn, &m.cams[axis]
	if d.ahead && asked == nil {
		return
	}
	kind := m.scale(axis).kind
	whole, to := m.view(axis, d.full[axis]), m.view(axis, d.sight[axis])
	least := max(math.Abs(whole.Lo), math.Abs(whole.Hi()))
	if kind == logScale {
		least = max(least, 1)
	}
	c.Limit(whole, least*leastRatio)
	switch {
	case asked != nil && asked.lead != nil && asked.lead.kind == kind:
		c.Join(&asked.lead.Camera)
		c.Follow(to, d.now)
	case asked != nil, c.kind != kind, !m.moving(axis):
		c.Set(to)
	default:
		c.Follow(to, d.now)
	}
	c.kind = kind
}

// start brings the cameras to what's in sight, and returns the command that draws the frames
// on the way.
func (m *Plot) start(how travel) tea.Cmd {
	var cmds [2]tea.Cmd
	now, st := time.Time{}, PlotStyles{}
	if how != jump {
		now, st = m.now(), m.styles.Get()
	}
	for axis := range m.cams {
		c, full := &m.cams[axis], m.drawn.full[axis]
		if full.lo >= full.hi {
			continue
		}
		switch to := m.view(axis, m.drawn.sight[axis]); {
		case how == jump:
			c.Set(to)
		case how == fly && m.zoom == ZoomAlong:
			cmds[axis] = c.Fly(to, st.Fly, now)
		default: // both axes arrive at the same time
			cmds[axis] = c.Slide(to, st.Zoom, now)
		}
	}
	return tea.Batch(cmds[:]...)
}

// act goes to what the user brought into sight, and tells the program. Frames draw what moves
// already.
func (m *Plot) act(changed bool, how travel, frames ...tea.Cmd) tea.Cmd {
	if !changed {
		return tea.Batch(frames...)
	}
	frames = append(frames, m.start(how))
	if m.onZoom != nil {
		in := m.drawn.sight[m.drawn.main]
		frames = append(frames, m.onZoom(in.lo, in.hi))
	}
	return tea.Batch(frames...)
}

// hold stops the plot where it is, for a button that goes down on it.
func (m *Plot) hold() tea.Cmd {
	now, changed := m.now(), false
	for axis := range m.cams {
		if c := &m.cams[axis]; m.zooms(axis) && c.Moving(now) {
			c.Hold(now)
			changed = m.look(axis, m.seen(axis, c.Goal())) || changed
		}
	}
	return m.act(changed, jump)
}

// coast lets an axis go on at a speed, in times what's in sight per second.
func (m *Plot) coast(axis int, speed float64) (cmd tea.Cmd, changed bool) {
	d, c := &m.drawn, &m.cams[axis]
	c.Set(m.view(axis, d.sight[axis]))
	size := c.Goal().Size
	cells := float64([2]int{d.plot.Dx(), d.plot.Dy()}[axis])
	const dots = 4 // in a cell, of which the last that it moves by is one
	cmd = c.Coast(speed*size, size/max(cells, 1)/dots, m.now())
	return cmd, m.look(axis, m.seen(axis, c.Goal()))
}

// spotAt returns the spot of an axis that's at a cell now. The plot can have moved on since it
// was drawn.
func (m *Plot) spotAt(axis, x, y int) float64 {
	s, c, now := m.whole(axis), &m.cams[axis], m.now()
	at := s.spot(m.valueAt(axis, x, y))
	if !c.Moving(now) {
		return at
	}
	was, is := m.view(axis, m.drawn.shown[axis]), c.At(now)
	return is.Lo + (at-was.Lo)/was.Size*is.Size
}

// lookAhead draws the plot as it is once it's there, so that the keys find the data that come
// into sight on the way. The next frame is drawn as usual.
func (m *Plot) lookAhead() {
	d := &m.drawn
	now := m.now()
	if d.ahead || !m.cams[0].Moving(now) && !m.cams[1].Moving(now) {
		return
	}
	d.ahead = true
	m.draw(d.area.styles, d.focused, d.cells.Width(), d.cells.Height())
	d.ahead = false
}
