// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"strconv"

	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/camera"
	tea "charm.land/bubbletea/v2"
)

// Zoom is which axes of a [Plot] the user can zoom into.
type Zoom uint8

// Zooms.
const (
	// NoZoom leaves the wheel and drags to the nodes around the plot.
	NoZoom Zoom = iota
	// ZoomAlong zooms along the axis that the data go along, such as time. The
	// other axis fits the data in sight. It suits lines and bars.
	ZoomAlong
	// ZoomBoth zooms into both axes. It suits scattered points. With the pointer
	// on an axis, the wheel zooms only into that one.
	ZoomBoth
)

var zoomNames = [...]string{none, "along", "both"}

// String returns the zoom's name, such as "along".
func (z Zoom) String() string {
	if int(z) < len(zoomNames) {
		return zoomNames[z]
	}
	return "zoom(" + strconv.Itoa(int(z)) + ")"
}

const (
	zoomStep = 1.25 // how much closer a step of zooming gets
	panStep  = 0.1  // how much of what's in sight a step of panning moves by
	revealBy = 0.05 // how far from the side data that the keys go to come into sight
	// alike is how far apart two places along an axis can be, and still count
	// as the same.
	alike = 1e-9
)

// section is a part of an axis, as values.
type section struct{ lo, hi float64 }

// window is the part of an axis that's in sight.
type window struct {
	section

	on   bool // or else the part that the scale starts out with is
	live bool // it stays at the end of the data
}

// request is a part that the program brings into sight when the plot is next drawn. If it's
// the one of another plot, lead is how that gets there.
type request struct {
	section

	lead *lens
}

// drag is a drag of the plot, from what was in sight when it started.
type drag struct {
	from   [2]section
	size   [2]int  // of the plot, in cells
	pans   [2]bool // whether there was more of each axis than what's in sight
	moved  [2]bool // along each axis
	tracks [2]camera.Track
}

// scale returns the scale of axis 0, x, or 1, y, as the program set it.
func (m *Plot) scale(axis int) *Scale { return [2]*Scale{&m.x, &m.y}[axis] }

// viewOf returns what the user zoomed into on an axis. A plot that goes the other
// way now can have one that no longer counts.
func (m *Plot) viewOf(axis int) window {
	if axis != m.drawn.main && m.zoom != ZoomBoth {
		return window{}
	}
	return m.views[axis]
}

// zooms reports whether the user can zoom into an axis.
func (m *Plot) zooms(axis int) bool {
	return m.zoom == ZoomBoth || m.zoom == ZoomAlong && axis == m.drawn.main
}

// whole returns the scale of an axis over all of its data.
func (m *Plot) whole(axis int) Scale {
	d := &m.drawn
	s := m.scale(axis).Range(d.full[axis].lo, d.full[axis].hi)
	s.times = [2]*Scale{&d.area.XScale, &d.area.YScale}[axis].times
	return s
}

// within returns the part of v that's on s, moved to its end if v is live.
func (v window) within(s Scale) section {
	from, to := s.At(v.lo), s.At(v.hi)
	size := min(to-from, 1)
	if from = min(max(from, 0), 1-size); v.live {
		from = 1 - size
	}
	out := section{s.Value(from), s.Value(from + size)}
	// Without what's lost to rounding.
	lo, hi := s.Domain()
	if from <= alike {
		out.lo = lo
	}
	if from+size >= 1-alike {
		out.hi = hi
	}
	return out
}

// near reports whether a and b are the same part of s, but for rounding.
func (s Scale) near(a, b section) bool {
	return math.Abs(s.At(a.lo)-s.At(b.lo)) < alike && math.Abs(s.At(a.hi)-s.At(b.hi)) < alike
}

