// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/internal/shell"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the cards' own keys, which are those of their filter. The keys that
// move over the cards, and select and activate them, are the collection's (see
// [Model.RowKeyMap]).
type KeyMap struct {
	// Filter opens the filter for typing.
	Filter key.Binding
	// Apply closes the filter for typing and keeps what it shows. The keys
	// then move over the cards again.
	Apply key.Binding
	// Clear clears the filter and closes it.
	Clear key.Binding
}

// DefaultKeyMap returns / to open the filter, enter to apply it, and esc to
// clear it.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Filter: key.New("cards.filter", "filter", "/"),
		Apply:  key.New("cards.apply-filter", "apply filter", "enter"),
		Clear:  key.New("cards.clear-filter", "clear filter", "esc"),
	}
}

// Register the keys, so that a [key.Map] knows the cards' IDs.
var _ = key.Register(DefaultKeyMap())

// shell returns the keys of km that the filter takes.
func (km *KeyMap) shell() shell.Keys {
	return shell.Keys{Filter: km.Filter, Apply: km.Apply, Clear: km.Clear}
}

// Action is something to do with an item, such as editing it. The card under
// the cursor shows its key and label, and so do help and the footer. A click on
// it there runs it too, on that card or on the one under the pointer.
type Action struct {
	// Key is the action's key, and its label names the action.
	Key key.Binding
	// Run runs the action on an item.
	Run func(e Event) tea.Cmd
	// When, if set, reports whether an item has the action. It isn't asked
	// about disabled items, which have none.
	When func(e Event) bool
}

// on reports whether the item of e has the action.
func (a *Action) on(e Event) bool {
	return a.Key.Enabled() && a.Run != nil && !e.Item.Disabled && (a.When == nil || a.When(e))
}

// run runs the action on the item under the cursor, if it has it.
func (m *Model) run(a *Action) tea.Cmd {
	if e, ok := m.current(); ok && a.on(e) {
		return a.Run(e)
	}
	return nil
}

// handlers returns the bindings for the cards' node: the filter's, the
// actions', then the program's. Keys reach the rows' and the filter's own
// bindings before these.
func (m *Model) handlers() []key.Handler {
	k := m.keys.Get().shell()
	hs := make([]key.Handler, len(m.actions))
	for i := range m.actions {
		a := &m.actions[i]
		hs[i] = key.Do(a.Key, func() tea.Cmd { return m.run(a) }).When(func() bool {
			e, ok := m.current()
			return ok && a.on(e)
		})
	}
	return m.sh.Handlers(&k, hs...)
}
