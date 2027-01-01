// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"image"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// dragPhase is how far a drag has gone.
type dragPhase uint8

const (
	dragIdle    dragPhase = iota // no button is down
	dragPressed                  // the button is down on a card, which hasn't left its place
	dragLifted                   // the card goes where the pointer does
	dragOver                     // the button is down, but the drag has nothing to move
)

// drag is the state of a drag. While a card is lifted, the cells have it where it would
// drop, and the cursor is on it. The items have it where it was until it's dropped.
type drag struct {
	phase dragPhase
	from  place
	key   string          // of the card the button went down on
	at    image.Rectangle // where that card was on screen then
}

// Dragging reports whether the user is dragging a card.
func (m *Model) Dragging() bool { return m.held.phase == dragLifted }

// dragged handles the events of a drag.
func (m *Model) dragged(e on.Event) tea.Cmd {
	m.sync()
	h := &m.held
	if _, down := e.Msg.(tea.MouseClickMsg); down {
		m.cancel() // a press also ends a drag whose button was never seen to come up
		if m.held = (drag{}); !e.Done {
			m.grab(e.Screen)
		}
		return nil
	}
	if e.Done {
		was := m.held
		m.held = drag{}
		return m.release(e, was)
	}
	var cmd tea.Cmd
	if h.phase == dragPressed && !e.Screen.In(h.at) {
		from, ok := m.find(h.key, h.from)
		if !ok || !m.takes(from) {
			h.phase = dragOver
			return nil
		}
		h.phase, h.from = dragLifted, from
		cmd = m.visit(from)
	}
	if h.phase == dragLifted { // OnMove can have ended the drag
		m.follow(e)
	}
	return cmd
}

// grab starts a drag as the button goes down at p.
func (m *Model) grab(p image.Point) {
	m.held = drag{phase: dragOver}
	m.moved = time.Time{} // the cards are where the pointer finds them
	f := m.onScreen()
	if f == nil {
		return
	}
	k, r, ok := m.cardUnder(f, p)
	if !ok {
		return
	}
	if from, found := m.find(k, m.cur); found {
		m.held = drag{phase: dragPressed, from: from, key: k, at: r}
	}
}

// release ends a drag. A press that never left its card is a click on it, even if the
// pointer moved.
func (m *Model) release(e on.Event, h drag) tea.Cmd {
	switch h.phase {
	case dragPressed:
		if e.Screen != e.Start && e.Inside {
			return m.click(h.key)
		}
	case dragLifted:
		m.loose, m.aside = false, false
		if !e.Inside {
			m.lift(h.from)
			return nil
		}
		return m.settle(h.from, m.cur)
	case dragIdle, dragOver:
	}
	return nil
}

// cancel puts the card that's dragged back where it was, and ends the drag.
func (m *Model) cancel() tea.Cmd {
	if m.Dragging() {
		m.lift(m.held.from)
		m.held = drag{phase: dragOver}
		m.loose, m.aside = false, false
	}
	return nil
}

// follow puts the card that's dragged where the pointer is, or back where it was while
// the pointer is off the board. At an edge of the cards, they scroll.
func (m *Model) follow(e on.Event) {
	m.loose, m.aside = true, true
	f := m.onScreen()
	if f == nil {
		return
	}
	if !e.Inside {
		m.lift(m.held.from)
		return
	}
	col, x, ok := m.columnAt(f, e.Screen.X)
	switch {
	case !ok:
		return
	case col < 0:
		m.pan(-1)
		return
	case col >= len(m.columns):
		m.pan(1)
		return
	}
	if r, shown := f.Rect(m.listID(col)); shown {
		switch {
		case e.Screen.Y <= r.Min.Y:
			m.scroll(col, -1)
		case e.Screen.Y >= r.Max.Y-1:
			m.scroll(col, 1)
		}
	}
	// What's beside the cards of the column is part of it.
	m.lift(m.target(f, col, image.Pt(x, e.Screen.Y)))
}

// lift moves the card under the cursor to to, with the cursor, but only among the cells.
// [Model.settle] does the rest. The position in to counts the cards without the one that
// moves.
func (m *Model) lift(to place) {
	from := m.cur
	if to == from {
		return
	}
	i := m.itemAt(from)
	m.setCell(from.lane, from.col, slices.Delete(m.cell(from.lane, from.col), from.at, from.at+1))
	m.setCell(to.lane, to.col, slices.Insert(m.cell(to.lane, to.col), to.at, i))
	m.cur = to
}