// look brings a part of an axis into sight, or as much of it as there is. It
// reports whether that changed anything. It takes the place of a [Plot.ZoomTo]
// that isn't drawn yet.
func (m *Plot) look(axis int, to section) bool {
	d := &m.drawn
	if d.full[axis].lo >= d.full[axis].hi || !finite(to.lo) || !finite(to.hi) {
		return false // it isn't drawn yet, or has no data
	}
	s := m.whole(axis)
	if math.IsNaN(s.At(to.lo)) { // below zero on a log scale
		to.lo = d.full[axis].lo
	}
	v := window{on: true, section: window{section: to}.within(s)}
	if !(v.hi-v.lo > 1e-12*max(math.Abs(v.lo), math.Abs(v.hi))) { //nolint:staticcheck // false for NaN too
		return false // closer than numbers can tell apart
	}
	v.live = axis == d.main && v.hi == d.full[axis].hi
	if s.near(v.section, d.home[axis]) {
		v = window{section: d.home[axis]}
	}
	changed := !s.near(v.section, d.sight[axis])
	m.views[axis], d.sight[axis], m.asked = v, v.section, nil
	return changed
}

// zoomBy makes what's in sight on an axis so many times as long, around a spot that stays
// where it is on screen, also if the plot is on its way. If there is set, that's where the spot is
// once the plot has arrived.
func (m *Plot) zoomBy(axis int, times, around float64, there bool) (cmd tea.Cmd, changed bool) {
	d, c := &m.drawn, &m.cams[axis]
	if d.full[axis].lo >= d.full[axis].hi || times < 1 && !m.crowded(axis) {
		return nil, false
	}
	now := m.now()
	zoom, v := c.Zoom, c.At(now)
	if there {
		zoom, v = c.ZoomGoal, c.Goal()
	}
	cmd = zoom(times, m.anchor(axis, around, v), m.styles.Get().Zoom, now)
	return cmd, m.look(axis, m.seen(axis, c.Goal()))
}

// anchor returns the spot of v that stays where it is as v zooms around one.
func (m *Plot) anchor(axis int, around float64, v camera.View) float64 {
	switch {
	case m.scale(axis).last > 0 && axis == m.drawn.main && m.Live():
		return v.Hi() // new data should stay in sight
	case math.IsNaN(around):
		return v.Lo + v.Size/2
	}
	return around
}

// crowded reports whether there are data in different places in sight. Once
// there are none, there's nothing to see any closer.
func (m *Plot) crowded(axis int) bool {
	in, first := m.drawn.sight[axis], math.NaN()
	for i := range m.drawn.area.hits {
		switch v := m.drawn.area.hits[i].place(axis); {
		case v < in.lo || v > in.hi || !finite(v):
		case math.IsNaN(first):
			first = v
		case v != first:
			return true
		}
	}
	return false
}

// panBy moves what's in sight on an axis by so many times its length.
func (m *Plot) panBy(axis int, from section, times float64) bool {
	s := m.whole(axis)
	lo, hi := s.At(from.lo), s.At(from.hi)
	by := (hi - lo) * times
	// All of it stays in sight at the ends.
	by = min(max(by, -lo), 1-hi)
	return m.look(axis, section{s.Value(lo + by), s.Value(hi + by)})
}

// reveal brings h into sight, if the user can zoom.
func (m *Plot) reveal(h *hit) bool {
	changed := false
	for axis := range 2 {
		if !m.zooms(axis) {
			continue
		}
		s, in := m.whole(axis), m.drawn.sight[axis]
		lo, hi, at := s.At(in.lo), s.At(in.hi), s.At(h.place(axis))
		size := hi - lo
		switch {
		case at < lo:
			lo = max(at-size*revealBy, 0)
		case at > hi:
			lo = min(at+size*revealBy, 1) - size
		default:
			continue
		}
		if m.look(axis, section{s.Value(lo), s.Value(lo + size)}) {
			changed = true
		}
	}
	return changed
}

