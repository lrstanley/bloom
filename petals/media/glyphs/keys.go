// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/shell"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the picker's own keys. Those that move over the glyphs and pick one are
// the collection's (see [Model.RowKeyMap]).
type KeyMap struct {
	// Filter opens the search for typing.
	Filter key.Binding
	// Apply closes the search for typing and keeps what it found. The keys then
	// move over the glyphs again.
	Apply key.Binding
	// Clear clears the search and closes it.
	Clear key.Binding
	// Copy copies the glyph under the cursor.
	Copy key.Binding
	// NextSet and PrevSet go to the start of the next set and of the one before.
	// During a search, they pass over sets without a match.
	NextSet, PrevSet key.Binding
	// Tone goes to the next skin tone. It works only with emoji that come in them.
	Tone key.Binding
}

// DefaultKeyMap returns / to search, enter to apply it and esc to clear it, y to
// copy, ] and [ to go from set to set, and t for the next skin tone.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Filter:  key.New("glyphs.filter", "search", "/"),
		Apply:   key.New("glyphs.apply-filter", "apply search", "enter"),
		Clear:   key.New("glyphs.clear-filter", "clear search", "esc"),
		Copy:    key.New("glyphs.copy", "copy", "y"),
		NextSet: key.New("glyphs.next-set", "next set", "]").WithGroup("set"),
		PrevSet: key.New("glyphs.prev-set", "previous set", "[").WithGroup("set"),
		Tone:    key.New("glyphs.tone", "skin tone", "t"),
	}
}

// Registering the keys lets a [key.Map] recognize their IDs.
var _ = key.Register(DefaultKeyMap())

// DefaultRowKeyMap returns the keys of the collection under the glyphs, which are
// those of [collection.DefaultKeyMap]. Enter is labeled "pick".
func DefaultRowKeyMap() collection.KeyMap {
	km := collection.DefaultKeyMap()
	km.Activate.Label = "pick"
	return km
}

// shell returns the keys of km that the search takes.
func (km *KeyMap) shell() shell.Keys {
	return shell.Keys{Filter: km.Filter, Apply: km.Apply, Clear: km.Clear}
}

// handlers returns the bindings for the picker's node. Keys reach those of the
// collection and of the search before these.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	k := km.shell()
	some := func() bool { return m.at() != nil }
	many := func() bool { return len(m.sets) > 1 }
	return m.sh.Handlers(
		&k,
		key.Do(km.Copy, m.Copy).When(some),
		key.Do(km.PrevSet, func() tea.Cmd { return m.stepSet(-1) }).When(many),
		key.Do(km.NextSet, func() tea.Cmd { return m.stepSet(1) }).When(many),
		key.Do(km.Tone, m.NextTone).When(func() bool { return m.toned }),
	)
}