// columnAt returns the column at x on screen, and where it starts. It returns -1 where the
// arrow to the columns before those in sight is, or how many columns there are for the arrow
// to those after.
func (m *Model) columnAt(f *bloom.Frame, x int) (col, start int, ok bool) {
	r, ok := f.Rect(m.id)
	if !ok {
		return 0, 0, false
	}
	w := m.window(r.Dx())
	at := r.Min.X
	if w.from > 0 {
		at += moreWidth
		if x < at {
			return -1, r.Min.X, true
		}
	}
	for i, width := range w.widths {
		next := at + width + m.drawn.ColumnGap
		if x < next {
			return w.from + i, at, true
		}
		at = next
	}
	return len(m.columns), at, w.to < len(m.columns)
}

// cardUnder returns the key of the card at p on screen, and where the card is.
func (m *Model) cardUnder(f *bloom.Frame, p image.Point) (string, image.Rectangle, bool) {
	k, ok := m.under(f, p, m.cardID(""))
	if !ok {
		return "", image.Rectangle{}, false
	}
	r, ok := f.Rect(m.cardID(k))
	return k, r, ok
}

// under returns what follows prefix in the ID of a node at p on screen.
func (m *Model) under(f *bloom.Frame, p image.Point, prefix bloom.ID) (string, bool) {
	for _, id := range slices.Backward(f.Hit(p.X, p.Y)) {
		if k, ok := strings.CutPrefix(string(id), string(prefix)); ok {
			return k, true
		}
	}
	return "", false
}

// target returns where the card under the cursor would go if it was dropped at p on
// screen, which is in column col.
func (m *Model) target(f *bloom.Frame, col int, p image.Point) place {
	// room is how many cards are in a cell without the one that moves.
	room := func(lane int) int {
		n := len(m.cell(lane, col))
		if lane == m.cur.lane && col == m.cur.col {
			n--
		}
		return n
	}
	to := place{col: col}
	if m.laned() {
		lane, heading, ok := m.laneAt(f, p)
		if !ok {
			return m.cur
		}
		if to.lane = lane; heading && m.shows(to) {
			return to
		}
	}
	to.at = room(to.lane)
	if !m.shows(to) {
		return to
	}
	for range m.drawn.Gap { // from between two cards, look at the one below
		if _, _, hit := m.cardUnder(f, p); hit {
			break
		}
		p.Y++
	}
	if k, r, ok := m.cardUnder(f, p); ok {
		to.at = slices.IndexFunc(m.cell(to.lane, col), func(i int) bool { return m.items[i].key() == k })
		if to.at < 0 || to == m.cur {
			return m.cur
		}
		if to.lane == m.cur.lane && col == m.cur.col && m.cur.at < to.at {
			to.at--
		}
		after := p.Y-r.Min.Y >= r.Dy()/2
		if r.Dy() == 1 {
			// There are no halves, so it takes the place of the other card. That's after
			// it if it came from above, on screen.
			own, _ := f.Rect(m.cardID(m.curKey))
			after = own.Min.X == r.Min.X && own.Min.Y < r.Min.Y && !own.Empty()
		}
		if after {
			to.at++
		}
		return to
	}
	if list, ok := f.Rect(m.listID(col)); ok && !m.laned() && p.Y < list.Min.Y {
		to.at = min(m.top(col), to.at) // on the header
	}
	return to
}

// laneAt returns the lane at p on screen, and whether that's on its heading. Below all
// lanes, it's the last one.
func (m *Model) laneAt(f *bloom.Frame, p image.Point) (lane int, heading, ok bool) {
	list, shown := f.Rect(m.listID(0))
	v, listed := f.List(m.listID(0))
	if !shown || !listed {
		return 0, false, false
	}
	p.Y = max(p.Y, list.Min.Y)                // for the headers of the columns
	last := min(v.First+v.Visible, v.Count-1) // it can be cut
	for i := m.laneOf(v.First); i <= m.laneOf(last); i++ {
		if r, seen := f.Visible(m.laneID(i)); seen && p.Y >= r.Min.Y && p.Y < r.Max.Y {
			return i, true, true
		}
	}
	line := v.First
	for i := v.First; i <= last; i++ {
		// The heading that stays in sight can cover the first ones.
		if r, seen := f.Visible(m.lineID(i)); seen && r.Min.Y <= p.Y {
			line = i
		}
	}
	return m.laneOf(line), false, true
}
