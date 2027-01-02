// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"math"
	"time"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// pointed returns what's pointed at, or nowhere.
func (m *Model) pointed() stop {
	switch {
	case m.aim.by == aimPointer:
		return m.under(m.aim.x, m.aim.y)
	case m.aim.by == aimProgram || m.aim.by == aimKeys && m.Focused():
		return m.aim.stop
	}
	return nowhere
}

// under returns what's at a cell of the map, as it was last drawn.
func (m *Model) under(x, y int) stop {
	d := &m.drawn
	x, y = x-d.body.Min.X, y-d.body.Min.Y
	if x < 0 || y < 0 || x >= d.body.Dx() || y >= d.body.Dy() {
		return nowhere
	}
	l := m.lensAt(m.now())
	best, least := -1, 1.6 // in cells, so that it's enough to be beside one
	for i := range m.places {
		px, py, ok := l.to(m.places[i].Point, 0)
		if !ok {
			continue
		}
		px, py = math.Floor(px/l.x), math.Floor(py/l.y/2)
		if d := math.Hypot(px-float64(x), 2*(py-float64(y))); d < least {
			best, least = i, d
		}
	}
	if best >= 0 {
		return stop{-1, best}
	}
	if id := m.buf.landIn(d, x, y); id >= firstLand {
		return stop{int(id) - firstLand, -1}
	}
	return nowhere
}

// tell gives msg to fn, or without one, sends it.
func tell[M any](fn func(M) tea.Cmd, msg M) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}

// moveTo points at something, and tells the program if it's something else.
func (m *Model) moveTo(to aim) tea.Cmd {
	was, before := m.Pointed()
	before = before && m.aim.by == to.by
	m.aim = to
	s, ok := m.Pointed()
	if !ok || before && to.by == aimKeys && was.same(&s) {
		return nil
	}
	return tell(m.onMove, MoveMsg{ID: m.id, Spot: s})
}

// goTo moves the cursor of the keys, and brings it into sight.
func (m *Model) goTo(s stop) tea.Cmd {
	if s == nowhere {
		return nil
	}
	cmd := m.moveTo(aim{by: aimKeys, stop: s})
	if to, ok := m.sightOf(s); ok {
		return tea.Batch(cmd, m.flyTo(to))
	}
	return cmd
}

// open activates what's pointed at.
func (m *Model) open() tea.Cmd {
	s, ok := m.Pointed()
	if !ok {
		return nil
	}
	return tell(m.onActivate, ActivateMsg{ID: m.id, Spot: s})
}

// spotOf returns where a stop is.
func (m *Model) spotOf(s stop) Point {
	if s.place >= 0 {
		return m.places[s.place].Point
	}
	return earth().lands[s.land].Center
}

// sightOf returns the view that brings a stop into sight, which has it in the middle. It reports
// false if it's in sight of a flat map already.
func (m *Model) sightOf(s stop) (view, bool) {
	l := m.lensAt(m.now())
	l = l.over(l.fit(m.view))
	at := m.spotOf(s)
	if m.look == Flat {
		x, y, ok := l.to(at, 0)
		if ok && l.inside(x, y, 2) || l.w == 0 && l.view.zoom <= 1 { // or it will be
			return view{}, false
		}
	}
	return view{at, max(l.view.zoom, 1)}, true
}

// stops calls fn for what the keys go to: the places, and the countries with a value. If
// there are none of either, it's all countries.
func (m *Model) stops(fn func(stop)) {
	for i := range m.places {
		fn(stop{-1, i})
	}
	for _, i := range m.ranked {
		fn(stop{i, -1})
	}
	if len(m.places)+len(m.ranked) == 0 {
		for i := range m.entries {
			fn(stop{i, -1})
		}
	}
}

// step goes to the nearest stop to the right and up, each of which is -1, 0 or 1.
func (m *Model) step(right, up float64) tea.Cmd {
	from := m.pointed()
	if from == nowhere {
		return m.goTo(m.start())
	}
	at := m.spotOf(from)
	best, least := nowhere, math.Inf(1)
	m.stops(func(s stop) {
		if s == from {
			return
		}
		to := m.spotOf(s)
		x := wrap(to.Lon-at.Lon) * math.Cos((to.Lat+at.Lat)/2*degree)
		y := to.Lat - at.Lat
		along, across := x*right+y*up, math.Abs(x*up)+math.Abs(y*right)
		if along < 0.1 {
			return
		}
		score := along + 2*across
		if across > along { // only if there's nothing else
			score += 1000
		}
		if score < least {
			best, least = s, score
		}
	})
	return m.goTo(best)
}

