// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"math"
	"time"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// aimAt points at a place, and returns the command that draws the frames of the ridge there
// coming forward.
func (m *Model) aimAt(to aim) tea.Cmd {
	from := m.pointed()
	st := m.styles.Get()
	before, now, tr := -1, m.now(), st.Hover
	if from >= 0 {
		before = m.entries[from].seq
	}
	dim := m.dimmed(&st, now)
	m.aim = to
	i := m.pointed()
	switch {
	case i >= 0 && m.entries[i].seq == before, i < 0 && before < 0:
		return nil
	case !tr.Enabled():
		m.was = -1
		return nil
	}
	m.was = before
	cmd := m.front.Start(0, tr, now)
	if (i < 0) != (before < 0) {
		// Both take as long, so the frames of one are enough.
		m.dim.Start(dim, tr, now)
	}
	return cmd
}

// dimmed returns how far the ridges make way for the one that's pointed at.
func (m *Model) dimmed(st *Styles, now time.Time) float64 {
	to := 0.0
	if m.pointed() >= 0 {
		to = 1
	}
	return m.dim.At(to, st.Hover, now)
}

// tell gives msg to fn, or without one, sends it.
func tell[M any](fn func(M) tea.Cmd, msg M) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}

// moveTo points at a place, and tells the program if it's another value.
func (m *Model) moveTo(to aim) tea.Cmd {
	was, before := m.Pointed()
	before = before && m.aim.by == to.by
	seq := m.aim.seq
	cmd := m.aimAt(to)
	p, ok := m.Pointed()
	if !ok || before && seq == to.seq && was.Index == p.Index {
		return cmd
	}
	return tea.Batch(cmd, tell(m.onMove, MoveMsg{ID: m.id, Point: p}))
}

// open activates the ridge that's pointed at.
func (m *Model) open() tea.Cmd {
	p, ok := m.Pointed()
	if !ok {
		return nil
	}
	return tell(m.onActivate, ActivateMsg{ID: m.id, Point: p})
}

// under returns the place at a cell of the chart.
func (m *Model) under(x, y int) (to aim, ok bool) {
	d := &m.drawn
	x, y = x-d.body.Min.X, y-d.body.Min.Y
	if y < 0 || y >= d.body.Dy() || len(m.entries) == 0 {
		return to, false
	}
	if x < 0 { // at the label of one
		for _, l := range m.buf.labels {
			if i := m.find(l.seq); l.row == y && i >= m.first() {
				return aim{aimPointer, l.seq, m.entries[i].peakAt()}, true
			}
		}
		return to, false
	}
	st := m.styles.Get()
	sc := m.scene(&st, nil, d.body.Dx()*d.across, d.body.Dy()*d.down, d.down, m.now())
	dx := x*d.across + d.across/2
	s := sc.under(dx, y*d.down+d.down/2, d.down)
	if s == nil {
		return to, false
	}
	return aim{aimPointer, s.e.seq, min(max(s.along(float64(dx)+0.5), 0), 1)}, true
}

func (m *Model) onHover(over bool) tea.Cmd {
	if !over && m.aim.by == aimPointer {
		return m.aimAt(aim{})
	}
	return nil
}

// onMouse follows the pointer.
func (m *Model) onMouse(e on.Event) tea.Cmd {
	if _, ok := e.Msg.(tea.MouseMotionMsg); !ok || !e.Inside {
		return on.Pass
	}
	to, ok := m.under(e.X, e.Y)
	if !ok {
		if m.aim.by == aimPointer {
			return m.aimAt(aim{})
		}
		return on.Pass
	}
	if cmd := m.aimAt(to); cmd != nil {
		return cmd
	}
	return on.Pass
}

// onClick opens the ridge under the pointer.
func (m *Model) onClick(e on.Event) tea.Cmd {
	if m.focus == nil {
		m.focused = true
	}
	to, ok := m.under(e.X, e.Y)
	if !ok {
		return m.aimAt(aim{})
	}
	return tea.Batch(m.moveTo(to), m.open())
}

// onWheel goes through the ridges, as the keys do.
func (m *Model) onWheel(_ on.Event, _, dy int) tea.Cmd {
	i := m.pointed()
	if i < 0 || dy == 0 {
		return on.Pass
	}
	to := min(max(i+dy, m.first()), len(m.entries)-1)
	if to == i {
		return on.Pass
	}
	return m.moveTo(aim{aimPointer, m.entries[to].seq, m.aim.at})
}

// first returns the index of the ridge at the back that isn't on its way out, and that there
// was room for in the last frame.
func (m *Model) first() int {
	n := float64(m.places())
	if d := &m.drawn; !d.body.Empty() {
		sc := scene{h: d.body.Dy() * d.down, over: m.overlap}
		if m.tilted {
			sc.tilt = 1
		}
		n = min(n, sc.room(d.down))
	}
	return max(len(m.entries)-int(math.Ceil(n)), 0)
}

// peakAt returns where the highest value is, along the axis.
func (e *entry) peakAt() float64 {
	n := len(e.curve.values)
	for i, v := range e.curve.values {
		if v == e.curve.peak {
			return (float64(i) + 0.5) / float64(n)
		}
	}
	return 0
}

// farSteps is how many large steps there are along the axis.
const farSteps = 10

// handlers returns the chart's key handlers, for while it has focus.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	there := func() bool { return len(m.entries) > 0 }
	// do goes on from the ridge that's pointed at. Without one, the first key only points at
	// the peak of the one at the front.
	do := func(b key.Binding, to func(i int, at float64) (int, float64)) key.Handler {
		return key.Do(b, func() tea.Cmd {
			i, at := m.pointed(), m.aim.at
			if i < 0 {
				i = len(m.entries) - 1
				at = m.entries[i].peakAt()
			} else {
				i, at = to(i, at)
			}
			i = min(max(i, m.first()), len(m.entries)-1)
			return m.moveTo(aim{aimKeys, m.entries[i].seq, min(max(at, 0), 1)})
		}).When(there)
	}
	ridge := func(b key.Binding, by int) key.Handler {
		return do(b, func(i int, at float64) (int, float64) { return i + by, at })
	}
	along := func(b key.Binding, by, far int) key.Handler {
		return do(b, func(i int, at float64) (int, float64) {
			n := len(m.entries[i].Values)
			if n == 0 {
				return i, at
			}
			step := by
			if far > 0 {
				step *= max(n/far, 2)
			}
			return i, (float64(min(max(min(int(at*float64(n)), n-1)+step, 0), n-1)) + 0.5) / float64(n)
		})
	}
	return []key.Handler{
		ridge(km.Back, -1), ridge(km.Front, 1),
		along(km.Left, -1, 0), along(km.Right, 1, 0), along(km.LeftFast, -1, farSteps), along(km.RightFast, 1, farSteps),
		do(km.Peak, func(i int, _ float64) (int, float64) { return i, m.entries[i].peakAt() }),
		ridge(km.Oldest, -len(m.entries)), ridge(km.Newest, len(m.entries)),
		key.Do(km.Open, m.open).When(func() bool { return m.pointed() >= 0 }),
		key.Do(km.Clear, m.ClearPoint).When(func() bool { return m.pointed() >= 0 }),
	}
}

// HandleKey handles the keys of the chart's [KeyMap] while it has focus, as [key.Run]
// does. It reports whether it used k, so that the owner can handle the keys it didn't
// use. It's for a program that routes keys itself rather than with
// [bloomfx.dev/bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}
