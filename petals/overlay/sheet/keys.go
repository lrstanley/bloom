// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sheet

import "bloomfx.dev/bloom/key"

// KeyMap is the keys of a [Sheet]. They work while it's open, from anywhere that doesn't
// use them itself.
type KeyMap struct {
	// Close closes the sheet. It's shown beside the button that does.
	Close key.Binding
	// Left and Right move the edge of a sheet on the left or the right by a few cells, and
	// Up and Down that of one at the top or the bottom by a row.
	Left, Right, Up, Down key.Binding
	// Reset goes back to the size of [Sheet.Start].
	Reset key.Binding
	// ScrollUp, ScrollDown, PageUp and PageDown scroll the content, with [Sheet.Scroll],
	// while it doesn't all fit.
	ScrollUp, ScrollDown, PageUp, PageDown key.Binding
}

// DefaultKeyMap returns the sheet's default keys.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Close:      key.New("sheet.close", "close", "esc"),
		Left:       key.New("sheet.left", "edge left", "ctrl+left").WithGroup("resize").WithSecondary(),
		Right:      key.New("sheet.right", "edge right", "ctrl+right").WithGroup("resize").WithSecondary(),
		Up:         key.New("sheet.up", "edge up", "ctrl+up").WithGroup("resize").WithSecondary(),
		Down:       key.New("sheet.down", "edge down", "ctrl+down").WithGroup("resize").WithSecondary(),
		Reset:      key.New("sheet.reset", "reset size", "alt+0").WithGroup("resize").WithSecondary(),
		ScrollUp:   key.New("sheet.scroll-up", "scroll up", "up").WithGroup("scroll"),
		ScrollDown: key.New("sheet.scroll-down", "scroll down", "down").WithGroup("scroll"),
		PageUp:     key.New("sheet.page-up", "scroll up a page", "pgup").WithHidden(),
		PageDown:   key.New("sheet.page-down", "scroll down a page", "pgdown").WithHidden(),
	}
}

var _ = key.Register(DefaultKeyMap())
