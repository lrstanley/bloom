// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys that a [Model] handles while it has focus.
type KeyMap struct {
	// Left, Right, Up and Down move the cursor to the tile next to it.
	Left, Right, Up, Down key.Binding
	// First and Last move it to the first tile and the last.
	First, Last key.Binding
	// Open zooms into the item under the cursor, or activates it if there's nothing
	// inside it.
	Open key.Binding
	// In zooms one level toward the cursor, and Out one level back up.
	In, Out key.Binding
}

// DefaultKeyMap returns the arrows or h, j, k and l to move, home and end to go to the
// ends, enter to open, + to zoom in by a level, and -, backspace or esc to zoom out.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Left:  key.New("treemap.left", "left", "left", "h").WithHelp("←").WithGroup("move").WithOrder(-1),
		Right: key.New("treemap.right", "right", "right", "l").WithHelp("→").WithGroup("move").WithOrder(-1),
		Up:    key.New("treemap.up", "up", "up", "k").WithHelp("↑").WithGroup("move").WithOrder(-1),
		Down:  key.New("treemap.down", "down", "down", "j").WithHelp("↓").WithGroup("move").WithOrder(-1),
		First: key.New("treemap.first", "first", "home", "g").WithSecondary(),
		Last:  key.New("treemap.last", "last", "end", "G").WithSecondary(),
		Open:  key.New("treemap.open", "open", "enter"),
		In:    key.New("treemap.in", "zoom in", "+", "=").WithHelp("+").WithGroup("zoom"),
		Out:   key.New("treemap.out", "zoom out", "-", "backspace", "esc").WithHelp("-").WithGroup("zoom"),
	}
}

// Registered so that a [key.Map] knows the map's IDs.
var _ = key.Register(DefaultKeyMap())
