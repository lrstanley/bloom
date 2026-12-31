// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys that a [Model] handles while it has focus.
type KeyMap struct {
	// Left, Right, Up and Down move the cursor to the cell next to it.
	Left, Right, Up, Down key.Binding
	// RowStart and RowEnd move it to the ends of its row, and First and Last to the first
	// cell and the last.
	RowStart, RowEnd, First, Last key.Binding
	// PageUp and PageDown move it by the rows in sight, or in a calendar, by a month.
	PageUp, PageDown key.Binding
	// Open activates the cell under the cursor.
	Open key.Binding
}

// DefaultKeyMap returns the arrows or h, j, k and l to move, home and end to go to the
// ends of the row, g and G to go to the first cell and the last, pgup and pgdown to go
// a page or a month, and enter or space to open.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Left:     key.New("heatmap.left", "left", "left", "h").WithHelp("←").WithGroup("move").WithOrder(-1),
		Right:    key.New("heatmap.right", "right", "right", "l").WithHelp("→").WithGroup("move").WithOrder(-1),
		Up:       key.New("heatmap.up", "up", "up", "k").WithHelp("↑").WithGroup("move").WithOrder(-1),
		Down:     key.New("heatmap.down", "down", "down", "j").WithHelp("↓").WithGroup("move").WithOrder(-1),
		RowStart: key.New("heatmap.row-start", "start of the row", "home").WithSecondary(),
		RowEnd:   key.New("heatmap.row-end", "end of the row", "end").WithSecondary(),
		First:    key.New("heatmap.first", "first", "g", "ctrl+home").WithSecondary(),
		Last:     key.New("heatmap.last", "last", "G", "ctrl+end").WithSecondary(),
		PageUp:   key.New("heatmap.page-up", "page up", "pgup").WithSecondary(),
		PageDown: key.New("heatmap.page-down", "page down", "pgdown").WithSecondary(),
		Open:     key.New("heatmap.open", "open", "enter", "space"),
	}
}

// Registered so that a [key.Map] knows the heatmap's IDs.
var _ = key.Register(DefaultKeyMap())