// start returns where the first key goes: to the highest value, or to what's nearest to the
// middle.
func (m *Model) start() stop {
	if len(m.ranked) > 0 {
		return stop{m.ranked[0], -1}
	}
	best, least := nowhere, math.Inf(1)
	m.stops(func(s stop) {
		if far := angle(m.view.Point, m.spotOf(s)); far < least {
			best, least = s, far
		}
	})
	return best
}

// rank goes to another country by how high its value is.
func (m *Model) rank(to func(i int) int) tea.Cmd {
	i := -1
	if s := m.pointed(); s.place < 0 && s.land >= 0 {
		for k, l := range m.ranked {
			if l == s.land {
				i = k
			}
		}
	}
	return m.goTo(stop{m.ranked[min(max(to(i), 0), len(m.ranked)-1)], -1})
}

// How much a step zooms, and how much of what's in sight one moves.
const (
	zoomStep = 1.5
	panStep  = 0.2
)

// zoomKeys zooms around what the keys point at, or the middle.
func (m *Model) zoomKeys(times float64) tea.Cmd {
	l := m.lensAt(m.now())
	x, y := float64(l.w)/2, float64(l.h)/2
	if s := m.pointed(); s != nowhere {
		if sx, sy, ok := l.to(m.spotOf(s), 0); ok && l.inside(sx, sy, 0) {
			x, y = sx, sy
		}
	}
	return m.zoomAt(times, x, y)
}

// pan moves the map by parts of what's in sight.
func (m *Model) pan(right, down float64) tea.Cmd {
	l := m.lensAt(m.now())
	if l.w == 0 {
		return nil
	}
	wide, high := float64(l.w)/l.x, float64(l.h)/l.y
	if m.look == Globe {
		wide, high = min(wide, 2*l.radius()), min(high, 2*l.radius())
	}
	return m.travelTo(l.shift(l.fit(m.view), right*wide, down*high), m.styles.Get().Zoom)
}

func (m *Model) onHover(over bool) tea.Cmd {
	if !over && m.aim.by == aimPointer {
		m.aim = aim{}
	}
	return nil
}

// onMouse follows the pointer.
func (m *Model) onMouse(e on.Event) tea.Cmd {
	if _, ok := e.Msg.(tea.MouseMotionMsg); !ok || !e.Inside {
		return on.Pass
	}
	if m.aim.by != aimPointer && m.under(e.X, e.Y) == nowhere {
		return on.Pass // the sea doesn't take the cursor away
	}
	m.aim = aim{by: aimPointer, x: e.X, y: e.Y, stop: nowhere}
	return on.Pass
}

// onClick opens what's under the pointer.
func (m *Model) onClick(e on.Event) tea.Cmd {
	if m.focus == nil {
		m.focused = true
	}
	to := aim{by: aimPointer, x: e.X, y: e.Y, stop: nowhere}
	if m.under(e.X, e.Y) == nowhere {
		m.aim = to
		return nil
	}
	return tea.Batch(m.moveTo(to), m.open())
}

// onWheel zooms around the pointer, or moves the map sideways.
func (m *Model) onWheel(e on.Event, dx, dy int) tea.Cmd {
	d, was := &m.drawn, m.view
	m.aim = aim{by: aimPointer, x: e.X, y: e.Y, stop: nowhere}
	var cmd tea.Cmd
	if dx != 0 {
		cmd = m.pan(panStep*float64(dx), 0)
	} else {
		x, y := (float64(e.X-d.body.Min.X)+0.5)*float64(d.across), (float64(e.Y-d.body.Min.Y)+0.5)*float64(d.down)
		cmd = m.zoomAt(math.Pow(zoomStep, -float64(dy)), x, y)
	}
	if m.travel.began.IsZero() && m.view == was {
		return on.Pass // such as to what scrolls around it
	}
	return cmd
}

