// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys that a [Model] handles while it has focus.
type KeyMap struct {
	// Back and Front go to the ridge behind and to the one in front.
	Back, Front key.Binding
	// Left and Right go along the axis, and LeftFast and RightFast do so in large steps.
	Left, Right, LeftFast, RightFast key.Binding
	// Peak goes to the highest value of the ridge.
	Peak key.Binding
	// Oldest and Newest go to the ridge at the back and to the one at the front.
	Oldest, Newest key.Binding
	// Open activates the ridge.
	Open key.Binding
	// Clear points at nothing anymore.
	Clear key.Binding
}

// DefaultKeyMap returns up and down, or k and j, to go through the ridges, left and right, or
// h and l, to go along the axis, with shift for large steps, . to go to the peak, home and end
// to go to the back and to the front, enter or space to open, and esc to clear.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Back:      key.New("ridge.back", "back", "up", "k").WithHelp("↑").WithGroup("ridge").WithOrder(-1),
		Front:     key.New("ridge.front", "front", "down", "j").WithHelp("↓").WithGroup("ridge").WithOrder(-1),
		Left:      key.New("ridge.left", "left", "left", "h").WithHelp("←").WithGroup("move").WithOrder(-1),
		Right:     key.New("ridge.right", "right", "right", "l").WithHelp("→").WithGroup("move").WithOrder(-1),
		LeftFast:  key.New("ridge.left-fast", "far left", "shift+left", "H").WithSecondary(),
		RightFast: key.New("ridge.right-fast", "far right", "shift+right", "L").WithSecondary(),
		Peak:      key.New("ridge.peak", "peak", "."),
		Oldest:    key.New("ridge.oldest", "the back", "home").WithSecondary(),
		Newest:    key.New("ridge.newest", "the front", "end").WithSecondary(),
		Open:      key.New("ridge.open", "open", "enter", "space"),
		Clear:     key.New("ridge.clear", "clear", "esc").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the chart's IDs.
var _ = key.Register(DefaultKeyMap())
