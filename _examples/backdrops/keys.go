// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/nav"
)

// keys are the app's own bindings, which go on the outermost node. The
// dialog is modal, so while it is open only Quit, a priority binding, still
// works. Those of the screen's tabs are in screenKeys.
type keys struct {
	Backdrop, Dialog, Pause, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Backdrop: key.New("app.backdrop", "dialog backdrop", "b"),
		Dialog:   key.New("app.dialog", "dialog", "d"),
		Pause:    key.New("app.pause", "pause", "space"),
		Quit:     key.New("app.quit", "quit", "q", "ctrl+c").WithPriority().WithWeight(1),
	}
}

// Registering the bindings lets a key.Map rebind them by ID, for example
// from a config file.
var _ = key.Register(defaultKeys())

// screenKeys returns the keys of the tabs that pick the screen's backdrop.
// Tab and the arrows go round the tabs wherever the focus is. The other keys
// that would work without focus are turned off.
func screenKeys() nav.TabsKeyMap {
	km := nav.DefaultTabsKeyMap().FocusedOnly()
	km.Next = km.Next.WithKeys("tab", "right", "l", "down", "j").WithGroup("").WithDisabled(false)
	km.Next.Label = "screen backdrop"
	// Help leaves out the previous key, because it follows from the
	// next key.
	km.Prev = km.Prev.WithKeys("shift+tab", "left", "h", "up", "k").WithGroup("").WithSecondary().WithDisabled(false)
	km.Prev.Label = "previous screen backdrop"
	return km
}
