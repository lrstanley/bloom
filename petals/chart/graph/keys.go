// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys that a [Model] handles while it has focus.
type KeyMap struct {
	// Left, Right, Up and Down go to the nearest node that way.
	Left, Right, Up, Down key.Binding
	// First and Last go to the first and the last node. Next and Prev go from one to the other,
	// in the order that the graph goes.
	First, Last, Next, Prev key.Binding
	// Open activates the selected node, or unfolds a group.
	Open key.Binding
	// Fold folds the group that the selected node is in, or unfolds the selected one.
	Fold key.Binding
	// Reach changes what lights up with the selected node (see [Model.Reach]).
	Reach key.Binding
	// PanLeft, PanRight, PanUp and PanDown move what's in sight, and Reset goes back to the
	// start.
	PanLeft, PanRight, PanUp, PanDown, Reset key.Binding
	// Clear selects nothing.
	Clear key.Binding
}

// DefaultKeyMap returns the arrows, or h, j, k and l, to go from node to node, with shift to
// move the graph, home and end to go to the first and the last node, . and , to go through them
// in order, enter to open one, space to fold its group, t to change what lights up, 0 to go back
// to the start, and esc to clear.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Left:     key.New("graph.left", "left", "left", "h").WithHelp("←").WithGroup("move").WithOrder(-1),
		Right:    key.New("graph.right", "right", "right", "l").WithHelp("→").WithGroup("move").WithOrder(-1),
		Up:       key.New("graph.up", "up", "up", "k").WithHelp("↑").WithGroup("move").WithOrder(-1),
		Down:     key.New("graph.down", "down", "down", "j").WithHelp("↓").WithGroup("move").WithOrder(-1),
		First:    key.New("graph.first", "first", "home").WithSecondary(),
		Last:     key.New("graph.last", "last", "end").WithSecondary(),
		Next:     key.New("graph.next", "next", ".").WithSecondary(),
		Prev:     key.New("graph.prev", "previous", ",").WithSecondary(),
		Open:     key.New("graph.open", "open", "enter"),
		Fold:     key.New("graph.fold", "fold", "space"),
		Reach:    key.New("graph.reach", "trace", "t"),
		PanLeft:  key.New("graph.pan-left", "pan left", "shift+left", "H").WithSecondary(),
		PanRight: key.New("graph.pan-right", "pan right", "shift+right", "L").WithSecondary(),
		PanUp:    key.New("graph.pan-up", "pan up", "shift+up", "K").WithSecondary(),
		PanDown:  key.New("graph.pan-down", "pan down", "shift+down", "J").WithSecondary(),
		Reset:    key.New("graph.reset", "back to the start", "0").WithSecondary(),
		Clear:    key.New("graph.clear", "clear", "esc").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the graph's IDs.
var _ = key.Register(DefaultKeyMap())
