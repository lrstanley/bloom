// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys that a [Model] handles while it has focus, besides those that move
// the cursor, which [Model.RowKeyMap] sets.
type KeyMap struct {
	// Change records a new key in place of the one that Prev and Next picked, or one more
	// if they're at the "+" after the last. On a widget's row, it folds or unfolds it.
	Change key.Binding
	// Add records one more key for the binding.
	Add key.Binding
	// Type has a key typed as text rather than pressed, for one that isn't easy to press
	// here, such as esc.
	Type key.Binding
	// Remove takes the picked key away. A binding without keys is turned off.
	Remove key.Binding
	// Prev and Next pick one of the binding's keys. On a widget's row, they fold and unfold
	// it.
	Prev, Next key.Binding
	// Reset gives the binding its default keys. On a widget's row, it resets all of them.
	Reset key.Binding
	// Undo takes back the last change or reset, and Redo does it again.
	Undo, Redo key.Binding

	// Keep ends a recording at once, rather than after [Model.Wait], and Back drops the last
	// key of it. Both do so only once a key was pressed, and until then are recorded
	// themselves. Keep also ends typing, and picks an answer where a key is taken.
	Keep, Back key.Binding
	// Cancel ends a recording, typing or a question, and changes nothing.
	Cancel key.Binding
	// Swap, Unbind and Both answer what to do about a key that another binding has. Swap
	// gives the other one the key that this one had, Unbind takes the key from it, and
	// Both leaves it.
	Swap, Unbind, Both key.Binding

	// Search opens the search for typing, and ClearSearch shows every binding again.
	Search, ClearSearch key.Binding
	// Find records a key, and shows the bindings that have it.
	Find key.Binding
	// Modified shows only the bindings that are rebound, or all of them again.
	Modified key.Binding
	// NextWidget and PrevWidget go to the widget after or before this one.
	NextWidget, PrevWidget key.Binding
	// Conflict goes to the next binding that has a key in common with another.
	Conflict key.Binding
	// Retry tries again to save what couldn't be saved.
	Retry key.Binding
}

// DefaultKeyMap returns the default keys. Enter changes a key and a adds one, e types it, x,
// backspace and delete remove it, and left and right pick it. R resets, u and ctrl+z undo,
// "/" searches, f finds a key, m shows what's modified, c goes to a conflict, and "[" and
// "]" go from widget to widget.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Change: key.New("rebind.change", "change", "enter").WithHelp("↵"),
		Add:    key.New("rebind.add", "add", "a", "+").WithHelp("a"),
		Type:   key.New("rebind.type", "type", "e"),
		Remove: key.New("rebind.remove", "remove", "x", "backspace", "delete").WithHelp("x"),
		Prev:   key.New("rebind.prev", "key before", "left", "h").WithHelp("←/h").WithGroup("pick"),
		Next:   key.New("rebind.next", "key after", "right", "l").WithHelp("→/l").WithGroup("pick"),
		Reset:  key.New("rebind.reset", "reset", "r"),
		Undo:   key.New("rebind.undo", "undo", "u", "ctrl+z").WithHelp("u"),
		Redo:   key.New("rebind.redo", "redo", "U", "ctrl+y", "ctrl+shift+z").WithHelp("U").WithSecondary(),

		Keep:   key.New("rebind.keep", "keep", "enter"),
		Back:   key.New("rebind.back", "back", "backspace"),
		Cancel: key.New("rebind.cancel", "cancel", "esc"),
		Swap:   key.New("rebind.swap", "swap", "s"),
		Unbind: key.New("rebind.unbind", "unbind the other", "u"),
		Both:   key.New("rebind.both", "keep both", "b"),

		Search:      key.New("rebind.search", "search", "/", "ctrl+f").WithHelp("/"),
		ClearSearch: key.New("rebind.clear-search", "show all", "esc"),
		Find:        key.New("rebind.find", "find a key", "f"),
		Modified:    key.New("rebind.modified", "only modified", "m"),
		NextWidget:  key.New("rebind.next-widget", "next widget", "]", "ctrl+pgdown").WithHelp("]").WithGroup("widget").WithSecondary(),
		PrevWidget:  key.New("rebind.prev-widget", "previous widget", "[", "ctrl+pgup").WithHelp("[").WithGroup("widget").WithSecondary(),
		Conflict:    key.New("rebind.conflict", "next conflict", "c"),
		Retry:       key.New("rebind.retry", "save again", "ctrl+s"),
	}
}

// Registered so that a [key.Map] knows the IDs of the editor's bindings.
var _ = key.Register(DefaultKeyMap())
