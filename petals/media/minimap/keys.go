// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys that a [Map] handles while it has focus.
type KeyMap struct {
	// Up and Down scroll the text by as many rows as a row of the map has lines.
	Up, Down key.Binding
	// PageUp and PageDown scroll it by as much as is in sight, and Top and Bottom to
	// the ends.
	PageUp, PageDown, Top, Bottom key.Binding
	// Next and Prev go to the next mark and the one before.
	Next, Prev key.Binding
}

// DefaultKeyMap returns the arrows or j and k, pgup, pgdown, home and end to scroll,
// and n and N or the brackets to go from mark to mark.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:       key.New("minimap.up", "up", "up", "k").WithHelp("↑").WithGroup("scroll"),
		Down:     key.New("minimap.down", "down", "down", "j").WithHelp("↓").WithGroup("scroll"),
		PageUp:   key.New("minimap.page-up", "page up", "pgup").WithSecondary(),
		PageDown: key.New("minimap.page-down", "page down", "pgdown").WithSecondary(),
		Top:      key.New("minimap.top", "start", "home", "g").WithSecondary(),
		Bottom:   key.New("minimap.bottom", "end", "end", "G").WithSecondary(),
		Next:     key.New("minimap.next", "next mark", "n", "]").WithHelp("n").WithGroup("marks"),
		Prev:     key.New("minimap.prev", "previous mark", "N", "[").WithHelp("N").WithGroup("marks"),
	}
}

// Registered so that a [key.Map] knows the map's IDs.
var _ = key.Register(DefaultKeyMap())
