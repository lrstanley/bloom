// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tree

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/internal/shell"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the tree's own keys, which are those of its filter and the one
// that reads a branch's children again. The keys that move through the rows,
// expand and collapse branches, and select, activate and move items are the
// collection's (see [Model.RowKeyMap]).
type KeyMap struct {
	// Filter opens the filter for typing.
	Filter key.Binding
	// Apply closes the filter for typing and keeps what it shows. The keys
	// then move through the rows again.
	Apply key.Binding
	// Clear clears the filter and closes it.
	Clear key.Binding
	// Retry reads the children of the branch under the cursor again, after
	// they couldn't be read.
	Retry key.Binding
}

// DefaultKeyMap returns / to open the filter, enter to apply it, esc to
// clear it, and r to try reading a branch's children again.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Filter: key.New("tree.filter", "filter", "/"),
		Apply:  key.New("tree.apply-filter", "apply filter", "enter"),
		Clear:  key.New("tree.clear-filter", "clear filter", "esc"),
		Retry:  key.New("tree.retry", "retry", "r"),
	}
}

// Register the keys, so that a [key.Map] knows the tree's IDs.
var _ = key.Register(DefaultKeyMap())

// shell returns the keys of km that the filter takes.
func (km *KeyMap) shell() shell.Keys {
	return shell.Keys{Filter: km.Filter, Apply: km.Apply, Clear: km.Clear}
}

// handlers returns the bindings for the tree's node: the tree's own, then
// the program's. Keys reach the rows' and the filter's own bindings before
// these.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	k := km.shell()
	return m.sh.Handlers(&k, key.Do(km.Retry, func() tea.Cmd {
		_, ck, _ := m.Cursor()
		return m.Retry(ck)
	}).When(func() bool {
		_, ck, ok := m.Cursor()
		return ok && !m.Filtering() && m.Failed(ck) != ""
	}))
}
