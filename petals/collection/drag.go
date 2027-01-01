// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"image"
	"maps"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// dragPhase is how far a drag of the rows has gone.
type dragPhase uint8

const (
	dragIdle    dragPhase = iota // no button is down
	dragPressed                  // the button is down, and the cursor hasn't moved yet
	dragMoved                    // the drag has moved the cursor
)

// dragState is the state of a drag of the rows, from the press that starts
// it until the button comes up.
type dragState struct {
	// key is the key of the item that the button last went down on, and at
	// is the row it was on then. Both are set before the drag starts.
	key string
	at  int
	// phase is how far the drag has gone. jitter is set once the pointer has
	// moved at all, because the press then doesn't count as a click.
	phase  dragPhase
	jitter bool

	// move is the state of a drag that moves items (see [Model.Movable]), or
	// nil until such a drag starts.
	move *moveState
}

// moveState is the state of a drag that moves items. keys are the keys of
// those items, and set holds the same keys for lookup. target is where the
// items would go. It is worked out from the pointer: p is its position on
// screen, and x its x position across the rows.
type moveState struct {
	keys   []string
	set    map[string]struct{}
	target dropTarget
	p      image.Point
	x      int
}

// dragged handles the events of a drag of the rows, which takes the cursor
// along. While the pointer is over the rows, their hover handlers move the
// cursor. Past the top or the bottom, dragged moves it a line at a time,
// which scrolls the rows. A heading kept at the top counts as past the top.
//
// A drag that's canceled moves no items. The cursor and the rows marked stay as
// they are.
func (m *Model) dragged(ctx bloom.Context, e on.Event, cols columns, st *Styles) tea.Cmd {
	switch {
	case e.Canceled:
		if m.held.move != nil {
			m.loose = false
		}
		m.held = dragState{}
		return nil
	case e.Done:
		var cmd tea.Cmd
		if m.held.move != nil {
			cmd = m.moveDone(e)
		} else {
			cmd = m.dragDone(ctx, e)
		}
		m.held = dragState{}
		return cmd
	case m.held.phase == dragIdle: // the button went down
		m.held.phase, m.held.jitter = dragPressed, false
		return nil
	}
	if e.Screen != e.Start {
		m.held.jitter = true
	}
	if m.canMove() {
		return m.moveDrag(ctx, e, cols, st)
	}
	if !m.drag {
		return nil
	}
	dir := 0
	switch {
	case e.Y < 0, m.overStuck(ctx.Frame(), e):
		dir = -1
	case e.Y >= e.H:
		dir = 1
	default:
		return nil
	}
	m.sync(ctx.Frame())
	return m.dragMove(func() tea.Cmd { return m.StepLines(dir) })
}

// moveDrag handles the events of a drag that moves items. The drag starts
// once the pointer leaves the line it went down on. moveDrag works out where
// the items would go. Past the top or the bottom of the rows, it scrolls
// them, and the cursor stays on the item dragged.
func (m *Model) moveDrag(ctx bloom.Context, e on.Event, cols columns, st *Styles) tea.Cmd {
	h := &m.held
	var cmd tea.Cmd
	if h.move == nil {
		if h.phase != dragPressed || e.Screen.Y == e.Start.Y {
			return nil
		}
		if cmd = m.moveStart(); h.move == nil {
			return cmd
		}
	}
	h.move.p, h.move.x = e.Screen, e.X
	switch {
	case e.Y < 0:
		m.scroll(m.offset() - 1)
	case e.Y >= e.H:
		m.scroll(m.offset() + 1)
	}
	m.aim(ctx.Frame(), cols, st)
	return cmd
}

// dragOnto moves the cursor of a drag to row j, which held the item with key
// k. It does nothing until the drag leaves the row it started on.
func (m *Model) dragOnto(ctx bloom.Context, j int, k string) tea.Cmd {
	m.sync(ctx.Frame())
	at := m.resolve(j, k)
	if at < 0 || (m.held.phase == dragPressed && k == m.held.key) {
		return nil
	}
	if m.covers(j) {
		return nil // dragged scrolls the rows instead
	}
	return m.dragMove(func() tea.Cmd { return m.MoveTo(at, 1) })
}

// overStuck reports whether drag event e is over a row kept at the top of
// frame f, other than the one the drag started on.
func (m *Model) overStuck(f *bloom.Frame, e on.Event) bool {
	if !m.sticky {
		return false
	}
	j, _, _ := m.rowUnder(f, e.Screen)
	if j < 0 || !m.covers(j) {
		return false
	}
	if m.held.phase != dragPressed {
		return true
	}
	from, _, _ := m.rowUnder(f, e.Start) // the rows haven't scrolled since the press
	return from != j
}

// covers reports whether the frame on screen shows row j only at the top, over
// the rows scrolled beneath it (see [Model.Sticky]), as of the last sync.
func (m *Model) covers(j int) bool {
	return m.lineOf(j, m.columnsNow()) < m.seen.First+m.seen.Covered
}

// dragMove moves the cursor of a drag by calling move. In a multiple
// selection, it also marks the rows from where the drag started to the
// cursor, on top of the marks there were when it started.
func (m *Model) dragMove(move func() tea.Cmd) tea.Cmd {
	var cmds []tea.Cmd
	if m.held.phase == dragPressed {
		m.held.phase = dragMoved
		if from := m.resolve(m.held.at, m.held.key); from >= 0 {
			cmds = append(cmds, m.MoveTo(from, 1))
		}
		if m.mode == SelectMultiple && m.cur >= 0 {
			m.anchor, m.anchorAt, m.base = m.keyAt(m.cur), m.cur, maps.Clone(m.selected)
		}
	}
	cmds = append(cmds, move())
	if m.mode == SelectMultiple && m.base != nil {
		cmds = append(cmds, m.markRange())
	}
	return tea.Batch(cmds...)
}

// dragDone ends a drag. If the pointer moved but never left the row it
// started on, the press didn't count as a click. dragDone then handles it as
// the click it would have been.
func (m *Model) dragDone(ctx bloom.Context, e on.Event) tea.Cmd {
	h := m.held
	if h.phase != dragPressed || !h.jitter || h.key == "" || !e.Inside {
		return nil
	}
	if m.hover < 0 || m.hover >= m.count() || m.keyAt(m.hover) != h.key {
		return nil
	}
	return m.click(ctx, m.hover, h.key, e)
}
