// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"time"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// PieKeyMap holds the keys a [Pie] handles while it has focus.
type PieKeyMap struct {
	// Prev and Next go around the slices, and First and Last to the ends.
	Prev, Next, First, Last key.Binding
	// Select selects the slice that the keys are on, or lets go of it. It's left to the
	// nodes around the pie without [Pie.OnSelect]. Clear goes back to the total, with no
	// slice selected or pointed at.
	Select, Clear key.Binding
}

// DefaultPieKeyMap returns the arrows, or h, j, k and l, to go around the slices, home
// and end to go to the ends, enter or space to select, and esc to clear.
func DefaultPieKeyMap() PieKeyMap {
	return PieKeyMap{
		Prev:   key.New("pie.prev", "previous", "left", "up", "h", "k").WithGroup("move").WithOrder(-1),
		Next:   key.New("pie.next", "next", "right", "down", "l", "j").WithGroup("move").WithOrder(-1),
		First:  key.New("pie.first", "first", "home").WithSecondary(),
		Last:   key.New("pie.last", "last", "end").WithSecondary(),
		Select: key.New("pie.select", "select", "enter", "space"),
		Clear:  key.New("pie.clear", "clear", "esc").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the pie's IDs.
var _ = key.Register(DefaultPieKeyMap())

// glides are values that move to others together.
type glides struct {
	from, to []float64
	since    time.Time // or zero if they're there
}

// at returns value i as it is at now.
func (g *glides) at(i int, tr style.Transition, now time.Time) float64 {
	if g.since.IsZero() {
		return g.to[i]
	}
	return g.from[i] + (g.to[i]-g.from[i])*redraw.Progress(tr, g.since, now)
}

// all returns the values as they are at now.
func (g *glides) all(tr style.Transition, now time.Time) []float64 {
	out := make([]float64, len(g.to))
	for i := range out {
		out[i] = g.at(i, tr, now)
	}
	return out
}

// lifts is how far each slice sticks out, from 0 to 1. The one that's pointed at and the
// one that's selected do.
type lifts struct {
	glides

	lit, selected int // what the values are for
}

// raise has the slices that stand out now stick out. It reports whether that changed. If
// move isn't set, they do so at once.
func (m *Pie) raise(tr style.Transition, move bool) bool {
	l, lit := &m.lift, m.lit()
	if len(l.to) == len(m.slices) && l.lit == lit && l.selected == m.selected {
		return false
	}
	now, next := m.now(), make([]float64, len(m.slices))
	for i := range next {
		if i == lit || i == m.selected {
			next[i] = 1
		}
	}
	move = move && tr.Enabled() && tr.Move && len(l.to) == len(next)
	g := glides{to: next}
	if move {
		g.from, g.since = l.all(tr, now), now
	}
	m.lift = lifts{glides: g, lit: lit, selected: m.selected}
	return move
}

// act returns cmd with the frames of the slices as they move in and out, if what stands
// out changed. In a strip, they don't move.
func (m *Pie) act(cmd tea.Cmd) tea.Cmd {
	if tr := m.styles.Get().Grow; m.raise(tr, m.drawn.art.ring.r > 0) {
		return tea.Batch(cmd, redraw.Frames(0, tr.Duration))
	}
	return cmd
}

// lit returns the slice under the pointer, or else the one the keys are on, or -1.
func (m *Pie) lit() int {
	p := &m.pointer
	if p.name >= 0 && p.name < len(m.slices) {
		return p.name
	}
	if p.on {
		if i := m.under(p.x, p.y); i >= 0 {
			return i
		}
	}
	if m.drawn.focused && m.cur < len(m.slices) {
		return m.cur
	}
	return -1
}

// step moves on by slices, around the pie. It starts at the first or the last.
func (m *Pie) step(by int) tea.Cmd {
	n, from := len(m.slices), m.lit() // which is under the pointer, if it's there
	if from < 0 {
		from = m.selected
	}
	if from < 0 && by < 0 {
		from = 0 // so that it's the last
	}
	return m.goTo((from + by + n) % n)
}

func (m *Pie) goTo(i int) tea.Cmd {
	m.cur, m.pointer, m.drawn.focused = i, piePointer{name: -1}, true
	return m.act(nil)
}

// choose selects slice i, or lets go of it if it is already. With -1, nothing is
// selected.
func (m *Pie) choose(i int) tea.Cmd {
	if i == m.selected {
		i = -1
	}
	m.selected = i
	return m.act(m.onSelect(m.Selected()))
}

// clear goes back to all of the pie.
func (m *Pie) clear() tea.Cmd {
	m.cur, m.pointer = -1, piePointer{name: -1}
	if m.selected >= 0 && m.onSelect != nil {
		return m.choose(-1)
	}
	return m.act(nil)
}

// onMouse follows the pointer over the circle or the strip.
func (m *Pie) onMouse(e on.Event) tea.Cmd {
	if _, ok := e.Msg.(tea.MouseMotionMsg); !ok || !e.Inside {
		return on.Pass
	}
	m.pointer = piePointer{name: -1, on: true, x: e.X, y: e.Y}
	if cmd := m.act(nil); cmd != nil {
		return cmd
	}
	return on.Pass
}

func (m *Pie) onHover(over bool) tea.Cmd {
	if !over && m.pointer.on {
		m.pointer.on = false
		return m.act(nil)
	}
	return nil
}

// onName follows the pointer over the names in the legend.
func (m *Pie) onName(i int, over bool) tea.Cmd {
	switch {
	case over:
		m.pointer = piePointer{name: i}
	case m.pointer.name == i:
		m.pointer.name = -1
	}
	return m.act(nil)
}

// onNameMouse gives the pointer its say back as it moves over a name, after a key.
func (m *Pie) onNameMouse(i int, e on.Event) tea.Cmd {
	if _, ok := e.Msg.(tea.MouseMotionMsg); ok && e.Inside && m.pointer.name != i {
		if cmd := m.onName(i, true); cmd != nil {
			return cmd
		}
	}
	return on.Pass
}

// onClick selects the slice under the pointer. A tap has no motion before it, so the
// pointer goes there first.
func (m *Pie) onClick(e on.Event) tea.Cmd {
	m.pointer = piePointer{name: -1, on: true, x: e.X, y: e.Y}
	i := m.under(e.X, e.Y)
	if i < 0 && !m.drawn.art.ring.inHole(e.X, e.Y) {
		m.focused = m.focused || m.focus == nil
		return on.Pass // it's beside the circle
	}
	return m.click(i)
}

// click is a click on slice i, or for -1, on the total.
func (m *Pie) click(i int) tea.Cmd {
	m.focused = m.focused || m.focus == nil
	if m.onSelect == nil || i < 0 && m.selected < 0 {
		return on.Pass
	}
	m.cur = -1 // so that nothing sticks out once the pointer is gone, except what's selected
	return m.choose(i)
}

// handlers returns the pie's key handlers, for while it has focus.
func (m *Pie) handlers() []key.Handler {
	km := m.keys.Get()
	do := func(b key.Binding, fn func() tea.Cmd) key.Handler {
		return key.Do(b, fn).When(func() bool { return m.total > 0 })
	}
	return []key.Handler{
		do(km.Prev, func() tea.Cmd { return m.step(-1) }),
		do(km.Next, func() tea.Cmd { return m.step(1) }),
		do(km.First, func() tea.Cmd { return m.goTo(0) }),
		do(km.Last, func() tea.Cmd { return m.goTo(len(m.slices) - 1) }),
		key.Do(km.Select, func() tea.Cmd { return m.choose(m.lit()) }).
			When(func() bool { return m.onSelect != nil && m.total > 0 && m.lit() >= 0 }),
		key.Do(km.Clear, m.clear).
			When(func() bool { return m.cur >= 0 || m.onSelect != nil && m.selected >= 0 }),
	}
}

// HandleKey handles the keys of the pie's [PieKeyMap] while it has focus, as [key.Run]
// does. It reports whether it used k, so that the owner can handle the keys it didn't
// use. It's for a program that routes keys itself rather than with [bloom.Root.Update].
func (m *Pie) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}
