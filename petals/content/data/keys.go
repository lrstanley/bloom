// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/internal/shell"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the explorer's own keys, which are those of its filter, and those
// that fold and copy. The keys that move through the rows, expand and collapse
// them are the collection's (see [Model.RowKeyMap]).
type KeyMap struct {
	// Filter opens the filter for typing.
	Filter key.Binding
	// Apply closes the filter for typing and keeps what it shows. The keys
	// then move through the rows again.
	Apply key.Binding
	// Clear clears the filter and closes it.
	Clear key.Binding
	// Fold expands or collapses the value under the cursor.
	Fold key.Binding
	// CopyPath copies the path of the value under the cursor, and CopyValue
	// the value.
	CopyPath, CopyValue key.Binding
	// ExpandInside expands the value under the cursor and everything inside
	// it, and CollapseInside collapses them (see [Model.ExpandInside] and
	// [Model.CollapseInside]).
	ExpandInside, CollapseInside key.Binding
}

// DefaultKeyMap returns the default keys: / opens the filter, enter applies it
// and esc clears it, space folds, y copies the path and Y the value, and shift
// with right and left, or L and H, expands and collapses everything inside a
// value.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Filter:         key.New("data.filter", "filter", "/"),
		Apply:          key.New("data.apply-filter", "apply filter", "enter"),
		Clear:          key.New("data.clear-filter", "clear filter", "esc"),
		Fold:           key.New("data.fold", "fold", "space"),
		CopyPath:       key.New("data.copy-path", "copy path", "y"),
		CopyValue:      key.New("data.copy-value", "copy value", "Y"),
		ExpandInside:   key.New("data.expand-inside", "expand all inside", "shift+right", "L").WithSecondary(),
		CollapseInside: key.New("data.collapse-inside", "collapse all inside", "shift+left", "H").WithSecondary(),
	}
}

// Register the keys, so that a [key.Map] knows the explorer's IDs.
var _ = key.Register(DefaultKeyMap())

// shell returns the keys of km that the filter takes.
func (km *KeyMap) shell() shell.Keys {
	return shell.Keys{Filter: km.Filter, Apply: km.Apply, Clear: km.Clear}
}

// handlers returns the bindings for the explorer's node: its own, then the
// program's. Keys reach the rows' and the filter's own bindings before these.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	k := km.shell()
	reading := func() bool { return !m.Filtering() && m.cursor() != nil }
	inside := func(fn func()) func() tea.Cmd {
		return func() tea.Cmd {
			was := m.cursor().id()
			fn()
			if m.cursor().id() == was {
				return nil
			}
			return m.sendMove()
		}
	}
	return m.sh.Handlers(
		&k,
		key.Do(km.Fold, func() tea.Cmd { return m.rows.Activate() }).
			When(func() bool { return reading() && m.cursor().branch() }),
		key.Do(km.CopyPath, m.CopyPath).When(reading),
		key.Do(km.CopyValue, m.CopyValue).When(reading),
		key.Do(km.ExpandInside, inside(m.ExpandInside)).When(reading),
		key.Do(km.CollapseInside, inside(m.CollapseInside)).When(reading),
	)
}