// reachable reports whether the keys can go to h: it's in sight, or can be
// brought there.
func (m *Plot) reachable(h *hit) bool {
	d := &m.drawn
	for axis := range 2 {
		v := h.place(axis)
		switch full := d.full[axis]; {
		case !finite(h.at[axis]):
			return false
		case d.inSightAlong(axis, h):
		case m.zooms(axis) && full.lo <= v && v <= full.hi:
		case m.zoom != NoZoom && axis != d.main && !m.scale(axis).fixed: // it fits what comes into sight
		default:
			return false
		}
	}
	return true
}

// ZoomTo brings the part from lo to hi of the axis that the data go along into
// sight, or as much of it as there is. The user can be kept from changing it with
// [NoZoom]. If hi is the end of the data, it stays in sight as more come in.
//
// It happens when the plot is next drawn with data, so the data can still change
// until then.
func (m *Plot) ZoomTo(lo, hi float64) *Plot {
	if lo > hi {
		lo, hi = hi, lo
	}
	if !finite(lo) || !finite(hi) || lo == hi {
		return m
	}
	m.asked = &request{section: section{lo, hi}}
	return m
}

// ZoomWith brings the same part into sight as in o, as [Plot.ZoomTo] does, and moves the way
// o does, so the two stay in step. Use it in the [Plot.OnZoom] of o, for plots of the same
// time that are shown together. It doesn't run the OnZoom of m, so each can follow the other.
//
// With another kind of scale than o, m is there at once.
func (m *Plot) ZoomWith(o *Plot) *Plot {
	main := o.drawn.main
	in := o.drawn.sight[main]
	if m == o || in.lo >= in.hi {
		return m
	}
	lead := o.cams[main]
	m.asked = &request{section: in, lead: &lead}
	return m
}

// ResetZoom goes back to what the scales show by themselves.
func (m *Plot) ResetZoom() *Plot {
	m.goHome()
	m.start(jump)
	return m
}

func (m *Plot) goHome() {
	m.asked = nil
	for axis := range m.views {
		m.views[axis], m.drawn.sight[axis] = window{}, m.drawn.home[axis]
	}
}

// Zoomed returns the part of the axis that the data go along that's in sight, as
// the plot was last drawn. While the plot moves, that's the part it goes to. It reports
// whether the plot is zoomed or panned.
func (m *Plot) Zoomed() (lo, hi float64, ok bool) {
	in := m.drawn.sight[m.drawn.main]
	return in.lo, in.hi, m.viewOf(0).on || m.viewOf(1).on
}

// Live reports whether the plot stays at the end of the data as more come in. It
// doesn't once the user has gone back to earlier data, until they return to the
// end.
func (m *Plot) Live() bool {
	v := m.viewOf(m.drawn.main)
	return !v.on || v.live
}

// valueAt returns the value of an axis at a cell of the plot with its axes. The
// nearest one on the axis counts if the cell is beside it.
func (m *Plot) valueAt(axis, x, y int) float64 {
	d := &m.drawn
	at := (float64(x-d.plot.Min.X) + 0.5) / float64(max(d.plot.Dx(), 1))
	if axis == 1 {
		at = 1 - (float64(y-d.plot.Min.Y)+0.5)/float64(max(d.plot.Dy(), 1))
	}
	s := [2]*Scale{&d.area.XScale, &d.area.YScale}[axis]
	return s.Value(min(max(at, 0), 1))
}

// onWheel zooms around the pointer. Sideways, or with shift, it pans.
func (m *Plot) onWheel(e on.Event, dx, dy int) tea.Cmd {
	if e.Msg.Mouse().Mod.Contains(tea.ModShift) && dx == 0 {
		dx, dy = dy, 0
	}
	var cmds [2]tea.Cmd
	changed, main := false, m.drawn.main
	_, _, zoomed := m.Zoomed()
	if dx != 0 {
		changed = m.panBy(main, m.drawn.sight[main], float64(dx)*panStep)
	} else {
		over, at := m.axisAt(e.X, e.Y), [2]float64{m.spotAt(0, e.X, e.Y), m.spotAt(1, e.X, e.Y)}
		if dy < 0 {
			m.lookAhead() // for whether there's something to see any closer
		}
		for axis := range 2 {
			if m.zooms(axis) && (m.zoom != ZoomBoth || over < 0 || over == axis) {
				cmd, ok := m.zoomBy(axis, math.Pow(zoomStep, float64(dy)), at[axis], false)
				cmds[axis], changed = cmd, changed || ok
			}
		}
	}
	if !changed && !zoomed {
		return on.Pass
	}
	return m.act(changed, slide, cmds[:]...)
}

