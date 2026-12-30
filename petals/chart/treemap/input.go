// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"image"
	"slices"
	"time"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// current returns the scene for what's in the map now, at the size it was last drawn
// at. It's nil before that.
func (m *Model) current() *scene {
	if d := &m.drawn; d.scene != nil && d.setup.rev != m.rev {
		s := d.setup
		s.rev = m.rev
		m.rebuild(s)
	}
	return m.drawn.scene
}

// act runs fn, which is what the user did, and tells the program what changed.
func (m *Model) act(fn func() tea.Cmd) tea.Cmd {
	s := m.current()
	if s == nil {
		return nil
	}
	was, had := m.Cursor()
	view, skips := m.view, len(m.skips)
	cmds := []tea.Cmd{fn()}
	if !slices.Equal(view, m.view) || skips != len(m.skips) {
		msg := ZoomMsg{ID: m.id, Path: m.Zoomed(), Rest: len(m.skips) > 0}
		cmds = append(cmds, tell(m.onZoom, msg))
	}
	now, has := m.Cursor()
	if has && (!had || !slices.Equal(was.Path, now.Path) || (was.Rest > 0) != (now.Rest > 0)) {
		cmds = append(cmds, tell(m.onMove, MoveMsg{ID: m.id, Tile: now}))
	}
	return tea.Batch(cmds...)
}

// tell gives msg to fn, or without one, sends it.
func tell[M any](fn func(M) tea.Cmd, msg M) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}

// place puts the cursor on tile i of s, at a place in it.
func (m *Model) place(s *scene, i int, at image.Point) {
	m.cur, m.rest, m.gone, m.aim = s.path(i), s.tiles[i].rest > 0, false, at
}

// middle returns a place in the middle of tile i.
func (s *scene) middle(i int) image.Point {
	r := s.tiles[i].r
	if p := s.tiles[i].pieces; p != nil {
		r = p[len(p)/2]
	}
	return r.Min.Add(r.Size().Div(2))
}

// step moves the cursor to the next tile in the direction of by.
func (m *Model) step(by image.Point) tea.Cmd {
	return m.act(func() tea.Cmd {
		s := m.drawn.scene
		i := m.cursor(s)
		if i < 0 {
			return nil
		}
		at := m.aim
		if s.owner(at) != i {
			at = s.middle(i)
		}
		for at = at.Add(by); ; at = at.Add(by) {
			o := s.owner(at)
			if o < 0 {
				return nil
			}
			if o == i || !s.tiles[o].pick {
				continue
			}
			// Going on from the middle of it, but in the same row or column as
			// before, goes back to where it came from.
			mid := s.middle(o)
			if by.X == 0 {
				mid.X = at.X
			} else {
				mid.Y = at.Y
			}
			if s.owner(mid) != o {
				mid = at
			}
			m.place(s, o, mid)
			return nil
		}
	})
}

// end moves the cursor to the first tile, at the top left, or to the last.
func (m *Model) end(last bool) tea.Cmd {
	return m.act(func() tea.Cmd {
		s := m.drawn.scene
		for n := range s.own {
			if last {
				n = len(s.own) - 1 - n
			}
			if i := int(s.own[n]); i >= 0 && s.tiles[i].pick {
				m.place(s, i, s.middle(i))
				break
			}
		}
		return nil
	})
}

// open zooms into tile i of the scene, or activates it if there's nothing inside it.
func (m *Model) open(i int) tea.Cmd {
	return m.act(func() tea.Cmd {
		s := m.drawn.scene
		if i <= 0 || i >= len(s.tiles) {
			return nil
		}
		t := &s.tiles[i]
		switch {
		case t.rest > 0:
			// The rest is the smallest of what's in the item.
			in, _ := m.lookUp(s.path(i))
			return m.zoom(s.path(i), append(m.skipped(s, t.parent), in.larger(m.sums, 0, 0)-t.rest))
		case len(t.of.Children) > 0:
			return m.zoom(s.path(i), nil)
		}
		return tell(m.onActivate, ActivateMsg{ID: m.id, Tile: s.tile(i)})
	})
}

// skipped returns the zooms into the rest that the tiles in tile p are in.
func (m *Model) skipped(s *scene, p int) []int {
	if p != 0 {
		return nil
	}
	return slices.Clone(s.skips)
}

