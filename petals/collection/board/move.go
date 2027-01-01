// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"image"
	"time"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// visit puts the cursor on p, and scrolls there. It returns the command that says so.
func (m *Model) visit(p place) tea.Cmd {
	m.goal = -1
	return m.across(p)
}

// across is visit for a move to another column, where the cursor keeps to its height.
func (m *Model) across(p place) tea.Cmd {
	m.loose, m.aside = false, false
	if p == m.cur {
		return nil
	}
	m.cur = p
	m.remember()
	return tell(m.onMove, MoveMsg{m.event(p)})
}

// remember notes which card the cursor is on, to find it again when the items
// change.
func (m *Model) remember() {
	m.curKey = ""
	if i := m.itemAt(m.cur); i >= 0 {
		m.curKey = m.items[i].key()
	}
}

// restore puts the cursor back on its card after the items, the columns or the lanes
// changed. If the card is gone, the cursor stays as close to where it was as it can.
func (m *Model) restore() {
	p, ok := m.find(m.curKey, m.cur)
	if !ok {
		p = m.cur
		p.lane = min(p.lane, m.laneCount()-1)
		p.col = max(min(p.col, len(m.columns)-1), 0)
		if p.at = 0; len(m.columns) > 0 {
			p.at = max(min(m.cur.at, len(m.cell(p.lane, p.col))-1), 0)
		}
	}
	m.cur, m.goal = p, -1
	m.remember()
}

// stops returns how many places the cursor can be at in the cell of p. A cell whose
// cards aren't in sight, or that has none, still has one.
func (m *Model) stops(p place) int {
	if !m.shows(p) {
		return 1
	}
	return max(len(m.cell(p.lane, p.col)), 1)
}

// below returns the place n cards below the cursor, or above it if n is negative. Past
// the last card of a lane, that's in the next one.
func (m *Model) below(n int) place {
	p := m.cur
	by := 1
	if n < 0 {
		by, n = -1, -n
	}
	for range n {
		stops := m.stops(p)
		if at := min(p.at, stops-1) + by; at >= 0 && at < stops {
			p.at = at
			continue
		}
		next := place{lane: p.lane + by, col: p.col}
		if next.lane < 0 || next.lane >= m.laneCount() {
			break
		}
		if by < 0 {
			next.at = m.stops(next) - 1
		}
		p = next
	}
	return p
}

// beside returns the place in the column by columns to the right of the cursor, at the
// card that's drawn beside it. room is how many more places than it has cards the other
// column has.
func (m *Model) beside(by, room int) place {
	p := m.cur
	col := p.col + by
	if col < 0 || col >= len(m.columns) || m.folded(p.lane) {
		return p
	}
	if m.goal < 0 {
		m.goal = max(p.at-m.top(p.col), 0)
	}
	at := min(m.top(col)+m.goal, len(m.cell(p.lane, col))-1+room)
	return place{p.lane, col, max(at, 0)}
}

// down moves the cursor down by n cards, and right moves it by columns to the right. They go
// the other way if that's negative.
func (m *Model) down(n int) tea.Cmd   { return m.visit(m.below(n)) }
func (m *Model) right(by int) tea.Cmd { return m.across(m.beside(by, 0)) }

// home and end move the cursor to the first and the last card of the column.
func (m *Model) home() tea.Cmd { return m.visit(place{col: m.cur.col}) }

func (m *Model) end() tea.Cmd {
	p := place{lane: m.laneCount() - 1, col: m.cur.col}
	p.at = m.stops(p) - 1
	return m.visit(p)
}

// page returns how many cards a page key moves by, which is one less than are in sight.
func (m *Model) page() int {
	if v, ok := m.view(m.cur.col); ok {
		return max(v.Visible-v.Covered-1, 1)
	}
	return 10
}

// movable reports whether the card under the cursor can be moved.
func (m *Model) movable() bool {
	return !m.fixed && len(m.columns) > 0 && m.shows(m.cur) && m.takes(m.cur)
}

// takes reports whether the card at p can be moved or activated.
func (m *Model) takes(p place) bool {
	i := m.itemAt(p)
	return i >= 0 && !m.items[i].Disabled
}

// carry moves the card under the cursor to to, with the cursor.
func (m *Model) carry(to place) tea.Cmd {
	from := m.cur
	if from == to {
		return nil
	}
	m.lift(to)
	m.loose, m.aside = false, false
	m.moved = m.now()
	return m.settle(from, to)
}

// carryBeside moves the card under the cursor by columns to the right. In a collapsed
// column, it goes to the end.
func (m *Model) carryBeside(by int) tea.Cmd {
	to := m.beside(by, 1)
	if to.col == m.cur.col {
		return nil
	}
	if m.collapsed(to.col) {
		to.at = len(m.cell(to.lane, to.col))
	}
	return m.carry(to)
}

// carryBelow moves the card under the cursor past the one below it, or above it if by is
// -1. Past the last card of a lane, it goes into the next one that isn't folded.
func (m *Model) carryBelow(by int) tea.Cmd {
	m.goal = -1
	to := m.cur
	if at := to.at + by; at >= 0 && at < len(m.cell(to.lane, to.col)) {
		to.at = at
		return m.carry(to)
	}
	for lane := to.lane + by; lane >= 0 && lane < m.laneCount(); lane += by {
		if m.folded(lane) {
			continue
		}
		to.lane, to.at = lane, 0
		if by < 0 {
			to.at = len(m.cell(lane, to.col))
		}
		return m.carry(to)
	}
	return nil
}

