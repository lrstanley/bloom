// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"bloomfx.dev/petals/input/textedit"

	"bloomfx.dev/bloom/key"
)

// KeyMap holds the keys of a [Model].
type KeyMap struct {
	// Edit holds the keys that move the caret and edit (see
	// [textedit.DefaultKeyMap]). A filter is moved over and deleted whole, and
	// OpenChip turns it back into text.
	Edit textedit.KeyMap
	// Accept takes the suggestion under the menu's cursor.
	Accept key.Binding
	// Submit takes the suggestion instead, once the cursor was moved to it.
	// Otherwise it submits the query.
	Submit key.Binding
	// Reopen turns the filter before the caret back into text. Anywhere else, its
	// key goes to Edit.
	Reopen key.Binding
	// Next moves the menu's cursor down, or opens the menu. Prev moves it up, back
	// to where the menu had it.
	Next, Prev key.Binding
	// Older and Newer go back and forward through the queries submitted before (see
	// [Model.History]), when the menu doesn't need the key.
	Older, Newer key.Binding
	// Close closes the menu. Clear empties the field while the menu is closed.
	Close, Clear key.Binding
	// Save asks for a name to save the query as, in a field with a [Saved].
	Save key.Binding
}

// DefaultKeyMap returns the default editing keys, with tab to accept, enter to
// submit, up and down for both the menu and the history, esc to close the menu and
// then to clear, backspace to reopen a filter, and ctrl+s to save.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Edit:   textedit.DefaultKeyMap(),
		Accept: key.New("query.accept", "accept", "tab"),
		Submit: key.New("query.submit", "search", "enter"),
		Reopen: key.New("query.reopen", "edit filter", "backspace").WithSecondary(),
		Next:   key.New("query.next", "suggestions", "down").WithSecondary(),
		Prev:   key.New("query.prev", "previous suggestion", "up").WithHidden(),
		Older:  key.New("query.older", "history", "up").WithSecondary(),
		Newer:  key.New("query.newer", "newer", "down").WithHidden(),
		Close:  key.New("query.close", "close", "esc"),
		Clear:  key.New("query.clear", "clear", "esc"),
		Save:   key.New("query.save", "save", "ctrl+s"),
	}
}

// SavedKeyMap holds the keys of a [Saved]. Those that move through the searches
// and run one belong to the list (see [Saved.List]).
type SavedKeyMap struct {
	// Remove removes the search under the cursor.
	Remove key.Binding
	// Cancel leaves the name of a new search without saving it. The input's Submit key,
	// enter, saves it.
	Cancel key.Binding
}

// DefaultSavedKeyMap returns d and delete to remove a search, and esc to cancel saving
// one.
func DefaultSavedKeyMap() SavedKeyMap {
	return SavedKeyMap{
		Remove: key.New("saved.remove", "remove", "d", "delete"),
		Cancel: key.New("saved.cancel", "cancel", "esc"),
	}
}

// Registering the keys lets a [key.Map] recognize the IDs.
var (
	_ = key.Register(DefaultKeyMap())
	_ = key.Register(DefaultSavedKeyMap())
)
