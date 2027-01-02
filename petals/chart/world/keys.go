// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys that a [Model] handles while it has focus.
type KeyMap struct {
	// Left, Right, Up and Down go to the nearest country or place that way.
	Left, Right, Up, Down key.Binding
	// First and Last go to the country with the highest value and to that with the lowest. Next
	// and Prev go from one to the other.
	First, Last, Next, Prev key.Binding
	// ZoomIn and ZoomOut zoom around what's pointed at, and Reset shows all of the earth.
	ZoomIn, ZoomOut, Reset key.Binding
	// West, East, North and South move the map, or turn the globe.
	West, East, North, South key.Binding
	// Open activates what's pointed at.
	Open key.Binding
	// Clear points at nothing anymore.
	Clear key.Binding
}

// DefaultKeyMap returns the arrows, or h, j, k and l, to go from country to country, with
// shift to move the map, home and end to go to the highest value and the lowest, . and , to
// go through them in that order, + and - to zoom, 0 to show all of it, enter or space to open,
// and esc to clear.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Left:    key.New("world.left", "left", "left", "h").WithHelp("←").WithGroup("move").WithOrder(-1),
		Right:   key.New("world.right", "right", "right", "l").WithHelp("→").WithGroup("move").WithOrder(-1),
		Up:      key.New("world.up", "up", "up", "k").WithHelp("↑").WithGroup("move").WithOrder(-1),
		Down:    key.New("world.down", "down", "down", "j").WithHelp("↓").WithGroup("move").WithOrder(-1),
		First:   key.New("world.first", "highest", "home").WithSecondary(),
		Last:    key.New("world.last", "lowest", "end").WithSecondary(),
		Next:    key.New("world.next", "next by value", ".").WithSecondary(),
		Prev:    key.New("world.prev", "previous by value", ",").WithSecondary(),
		ZoomIn:  key.New("world.zoom-in", "zoom in", "+", "=").WithHelp("+").WithGroup("zoom"),
		ZoomOut: key.New("world.zoom-out", "zoom out", "-", "_").WithHelp("-").WithGroup("zoom"),
		Reset:   key.New("world.reset", "all of it", "0").WithSecondary(),
		West:    key.New("world.west", "west", "shift+left", "H").WithSecondary(),
		East:    key.New("world.east", "east", "shift+right", "L").WithSecondary(),
		North:   key.New("world.north", "north", "shift+up", "K").WithSecondary(),
		South:   key.New("world.south", "south", "shift+down", "J").WithSecondary(),
		Open:    key.New("world.open", "open", "enter", "space"),
		Clear:   key.New("world.clear", "clear", "esc").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the map's IDs.
var _ = key.Register(DefaultKeyMap())
