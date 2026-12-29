// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package list

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/internal/shell"
)

// KeyMap is the list's own keys, which are those of its filter. The keys
// that move through the rows, and select and activate items, are the
// collection's (see [Model.RowKeyMap]).
type KeyMap struct {
	// Filter opens the filter for typing.
	Filter key.Binding
	// Apply closes the filter for typing and keeps what it shows. The keys
	// then move through the rows again.
	Apply key.Binding
	// Clear clears the filter and closes it.
	Clear key.Binding
}

// DefaultKeyMap returns / to open the filter, enter to apply it, and esc to
// clear it.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Filter: key.New("list.filter", "filter", "/"),
		Apply:  key.New("list.apply-filter", "apply filter", "enter"),
		Clear:  key.New("list.clear-filter", "clear filter", "esc"),
	}
}

// Register the keys, so that a [key.Map] knows the list's IDs.
var _ = key.Register(DefaultKeyMap())

// shell returns the keys of km that the filter takes.
func (km *KeyMap) shell() shell.Keys {
	return shell.Keys{Filter: km.Filter, Apply: km.Apply, Clear: km.Clear}
}

// handlers returns the bindings for the list's node: the list's own, then
// the program's. Keys reach the rows' and the filter's own bindings before
// these.
func (m *Model) handlers() []key.Handler {
	k := m.keys.Get().shell()
	return m.sh.Handlers(&k)
}
