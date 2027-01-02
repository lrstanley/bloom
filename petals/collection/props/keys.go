// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys that a [Model] handles while it has focus, besides those that
// move the cursor, which [Model.RowKeyMap] sets.
type KeyMap struct {
	// Change does what a click on the control does: it flips a toggle, goes to the next
	// option of a choice, presses a button, opens a select, and starts typing in an
	// input. On a category's row, it folds or unfolds the category.
	Change key.Binding
	// Less and More change the value under the cursor by a step. Less turns a toggle off
	// and More turns it on. On a row without steps, Less goes to the category. On
	// a category's row, they fold and unfold it.
	Less, More key.Binding
	// Reset unsets the setting under the cursor, which then has its default. On
	// a category's row, it unsets all that's in the category.
	Reset key.Binding
	// Undo takes back the last change or reset, and Redo does it again.
	Undo, Redo key.Binding
	// Commit ends an edit and keeps what's typed, and Cancel puts back the value from
	// before it.
	Commit, Cancel key.Binding
	// Search opens the search for typing, and ClearSearch shows every setting again.
	Search, ClearSearch key.Binding
	// Modified shows only the settings that are set, or all of them again.
	Modified key.Binding
	// NextCategory and PrevCategory go to the category after or before this one.
	NextCategory, PrevCategory key.Binding
	// NextPane and PrevPane move between the categories and the settings, where they're
	// beside each other. At the last one they leave the key to the program, which
	// can then move the focus on.
	NextPane, PrevPane key.Binding
	// Retry tries again to save what couldn't be saved.
	Retry key.Binding
}

// DefaultKeyMap returns the default keys. Enter and space change a setting, left and
// right step it, r, backspace and delete reset it, u and ctrl+z undo, "/" searches, m
// shows what's modified, and "[" and "]" go from category to category.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Change:       key.New("props.change", "change", "enter", "space").WithHelp("↵"),
		Less:         key.New("props.less", "less", "left", "h").WithHelp("←/h").WithGroup("adjust"),
		More:         key.New("props.more", "more", "right", "l").WithHelp("→/l").WithGroup("adjust"),
		Reset:        key.New("props.reset", "reset", "r", "backspace", "delete").WithHelp("r"),
		Undo:         key.New("props.undo", "undo", "u", "ctrl+z").WithHelp("u"),
		Redo:         key.New("props.redo", "redo", "U", "ctrl+y", "ctrl+shift+z").WithHelp("U").WithSecondary(),
		Commit:       key.New("props.commit", "keep", "enter"),
		Cancel:       key.New("props.cancel", "put back", "esc").WithPriority(),
		Search:       key.New("props.search", "search", "/", "ctrl+f").WithHelp("/"),
		ClearSearch:  key.New("props.clear-search", "show all", "esc"),
		Modified:     key.New("props.modified", "only modified", "m"),
		NextCategory: key.New("props.next-category", "next category", "]", "ctrl+pgdown").WithHelp("]").WithGroup("category").WithSecondary(),
		PrevCategory: key.New("props.prev-category", "previous category", "[", "ctrl+pgup").WithHelp("[").WithGroup("category").WithSecondary(),
		NextPane:     key.New("props.next-pane", "settings", "tab").WithSecondary(),
		PrevPane:     key.New("props.prev-pane", "categories", "shift+tab").WithSecondary(),
		Retry:        key.New("props.retry", "save again", "ctrl+s"),
	}
}

// Registered so that a [key.Map] knows the IDs of the inspector's bindings.
var _ = key.Register(DefaultKeyMap())
