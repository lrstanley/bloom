// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"cmp"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// Column is a column of a board, such as "In progress".
type Column struct {
	// Key identifies the column, for an [Item] to say which one it's in. If it's
	// empty, the title is the key.
	Key string
	// Title is the text of its header.
	Title string
	// Limit is how many cards should be in it at most, in all lanes together. The
	// header warns once there are more, but they can still be moved there. Zero is
	// for no limit.
	Limit int
}

func (c *Column) key() string { return cmp.Or(c.Key, c.Title) }

// Lane is a part of a board that goes across its columns, such as a team. It's
// also called a swimlane.
type Lane struct {
	// Key identifies the lane, for an [Item] to say which one it's in. If it's
	// empty, the title is the key.
	Key string
	// Title is the text of its heading.
	Title string
}

func (l *Lane) key() string { return cmp.Or(l.Key, l.Title) }

// Label is a short text on a card that says what it's about, in a tone.
type Label struct {
	Text string
	Tone style.Tone
}

// Item is what a card shows.
type Item struct {
	// Key identifies the item. The cursor follows it when [Model.SetItems]
	// replaces the items. If it's empty, the title is the key. Each item needs a
	// key of its own.
	Key string
	// Column is the key of the column it's in. An item in a column that the board
	// doesn't have isn't shown.
	Column string
	// Lane is the key of the lane it's in, on a board that has lanes. An item in a
	// lane that the board doesn't have isn't shown.
	Lane string
	// Title is what the card says first.
	Title string
	// Labels go under the title. Those that don't fit are counted, as in "+2".
	Labels []Label
	// Assignee is the name of who works on it. The card shows the initials.
	Assignee string
	// Disabled is for an item that can't be moved or activated. Reason says why, in
	// place of the labels.
	Disabled bool
	Reason   string
}

func (it *Item) key() string { return cmp.Or(it.Key, it.Title) }

// footed reports whether there's anything to show under the item's title.
func (it *Item) footed() bool {
	return len(it.Labels) > 0 || it.Assignee != "" || it.Disabled && it.Reason != ""
}

// Event says where on a board something happened.
type Event struct {
	// ID is the board's ID.
	ID bloom.ID
	// Key is the key of the card there, and Item its item. They're empty if the
	// cursor isn't on a card. It can also be on a collapsed column, a folded lane,
	// or a column with no cards.
	Key  string
	Item Item
	// Column and Lane are the keys of the column and the lane. Lane is empty on a
	// board without lanes.
	Column, Lane string
}

// MoveMsg is sent when the cursor moves, unless [Model.OnMove] is set.
type MoveMsg struct{ Event }

// ActivateMsg is sent when a card is activated, unless [Model.OnActivate] is
// set.
type ActivateMsg struct{ Event }

// DropMsg is sent when the user moved a card, with the mouse or the keys, unless
// [Model.OnDrop] is set. The board has already moved it. If the program can't
// store the move, give the board the items as they were with [Model.SetItems].
type DropMsg struct {
	// Event is where the card is now. Its Item has the new column and lane.
	Event

	// FromColumn and FromLane are the keys of the column and the lane it was in.
	FromColumn, FromLane string
	// Before is the key of the card that it's before, in its column and lane. It's
	// empty if it's the last one there.
	Before string
	// Index is its position among the cards of its column and lane, from 0.
	Index int
}

// FoldMsg is sent when the user collapses or expands a column, or folds or unfolds
// a lane, unless [Model.OnFold] is set.
type FoldMsg struct {
	ID bloom.ID
	// Column is the key of the column, or Lane that of the lane. The other one is
	// empty.
	Column, Lane string
	// Folded is whether it's collapsed or folded now.
	Folded bool
}

// place is a place on a board: position at of the cards of a column in a lane. A
// board without lanes has one, which is lane 0.
type place struct{ lane, col, at int }

// laneCount returns how many lanes there are, where a board without any is one.
func (m *Model) laneCount() int { return max(len(m.lanes), 1) }

// laned reports whether the board has lanes.
func (m *Model) laned() bool { return len(m.lanes) > 0 }

// cell returns the cards of a column in a lane, as indexes into the items.
func (m *Model) cell(lane, col int) []int { return m.cells[lane*len(m.columns)+col] }

