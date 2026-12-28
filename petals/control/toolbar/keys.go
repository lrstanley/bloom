// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"slices"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the keys of a toolbar while it has focus. The key of each item is
// separate: see [Item.Binding].
type KeyMap struct {
	// Left and Right move to the item before or after. At the first or last
	// item, they leave the key to the nodes around the toolbar.
	Left, Right key.Binding
	// First and Last move to the first or last item.
	First, Last key.Binding
	// Press presses the item.
	Press key.Binding
	// Menu opens the menu of the item, from either part of a split button. On
	// an item without a menu, it leaves the key to the nodes around the
	// toolbar.
	Menu key.Binding
}

// DefaultKeyMap returns the default keys: left and right, or h and l, to move,
// home and end for the first and last item, enter and space to press, and down
// to open a menu.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Left:  key.New("toolbar.left", "previous tool", "left", "h").WithGroup("move").WithOrder(-1),
		Right: key.New("toolbar.right", "next tool", "right", "l").WithGroup("move").WithOrder(-1),
		First: key.New("toolbar.first", "first tool", "home").WithSecondary(),
		Last:  key.New("toolbar.last", "last tool", "end").WithSecondary(),
		Press: key.New("toolbar.press", "press", "enter", "space"),
		Menu:  key.New("toolbar.menu", "open menu", "down"),
	}
}

// Registered so that a [key.Map] knows the toolbar's IDs.
var _ = key.Register(DefaultKeyMap())

// focusKeys returns the handlers for while the toolbar has focus.
func (m *Model) focusKeys() []key.Handler {
	km := m.keys.Get()
	return []key.Handler{
		key.Do(km.Left, func() tea.Cmd { return m.move(-1) }),
		key.Do(km.Right, func() tea.Cmd { return m.move(1) }),
		key.Do(km.First, func() tea.Cmd { return m.end(1) }),
		key.Do(km.Last, func() tea.Cmd { return m.end(-1) }),
		key.Do(km.Press, func() tea.Cmd { return m.pressAt(m.current()) }),
		key.Do(km.Menu, func() tea.Cmd {
			if at, ok := m.menuOf(m.current()); ok {
				return m.openMenu(at)
			}
			return on.Pass
		}).When(func() bool { _, ok := m.menuOf(m.current()); return ok }),
	}
}

// itemKeys returns the handlers of the items' own keys, which work wherever
// the focus is.
func (m *Model) itemKeys() []key.Handler {
	var hs []key.Handler
	for i, t := range m.tools {
		b := *t.key.Get()
		if !b.Enabled() {
			continue
		}
		b.Secondary = true // the tooltip shows it, so short help doesn't repeat it
		hs = append(hs, key.Do(b, func() tea.Cmd { return m.pressKey(i) }))
	}
	return hs
}

// move moves the focus to the next part of the toolbar in direction dir.
func (m *Model) move(dir int) tea.Cmd {
	stops := m.stops()
	i := slices.Index(stops, m.current()) + dir
	if i < 0 || i >= len(stops) {
		return on.Pass
	}
	m.cursor = stops[i]
	return nil
}

// end moves the focus to the first part of the toolbar for dir 1, or to the
// last for -1.
func (m *Model) end(dir int) tea.Cmd {
	stops := m.stops()
	switch {
	case len(stops) == 0:
	case dir > 0:
		m.cursor = stops[0]
	default:
		m.cursor = stops[len(stops)-1]
	}
	return nil
}
