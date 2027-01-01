// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the keys a [Model] handles.
type KeyMap struct {
	// Up and Down move the cursor over the cards of a column, and Left and Right
	// to the column beside it.
	Up, Down, Left, Right key.Binding
	// PageUp and PageDown move it by as many cards as are in sight. Home and End
	// move it to the first and the last card of the column.
	PageUp, PageDown, Home, End key.Binding
	// Activate activates the card under the cursor. It expands a collapsed column
	// and unfolds a folded lane.
	Activate key.Binding
	// MoveLeft and MoveRight move the card under the cursor to the column beside
	// it. MoveUp and MoveDown move it past the card above or below it, and on into
	// the next lane.
	MoveLeft, MoveRight, MoveUp, MoveDown key.Binding
	// Collapse collapses or expands the column under the cursor. Fold folds or
	// unfolds the lane, and is bound only on a board with lanes.
	Collapse, Fold key.Binding
	// Cancel puts a card that's being dragged back. It's bound only during a drag.
	Cancel key.Binding
}

// DefaultKeyMap returns the default keys:
//
//   - the arrows, and h, j, k and l, move the cursor, as do page up, page down,
//     home and end
//   - shift with an arrow, and H, J, K and L, move the card under the cursor
//   - enter activates the card
//   - c collapses the column, and f folds the lane
//   - esc cancels a drag
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:        key.New("board.up", "up", "up", "k").WithHelp("↑/k").WithGroup("move").WithOrder(-2),
		Down:      key.New("board.down", "down", "down", "j").WithHelp("↓/j").WithGroup("move").WithOrder(-2),
		Left:      key.New("board.left", "left", "left", "h").WithHelp("←/h").WithGroup("move").WithOrder(-2),
		Right:     key.New("board.right", "right", "right", "l").WithHelp("→/l").WithGroup("move").WithOrder(-2),
		PageUp:    key.New("board.page-up", "page up", "pgup").WithSecondary(),
		PageDown:  key.New("board.page-down", "page down", "pgdown").WithSecondary(),
		Home:      key.New("board.home", "first card", "home").WithSecondary(),
		End:       key.New("board.end", "last card", "end").WithSecondary(),
		Activate:  key.New("board.activate", "open", "enter"),
		MoveLeft:  key.New("board.move-left", "move card left", "shift+left", "H").WithGroup("move card").WithOrder(-1),
		MoveRight: key.New("board.move-right", "move card right", "shift+right", "L").WithGroup("move card").WithOrder(-1),
		MoveUp:    key.New("board.move-up", "move card up", "shift+up", "K").WithSecondary(),
		MoveDown:  key.New("board.move-down", "move card down", "shift+down", "J").WithSecondary(),
		Collapse:  key.New("board.collapse", "collapse column", "c"),
		Fold:      key.New("board.fold", "fold lane", "f"),
		Cancel:    key.New("board.cancel", "cancel", "esc"),
	}
}

// Register the keys, so that a [key.Map] knows the board's IDs.
var _ = key.Register(DefaultKeyMap())

// handlers returns the key bindings for the board's node.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	// While a card is dragged, the keys would take the cursor off it.
	do := func(b key.Binding, when func() bool, fn func() tea.Cmd) key.Handler {
		return key.Do(b, func() tea.Cmd { m.sync(); return fn() }).When(func() bool { return !m.Dragging() && when() })
	}
	by := func(fn func(int) tea.Cmd, n int) func() tea.Cmd { return func() tea.Cmd { return fn(n) } }
	some := func() bool { return len(m.columns) > 0 }
	hs := []key.Handler{
		do(km.Up, some, by(m.down, -1)),
		do(km.Down, some, by(m.down, 1)),
		do(km.Left, some, by(m.right, -1)),
		do(km.Right, some, by(m.right, 1)),
		do(km.PageUp, some, func() tea.Cmd { return m.down(-m.page()) }),
		do(km.PageDown, some, func() tea.Cmd { return m.down(m.page()) }),
		do(km.Home, some, m.home),
		do(km.End, some, m.end),
		do(km.Activate, func() bool { return some() && (!m.shows(m.cur) || m.takes(m.cur)) }, m.activate),
	}
	if !m.fixed {
		hs = append(hs,
			do(km.MoveLeft, m.movable, by(m.carryBeside, -1)),
			do(km.MoveRight, m.movable, by(m.carryBeside, 1)),
			do(km.MoveUp, m.movable, by(m.carryBelow, -1)),
			do(km.MoveDown, m.movable, by(m.carryBelow, 1)),
			key.Do(km.Cancel, m.cancel).When(m.Dragging),
		)
	}
	hs = append(hs, do(km.Collapse, some, func() tea.Cmd { return m.toggleColumn(m.columns[m.cur.col].key()) }))
	if m.laned() {
		hs = append(hs, do(km.Fold, some, func() tea.Cmd { return m.toggleLane(m.lanes[m.cur.lane].key()) }))
	}
	return append(hs, m.extra...)
}

// HandleKey handles key press k with the board's keys, as [key.Run] does, and reports
// whether it used it. f is the frame on screen, which tells how many cards are in
// sight.
//
// It's for a program that routes keys itself. With [bloom.Root.Update], keys already
// reach the board's node.
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if f != nil {
		m.frame = func() *bloom.Frame { return f }
	}
	return key.Run(k, m.handlers()...)
}