// activate opens what's under the cursor: a card, a collapsed column or a folded lane.
func (m *Model) activate() tea.Cmd {
	switch {
	case len(m.columns) == 0:
		return nil
	case m.folded(m.cur.lane):
		return m.toggleLane(m.lanes[m.cur.lane].key())
	case m.collapsed(m.cur.col):
		return m.toggleColumn(m.columns[m.cur.col].key())
	case !m.takes(m.cur):
		return nil
	}
	return tell(m.onActivate, ActivateMsg{m.event(m.cur)})
}

// toggleColumn collapses or expands the column with key k, and toggleLane folds or unfolds
// the lane.
func (m *Model) toggleColumn(k string) tea.Cmd {
	m.SetCollapsed(k, !m.shut[k])
	return tell(m.onFold, FoldMsg{ID: m.id, Column: k, Folded: m.shut[k]})
}

func (m *Model) toggleLane(k string) tea.Cmd {
	m.SetFolded(k, !m.rolled[k])
	return tell(m.onFold, FoldMsg{ID: m.id, Lane: k, Folded: m.rolled[k]})
}

// view returns what the frame on screen showed of a column, or with lanes, of the board.
// It counts cards, or lines with lanes.
func (m *Model) view(col int) (bloom.ListView, bool) {
	f := m.onScreen()
	if f == nil {
		return bloom.ListView{}, false
	}
	return f.List(m.listID(col))
}

func (m *Model) onScreen() *bloom.Frame {
	if m.frame == nil {
		return nil
	}
	return m.frame()
}

// listID returns the ID of the [bloom.List] of a column's cards. With lanes, one list has
// them all.
func (m *Model) listID(col int) bloom.ID {
	if m.laned() {
		return m.id.Sub("lanes")
	}
	return m.id.Sub("cards").Sub(m.columns[col].key())
}

// top returns the first card in sight in a column. With lanes, all columns scroll as one,
// so it's 0.
func (m *Model) top(col int) int {
	if m.laned() {
		return 0
	}
	return m.tops[m.listID(col)]
}

// sync notes how far the frame on screen was scrolled. A handler that depends on it, or
// scrolls, calls it first. It does so once for each frame, as what has been scrolled since
// isn't on screen yet.
func (m *Model) sync() {
	f := m.onScreen()
	if f == nil || !m.fresh || len(m.columns) == 0 {
		return
	}
	m.fresh = false
	for col := range m.columns {
		if v, ok := f.List(m.listID(col)); ok {
			m.tops[m.listID(col)] = v.First
		}
		if m.laned() {
			break
		}
	}
	if r, ok := f.Rect(m.id); ok {
		m.left = m.window(r.Dx()).from
	}
}

// scroll scrolls a column by n cards, or the board by n lines with lanes, and reports
// whether it could. The cursor stays where it is.
func (m *Model) scroll(col, n int) bool {
	v, ok := m.view(col)
	if !ok {
		return false
	}
	id := m.listID(col)
	top := max(min(m.tops[id]+n, v.Count-v.Visible), 0)
	if top == m.tops[id] {
		return false
	}
	m.tops[id] = top
	m.loosen(col)
	return true
}

// loosen keeps the cards from following the cursor, after scrolling those of col.
func (m *Model) loosen(col int) {
	m.moved = time.Time{} // they don't glide either
	if m.laned() || col == m.cur.col {
		m.loose = true
	}
}

// pan shows the columns from n further to the right, and reports whether it could. The
// cursor stays where it is.
func (m *Model) pan(n int) bool {
	f := m.onScreen()
	if f == nil {
		return false
	}
	r, _ := f.Rect(m.id)
	was, left, aside := m.window(r.Dx()).from, m.left, m.aside
	m.left, m.aside = was+n, true
	if m.left = m.window(r.Dx()).from; m.left == was {
		m.left, m.aside = left, aside
		return false
	}
	return true
}

// CursorRect returns where what's under the cursor is on screen, as f, the frame on screen,
// shows it. Use it to place something beside it, such as a menu. It returns false if it
// isn't in sight.
func (m *Model) CursorRect(f *bloom.Frame) (image.Rectangle, bool) {
	switch {
	case f == nil || len(m.columns) == 0:
		return image.Rectangle{}, false
	case m.folded(m.cur.lane):
		return f.Visible(m.laneID(m.cur.lane))
	case m.collapsed(m.cur.col):
		return f.Visible(m.columnID(m.cur.col))
	case m.itemAt(m.cur) < 0:
		return f.Visible(m.emptyID(m.cur.lane, m.cur.col))
	}
	return f.Visible(m.cardID(m.curKey))
}

// The IDs of the parts of the board.
func (m *Model) columnID(col int) bloom.ID { return m.id.Sub("column").Sub(m.columns[col].key()) }
func (m *Model) laneID(lane int) bloom.ID  { return m.id.Sub("lane").Sub(m.lanes[lane].key()) }
func (m *Model) cardID(k string) bloom.ID  { return m.id.Sub("card").Sub(k) }

func (m *Model) emptyID(lane, col int) bloom.ID { return m.id.Sub("empty").Sub(lane).Sub(col) }