// onDrag moves the map with the pointer, or turns the globe.
func (m *Model) onDrag(e on.Event) tea.Cmd {
	if m.grab == nil {
		if e.Done {
			return on.Pass
		}
		m.stop()
		m.grab = &grab{from: m.view}
	}
	g := m.grab
	x, y := e.Screen.X-e.Start.X, e.Screen.Y-e.Start.Y
	g.moved = g.moved || x != 0 || y != 0
	now := m.now()
	if !e.Done {
		g.tracks[0].Add(x, now)
		g.tracks[1].Add(y, now)
	} else {
		m.grab = nil
	}
	l := m.lensAt(now)
	switch {
	case e.Canceled:
		m.view = g.from
		return nil
	case !g.moved:
		return on.Pass // it's a click
	}
	m.aim = aim{}
	// From where the pointer was, as a globe turns at another pace in each place.
	was := l.over(l.fit(m.view))
	dot := func(x, y int) (float64, float64) {
		return (float64(e.X-m.drawn.body.Min.X-e.Screen.X+e.Start.X+x) + 0.5) * l.x,
			(float64(e.Y-m.drawn.body.Min.Y-e.Screen.Y+e.Start.Y+y) + 0.5) * 2 * l.y
	}
	x0, y0 := dot(g.x, g.y)
	x1, y1 := dot(x, y)
	g.x, g.y, m.view = x, y, was.drag(x0, y0, x1, y1)
	st := m.styles.Get()
	if !e.Done {
		return g.pace(m.view, now)
	}
	if !st.Coast {
		return nil
	}
	// It slows down evenly from the speed that it has now.
	const coast = 700 * time.Millisecond
	far := coast.Seconds() / 3
	right, down := -g.tracks[0].Speed(now)*far, -2*g.tracks[1].Speed(now)*far
	if math.Hypot(right, down) < 1 {
		return nil
	}
	return m.travelTo(l.shift(m.view, right, down), style.Transition{Duration: coast, Move: true, Ease: func(t float64) float64 {
		return 1 - (1-t)*(1-t)*(1-t)
	}})
}

// pace shows a view now, or as soon as the one that's on screen has been there for a frame.
func (g *grab) pace(v view, now time.Time) tea.Cmd {
	switch {
	case !now.Before(g.due):
		g.shown, g.due = v, now.Add(dragFrame)
	case !g.asked.Equal(g.due):
		g.asked = g.due
		return redraw.After(g.due.Sub(now))
	}
	return nil
}

// waits reports whether another frame is on its way, so that this one can stay as it is.
func (g *grab) waits(now time.Time) bool { return now.Before(g.due) && g.asked.Equal(g.due) }

// reset shows all of the earth.
func (m *Model) reset() tea.Cmd {
	to := view{zoom: 1}
	if m.look == Globe {
		to.Point = m.view.Point
	}
	return m.flyTo(to)
}

func (m *Model) onDoubleClick() tea.Cmd {
	if m.view.zoom <= 1 {
		return on.Pass
	}
	return m.reset()
}

// handlers returns the map's key handlers, for while it has focus.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	step := func(b key.Binding, right, up float64) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.step(right, up) })
	}
	rank := func(b key.Binding, to func(i int) int) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.rank(to) }).When(func() bool { return len(m.ranked) > 0 })
	}
	pan := func(b key.Binding, right, down float64) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.pan(right*panStep, down*panStep) })
	}
	there := func() bool { return m.pointed() != nowhere }
	return []key.Handler{
		step(km.Left, -1, 0), step(km.Right, 1, 0), step(km.Up, 0, 1), step(km.Down, 0, -1),
		rank(km.First, func(int) int { return 0 }), rank(km.Last, func(int) int { return len(m.ranked) - 1 }),
		rank(km.Next, func(i int) int { return i + 1 }), rank(km.Prev, func(i int) int { return i - 1 }),
		key.Do(km.ZoomIn, func() tea.Cmd { return m.zoomKeys(zoomStep) }),
		key.Do(km.ZoomOut, func() tea.Cmd { return m.zoomKeys(1 / zoomStep) }).When(func() bool { return m.view.zoom > 1 }),
		key.Do(km.Reset, m.reset).When(func() bool { return m.view.zoom > 1 || m.look == Flat && m.view.Lon != 0 }),
		pan(km.West, -1, 0), pan(km.East, 1, 0), pan(km.North, 0, -1), pan(km.South, 0, 1),
		key.Do(km.Open, m.open).When(there),
		key.Do(km.Clear, func() tea.Cmd { m.aim = aim{}; return nil }).When(there),
	}
}

// HandleKey handles the keys of the map's [KeyMap] while it has focus, as [key.Run] does. It
// reports whether it used k, so that the owner can handle the keys it didn't use. It's for a
// program that routes keys itself rather than with [bloomfx.dev/bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}
