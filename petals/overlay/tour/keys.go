// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour

import "bloomfx.dev/bloom/key"

// KeyMap is the keys of a [Tour]. They work while its callout is open.
type KeyMap struct {
	// Next goes to the next step, and ends the tour at the last. Back goes to
	// the step before.
	Next, Back key.Binding
	// Skip ends the tour early. For a tour from [NewBeacons], it closes the
	// callout, and leaves its beacon.
	Skip key.Binding
	// Up, Down, PageUp and PageDown scroll a step that doesn't all fit.
	Up, Down, PageUp, PageDown key.Binding
}

// DefaultKeyMap returns the tour's default keys.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Next:     key.New("tour.next", "next", "enter", "right"),
		Back:     key.New("tour.back", "back", "left"),
		Skip:     key.New("tour.skip", "skip", "esc"),
		Up:       key.New("tour.up", "scroll up", "up").WithGroup("scroll"),
		Down:     key.New("tour.down", "scroll down", "down").WithGroup("scroll"),
		PageUp:   key.New("tour.page-up", "scroll up a page", "pgup").WithHidden(),
		PageDown: key.New("tour.page-down", "scroll down a page", "pgdown").WithHidden(),
	}
}

var _ = key.Register(DefaultKeyMap())
