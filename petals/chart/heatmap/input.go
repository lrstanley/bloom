// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"image"
	"slices"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// over returns the cell under the pointer.
func (m *Model) over() (c image.Point, ok bool) {
	if !m.pointer.on {
		return c, false
	}
	return m.under(m.pointer.at)
}

// under returns the cell at a place in the heatmap. With [Half], two can be there. It's
// then the one with the cursor, or the first that there is.
func (m *Model) under(p image.Point) (c image.Point, ok bool) {
	d := &m.drawn
	if !p.In(d.body) {
		return c, false
	}
	if _, ok = m.data.at(m.cur); ok && d.shows(m.cur) && p.In(d.rect(m.cur)) {
		return m.cur, true
	}
	p = p.Sub(d.body.Min)
	for unit := range d.units {
		c = image.Pt(p.X/d.cell.X, (p.Y*d.units+unit)/d.cell.Y).Add(d.off)
		if _, ok = m.data.at(c); ok && d.shows(c) {
			return c, true
		}
	}
	return c, false
}

// tell gives msg to fn, or without one, sends it.
func tell[M any](fn func(M) tea.Cmd, msg M) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}

// moveTo moves the cursor to c, and tells the program if it's another cell.
func (m *Model) moveTo(c image.Point) tea.Cmd {
	if c == m.cur {
		return nil
	}
	m.cur = c
	return tell(m.onMove, MoveMsg{ID: m.id, Cell: m.data.cell(c)})
}

// open activates the cell under the cursor.
func (m *Model) open() tea.Cmd {
	c, ok := m.Cursor()
	if !ok {
		return nil
	}
	return tell(m.onActivate, ActivateMsg{ID: m.id, Cell: c})
}

func (m *Model) onHover(over bool) tea.Cmd {
	if !over {
		m.pointer = pointer{}
	}
	return nil
}

// onMouse follows the pointer.
func (m *Model) onMouse(e on.Event) tea.Cmd {
	if _, ok := e.Msg.(tea.MouseMotionMsg); ok && e.Inside {
		m.pointer = pointer{on: true, at: image.Pt(e.X, e.Y), recent: true}
	}
	return on.Pass
}

// onClick opens the cell under the pointer, or goes on to the cells that an arrow points
// to.
func (m *Model) onClick(e on.Event) tea.Cmd {
	if m.focus == nil {
		m.focused = true
	}
	at := image.Pt(e.X, e.Y)
	m.pointer.recent = true
	c, ok := m.under(at)
	if !ok {
		// With little height, one arrow can be over another.
		for _, a := range slices.Backward(m.drawn.arrows(m.data.size())) {
			if a.at == at {
				page := m.drawn.sight.Div(2)
				m.scroll(image.Pt(a.by.X*max(page.X, 1), a.by.Y*max(page.Y, 1)))
				break
			}
		}
		return nil
	}
	m.follow = true
	return tea.Batch(m.moveTo(c), m.open())
}

// scroll brings other cells into sight, and reports whether there were any.
func (m *Model) scroll(by image.Point) bool {
	if m.drawn.sight.X == 0 {
		return false // there are no cells
	}
	to, end := m.drawn.off.Add(by), m.data.size().Sub(m.drawn.sight)
	to = image.Pt(max(min(to.X, end.X), 0), max(min(to.Y, end.Y), 0))
	if to == m.drawn.off {
		return false
	}
	m.drawn.off, m.follow = to, false
	return true
}

// onWheel scrolls the rows, or sideways and with shift, the columns.
func (m *Model) onWheel(e on.Event, dx, dy int) tea.Cmd {
	if e.Msg.Mouse().Mod.Contains(tea.ModShift) && dx == 0 {
		dx, dy = dy, 0
	}
	if !m.scroll(image.Pt(dx*wheelStep, dy)) {
		return on.Pass
	}
	return nil
}

// wheelStep is how many columns a step of the wheel goes.
const wheelStep = 2

// handlers returns the heatmap's key handlers, for while it has focus.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	there := func() bool { _, ok := m.data.at(m.cur); return ok }
	do := func(b key.Binding, to func() image.Point) key.Handler {
		return key.Do(b, func() tea.Cmd {
			m.follow, m.pointer.recent = true, false
			return m.moveTo(to())
		}).When(there)
	}
	step := func(b key.Binding, x, y int) key.Handler {
		return do(b, func() image.Point { return m.data.step(m.cur, image.Pt(x, y)) })
	}
	page := func(b key.Binding, by int) key.Handler {
		return do(b, func() image.Point { return m.data.page(m.cur, by*max(m.drawn.sight.Y, 1)) })
	}
	return []key.Handler{
		step(km.Left, -1, 0), step(km.Right, 1, 0), step(km.Up, 0, -1), step(km.Down, 0, 1),
		do(km.RowStart, func() image.Point { return m.rowEnd(-1) }),
		do(km.RowEnd, func() image.Point { return m.rowEnd(1) }),
		do(km.First, func() image.Point { return m.data.near(image.Point{}) }),
		do(km.Last, func() image.Point { return m.data.near(m.data.size().Sub(image.Pt(1, 1))) }),
		page(km.PageUp, -1), page(km.PageDown, 1),
		key.Do(km.Open, func() tea.Cmd { m.pointer.recent = false; return m.open() }).When(there),
	}
}

// rowEnd returns the first cell of the cursor's row, or with 1 rather than -1, the last.
func (m *Model) rowEnd(by int) image.Point {
	c := image.Pt(0, m.cur.Y)
	if by > 0 {
		c.X = m.data.size().X - 1
	}
	// The first week and the last of a calendar may not have such a day.
	for ; ; c.X -= by {
		if _, ok := m.data.at(c); ok || c.X == m.cur.X {
			return c
		}
	}
}

// HandleKey handles the keys of the heatmap's [KeyMap] while it has focus, as [key.Run]
// does. It reports whether it used k, so that the owner can handle the keys it didn't
// use. It's for a program that routes keys itself rather than with
// [bloomfx.dev/bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}
