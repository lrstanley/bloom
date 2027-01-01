// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package popup asks for the desktop's context menu. There is only one, which
// the desktop draws above everything else. Whatever has a menu sends its items
// in an [OpenMsg], so that none of the components keeps a menu of its own.
package popup

import (
	"image"

	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// OpenMsg asks the desktop to open the context menu with Items at At, a cell
// of the screen.
type OpenMsg struct {
	At    image.Point
	Items []menu.Item
}

// Open returns the command that opens the context menu with items at a cell of
// the screen.
func Open(at image.Point, items []menu.Item) tea.Cmd {
	return func() tea.Msg { return OpenMsg{At: at, Items: items} }
}

// On returns the handler of a node with a context menu. A right click opens it
// at the pointer, with what items returns at that moment.
func On(items func() []menu.Item) on.Handler {
	return on.RightClickAt(func(e on.Event) tea.Cmd { return Open(e.Screen, items()) })
}