func (m *Model) setCell(lane, col int, cards []int) { m.cells[lane*len(m.columns)+col] = cards }

// deal puts the items into the cells they belong to.
func (m *Model) deal() {
	cols := make(map[string]int, len(m.columns))
	for i := range m.columns {
		cols[m.columns[i].key()] = i
	}
	lanes := make(map[string]int, len(m.lanes))
	for i := range m.lanes {
		lanes[m.lanes[i].key()] = i
	}
	m.cells = make([][]int, m.laneCount()*len(m.columns))
	m.footers = false
	for i := range m.items {
		it := &m.items[i]
		col, ok := cols[it.Column]
		lane := 0
		if ok && m.laned() {
			lane, ok = lanes[it.Lane]
		}
		if ok {
			m.setCell(lane, col, append(m.cell(lane, col), i))
			m.footers = m.footers || it.footed()
		}
	}
}

// itemAt returns the index of the item at p, or -1 if there's no card.
func (m *Model) itemAt(p place) int {
	if len(m.columns) == 0 {
		return -1
	}
	cards := m.cell(p.lane, p.col)
	if p.at < 0 || p.at >= len(cards) {
		return -1
	}
	return cards[p.at]
}

// find returns where the card with key k is. It looks at place near first.
func (m *Model) find(k string, near place) (place, bool) {
	if k == "" {
		return place{}, false
	}
	if near.lane < m.laneCount() && near.col < len(m.columns) {
		if i := m.itemAt(near); i >= 0 && m.items[i].key() == k {
			return near, true
		}
	}
	for c, cards := range m.cells {
		for at, i := range cards {
			if m.items[i].key() == k {
				return place{c / len(m.columns), c % len(m.columns), at}, true
			}
		}
	}
	return place{}, false
}

// count returns how many cards are in a column, in all lanes together.
func (m *Model) count(col int) int {
	n := 0
	for lane := range m.laneCount() {
		n += len(m.cell(lane, col))
	}
	return n
}

// laneLen returns how many cards are in a lane.
func (m *Model) laneLen(lane int) int {
	n := 0
	for col := range m.columns {
		n += len(m.cell(lane, col))
	}
	return n
}

func (m *Model) collapsed(col int) bool { return m.shut[m.columns[col].key()] }

func (m *Model) folded(lane int) bool { return m.laned() && m.rolled[m.lanes[lane].key()] }

// event returns the event for p.
func (m *Model) event(p place) Event {
	e := Event{ID: m.id}
	if len(m.columns) == 0 {
		return e
	}
	e.Column = m.columns[p.col].key()
	if m.laned() {
		e.Lane = m.lanes[p.lane].key()
	}
	if i := m.itemAt(p); i >= 0 && m.shows(p) {
		e.Key, e.Item = m.items[i].key(), m.items[i]
	}
	return e
}

// shows reports whether the cards at p are in sight, rather than in a collapsed
// column or a folded lane.
func (m *Model) shows(p place) bool { return !m.collapsed(p.col) && !m.folded(p.lane) }

// settle stores in the items that the card at to was moved there from from, and
// returns the command that tells the program.
func (m *Model) settle(from, to place) tea.Cmd {
	if from == to {
		return nil
	}
	cards := m.cell(to.lane, to.col)
	i := cards[to.at]
	it := m.items[i]
	msg := DropMsg{FromColumn: it.Column, FromLane: it.Lane, Index: to.at}
	it.Column = m.columns[to.col].key()
	if m.laned() {
		it.Lane = m.lanes[to.lane].key()
	}

	// Put it next to its neighbor in the items too, so that they're in the order
	// that the board shows them in.
	at := i
	switch {
	case to.at+1 < len(cards):
		at = cards[to.at+1]
		msg.Before = m.items[at].key()
	case to.at > 0:
		at = cards[to.at-1] + 1
	}
	if at > i {
		at--
	}
	m.items = slices.Insert(slices.Delete(m.items, i, i+1), at, it)
	m.deal()

	msg.Event = Event{ID: m.id, Key: it.key(), Item: it, Column: it.Column}
	if m.laned() {
		msg.Lane = it.Lane
	} else {
		msg.FromLane = ""
	}
	return tell(m.onDrop, msg)
}

// tell runs fn with msg, or without one sends it.
func tell[M any](fn func(M) tea.Cmd, msg M) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}
