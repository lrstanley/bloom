// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/collection"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the keys of a transfer list that move items across, and move the
// focus between its sides. They work from either side, but while a filter is open
// for typing, those that move items edit its text instead. The keys that move the
// cursor and mark items are those of the lists (see
// [bloomfx.dev/petals/collection.KeyMap]).
type KeyMap struct {
	// Add moves the marked items to the chosen side. If none are marked, and
	// the focus is on the available side, it moves the item under the cursor.
	// Remove does the same in the other direction.
	Add, Remove key.Binding
	// AddAll moves every item that the available side shows, and RemoveAll
	// every item that the chosen side shows. A filter leaves out the others.
	AddAll, RemoveAll key.Binding
	// Next goes on from the available side to the chosen one, and Prev goes
	// back. At other times, their keys are left to the program, where tab moves
	// the focus.
	Next, Prev key.Binding
}

// DefaultKeyMap returns the default keys: right and left, or l and h, to move
// items across, the arrows with shift to move all of them, and tab and shift+tab
// to go to the other side.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Add:       key.New("transfer.add", "add", "right", "l").WithHelp("→/l"),
		Remove:    key.New("transfer.remove", "remove", "left", "h").WithHelp("←/h"),
		AddAll:    key.New("transfer.add-all", "add all", "shift+right"),
		RemoveAll: key.New("transfer.remove-all", "remove all", "shift+left"),
		Next:      key.New("transfer.next", "chosen side", "tab"),
		Prev:      key.New("transfer.prev", "available side", "shift+tab"),
	}
}

// Registered so that a [key.Map] knows the transfer list's IDs.
var _ = key.Register(DefaultKeyMap())

// rowKeys returns the keys of the rows of a side, labeled by what they do here.
func rowKeys(s side) collection.KeyMap {
	km := collection.DefaultKeyMap()
	km.Toggle.Label = "mark"
	km.Activate.Label = "add this one"
	// Short help lists the keys that move the marked items instead.
	km.Activate.Secondary = true
	if s == chosen {
		km.Activate.Label = "remove this one"
		// Reordering is easy to miss, so short help lists it too.
		km.MoveUp, km.MoveDown = km.MoveUp.WithGroup("reorder"), km.MoveDown.WithGroup("reorder")
		km.MoveUp.Secondary, km.MoveDown.Secondary = false, false
	}
	return km
}

// handlers returns the bindings for the transfer list's node.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	across := func(b key.Binding, a action) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.press(a) }).
			When(func() bool { return !m.lists[m.side()].Filtering() && m.can(a) })
	}
	to := func(b key.Binding, s side) key.Handler {
		return key.Do(b, func() tea.Cmd { m.goTo(s); return nil }).
			When(func() bool { return m.side() != s })
	}
	return []key.Handler{
		across(km.Add, add), across(km.AddAll, addAll),
		across(km.Remove, remove), across(km.RemoveAll, removeAll),
		to(km.Next, chosen), to(km.Prev, available),
	}
}