// toward returns the tile one level down from the item zoomed into that i is in, or is,
// if it can be zoomed into. Otherwise it's -1.
func (s *scene) toward(i int) int {
	if i <= 0 {
		return -1
	}
	if i = s.tiles[i].top; s.tiles[i].rest > 0 || len(s.tiles[i].of.Children) > 0 {
		return i
	}
	return -1
}

// up zooms out by a level.
func (m *Model) up() tea.Cmd {
	return m.act(func() tea.Cmd {
		if n := len(m.skips); n > 0 {
			return m.zoom(m.view, m.skips[:n-1])
		}
		if n := len(m.view); n > 0 {
			return m.zoom(m.view[:n-1], nil)
		}
		return nil
	})
}

// zoomed reports whether there's something to go back up to.
func (m *Model) zoomed() bool { return len(m.view) > 0 || len(m.skips) > 0 }

// ownerAt returns the tile at a cell. On a line, it's the one below it or beside it.
func (s *scene) ownerAt(x, y int) int {
	if s.w <= 0 || s.h <= 0 {
		return -1
	}
	return s.owner(s.at(x, y))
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
		m.pointer = pointer{on: true, x: e.X, y: e.Y, recent: true}
	}
	return on.Pass
}

// onClick moves the cursor to the tile under the pointer, or zooms with a title.
func (m *Model) onClick(e on.Event) tea.Cmd {
	if m.focus == nil {
		m.focused = true
	}
	s := m.current()
	if s == nil {
		return nil
	}
	m.pointer.recent = true
	i := s.ownerAt(e.X, e.Y)
	again := m.pointed && i == m.cursor(s)
	switch m.pointed, m.pressed = false, false; {
	case i < 0:
		return nil
	case i == 0:
		return m.up()
	case !s.tiles[i].pick:
		return m.open(i)
	}
	m.pointed, m.pressed = true, again
	return m.act(func() tea.Cmd { m.place(s, i, s.at(e.X, e.Y)); return nil })
}

// onDoubleClick opens the tile under the cursor, if both clicks were on it. The first
// may have zoomed, which puts another tile under the second.
func (m *Model) onDoubleClick() tea.Cmd {
	s := m.current()
	if s == nil || !m.pressed {
		return nil
	}
	m.pointed, m.pressed = false, false
	return m.open(m.cursor(s))
}

// restWheel is how long the wheel waits after a zoom, so that one turn of it is one
// level.
const restWheel = 220 * time.Millisecond

// onWheel zooms toward the tile under the pointer, or back out.
func (m *Model) onWheel(e on.Event, _, dy int) tea.Cmd {
	s := m.current()
	if s == nil || dy == 0 {
		return on.Pass
	}
	now := m.now()
	busy := now.Sub(m.wheeled) < restWheel
	i := s.toward(s.ownerAt(e.X, e.Y))
	switch {
	case busy:
		m.wheeled = now
		return nil
	case dy > 0 && m.zoomed():
		m.wheeled = now
		return m.up()
	case dy < 0 && i > 0:
		m.wheeled = now
		return m.open(i)
	}
	return on.Pass
}

// handlers returns the map's key handlers, for while it has focus.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	do := func(b key.Binding, fn func() tea.Cmd) key.Handler {
		return key.Do(b, func() tea.Cmd { m.pointer.recent = false; return fn() }).When(func() bool {
			s := m.current()
			return s != nil && m.cursor(s) >= 0
		})
	}
	step := func(b key.Binding, x, y int) key.Handler {
		return do(b, func() tea.Cmd { return m.step(image.Pt(x, y)) })
	}
	return []key.Handler{
		step(km.Left, -1, 0), step(km.Right, 1, 0), step(km.Up, 0, -1), step(km.Down, 0, 1),
		do(km.First, func() tea.Cmd { return m.end(false) }), do(km.Last, func() tea.Cmd { return m.end(true) }),
		do(km.Open, func() tea.Cmd { return m.open(m.cursor(m.current())) }),
		key.Do(km.In, func() tea.Cmd { return m.open(m.inward()) }).When(func() bool { return m.inward() > 0 }),
		key.Do(km.Out, m.up).When(m.zoomed),
	}
}

// inward returns the tile that zooming in by a level opens, or -1.
func (m *Model) inward() int {
	s := m.current()
	if s == nil {
		return -1
	}
	return s.toward(m.cursor(s))
}

// HandleKey handles the keys of the map's [KeyMap] while it has focus, as [key.Run]
// does. It reports whether it used k, so that the owner can handle the keys it didn't
// use. It's for a program that routes keys itself rather than with
// [bloomfx.dev/bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}
