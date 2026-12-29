// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timeline

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/internal/shell"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the timeline's own keys. The keys that move through the events, and
// enter, are the collection's (see [Model.RowKeyMap]).
type KeyMap struct {
	// Filter opens the filter for typing.
	Filter key.Binding
	// Apply closes the filter for typing and keeps what it shows. The keys
	// then move through the events again.
	Apply key.Binding
	// Clear clears the filter and closes it.
	Clear key.Binding
	// Fold expands or folds the event under the cursor. Expand only expands
	// it, and Collapse only folds it.
	Fold, Expand, Collapse key.Binding
	// Open activates the event under the cursor, as a click on its target
	// does, whether or not it has details to expand.
	Open key.Binding
	// Times switches between how long ago the events were and the time of day.
	Times key.Binding
}

// DefaultKeyMap returns the default keys: / opens the filter, enter applies it
// and esc clears it, space folds, right and left, or l and h, expand and collapse,
// o opens an event's target, and t switches the times.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Filter:   key.New("timeline.filter", "filter", "/"),
		Apply:    key.New("timeline.apply-filter", "apply filter", "enter"),
		Clear:    key.New("timeline.clear-filter", "clear filter", "esc"),
		Fold:     key.New("timeline.fold", "details", "space"),
		Expand:   key.New("timeline.expand", "expand", "right", "l").WithHelp("→/l").WithSecondary(),
		Collapse: key.New("timeline.collapse", "collapse", "left", "h").WithHelp("←/h").WithSecondary(),
		Open:     key.New("timeline.open", "open target", "o"),
		Times:    key.New("timeline.times", "times", "t"),
	}
}

// Register the keys, so that a [key.Map] knows the timeline's IDs.
var _ = key.Register(DefaultKeyMap())

// shell returns the keys of km that the filter takes.
func (km *KeyMap) shell() shell.Keys {
	return shell.Keys{Filter: km.Filter, Apply: km.Apply, Clear: km.Clear}
}

// handlers returns the bindings for the timeline's node: its own, then the
// program's. Keys reach the rows' and the filter's own bindings before these.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	k := km.shell()
	reading := func() bool { return !m.Filtering() && m.at() >= 0 }
	folds := func() bool { return reading() && m.foldable(m.at()) }
	open := func() bool { return m.Expanded(m.keyOf(m.at())) }
	toggle := func() tea.Cmd { return m.toggle(m.at()) }
	return m.sh.Handlers(
		&k,
		key.Do(km.Fold, toggle).When(folds),
		key.Do(km.Expand, toggle).When(func() bool { return folds() && !open() }),
		key.Do(km.Collapse, toggle).When(func() bool { return folds() && open() }),
		key.Do(km.Open, func() tea.Cmd { return m.activate(m.at()) }).
			When(func() bool { return reading() && m.events[m.at()].Target != "" }),
		key.Do(km.Times, func() tea.Cmd { m.exact = !m.exact; return nil }).
			When(func() bool { return !m.Filtering() && len(m.events) > 0 }),
	)
}
