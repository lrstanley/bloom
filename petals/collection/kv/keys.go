// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package kv

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys that a [Model] handles while it has focus.
type KeyMap struct {
	// Up and Down move the cursor to the row above or below. On the first row,
	// Up leaves the key to the nodes around the list, and so does Down on the
	// last.
	Up, Down key.Binding
	// Left and Right move the cursor to the column beside it, while the list has
	// more than one.
	Left, Right key.Binding
	// First and Last move the cursor to the first or the last item.
	First, Last key.Binding
	// Copy copies the value at the cursor.
	Copy key.Binding
	// Reveal shows the secret at the cursor, or hides it again.
	Reveal key.Binding
}

// DefaultKeyMap returns the arrows, and h, j, k and l, to move the cursor, home
// and end to go to the first and the last item, enter, c and y to copy, and v
// and space to reveal.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:     key.New("kv.up", "previous", "up", "k").WithHelp("↑/k").WithGroup("move").WithOrder(-1),
		Down:   key.New("kv.down", "next", "down", "j").WithHelp("↓/j").WithGroup("move").WithOrder(-1),
		Left:   key.New("kv.left", "previous column", "left", "h").WithHelp("←/h").WithSecondary(),
		Right:  key.New("kv.right", "next column", "right", "l").WithHelp("→/l").WithSecondary(),
		First:  key.New("kv.first", "first", "home").WithSecondary(),
		Last:   key.New("kv.last", "last", "end").WithSecondary(),
		Copy:   key.New("kv.copy", "copy", "enter", "c", "y"),
		Reveal: key.New("kv.reveal", "show or hide", "v", "space"),
	}
}

// Registered so that a [key.Map] knows the IDs of the list's bindings.
var _ = key.Register(DefaultKeyMap())