// onDrag moves the data with the pointer, and once that lets go, they coast. They stay
// there if the drag is canceled.
func (m *Plot) onDrag(e on.Event) tea.Cmd {
	if e.Canceled {
		m.drag = nil
		return nil
	}
	d := &m.drawn
	var held tea.Cmd
	if m.drag == nil {
		held = m.hold()
		m.drag = &drag{
			from: d.sight,
			size: [2]int{d.plot.Dx(), d.plot.Dy()},
			pans: [2]bool{m.partial(0), m.partial(1)},
		}
	}
	g, by := m.drag, [2]int{e.Screen.X - e.Start.X, e.Screen.Y - e.Start.Y}
	for axis := range 2 {
		g.moved[axis] = g.moved[axis] || by[axis] != 0
		if !e.Done {
			g.tracks[axis].Add(by[axis], m.now())
		}
	}
	if e.Done {
		m.drag = nil
	}
	if g.moved == [2]bool{} {
		if held != nil {
			return held
		}
		return on.Pass // it's a click
	}
	if e.Inside {
		m.aimAt(aim{by: aimPointer, cell: [2]int{e.X, e.Y}})
	}
	changed, how := false, jump
	var cmds [2]tea.Cmd
	for axis := range 2 {
		// What was in sight at the start can be old by now, so an axis that the drag
		// doesn't move is left alone. It may be following new data.
		if !g.pans[axis] || !g.moved[axis] || g.size[axis] == 0 {
			continue
		}
		way := -1 / float64(g.size[axis])
		if axis == 1 && m.y.kind != categoryScale { // which start at the top
			way = -way
		}
		changed = m.panBy(axis, g.from[axis], way*float64(by[axis])) || changed
		if e.Done && m.styles.Get().Coast {
			cmd, ok := m.coast(axis, way*g.tracks[axis].Speed(m.now()))
			cmds[axis], changed, how = cmd, changed || ok, slide // which leaves those that coast alone
		}
	}
	return tea.Batch(held, m.act(changed, how, cmds[:]...))
}

// zoomKeys zooms around the crosshair, or without one, the middle. If the plot is on its way,
// such as to the crosshair, it goes on from where that ends.
func (m *Plot) zoomKeys(times float64) tea.Cmd {
	m.lookAhead()
	changed := false
	var cmds [2]tea.Cmd
	for axis := range 2 {
		if !m.zooms(axis) {
			continue
		}
		around := math.NaN()
		if len(m.drawn.found) > 0 {
			s := m.whole(axis)
			around = s.spot(m.drawn.found[0].place(axis))
		}
		cmd, ok := m.zoomBy(axis, times, around, true)
		cmds[axis], changed = cmd, changed || ok
	}
	return m.act(changed, slide, cmds[:]...)
}

func (m *Plot) panKeys(times float64) tea.Cmd {
	main := m.drawn.main
	return m.act(m.panBy(main, m.drawn.sight[main], times), slide)
}

func (m *Plot) reset() tea.Cmd { m.goHome(); return m.act(true, fly) }

// partial reports whether there's more of an axis than what's in sight.
func (m *Plot) partial(axis int) bool {
	d := &m.drawn
	return m.zooms(axis) && d.full[axis].lo < d.full[axis].hi && !m.whole(axis).near(d.sight[axis], d.full[axis])
}
