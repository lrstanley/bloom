// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import "bloomfx.dev/bloom/key"

// keys are the desktop's own bindings, which go on the outermost node. The
// window manager's bindings go on the window in front.
type keys struct {
	Quit, Logout key.Binding
	// Leave takes the keys from what's in the window in front, such as an
	// editor, so that they work the desktop. Enter gives them back. A terminal
	// has the same keys of its own.
	Leave, Enter key.Binding
	// Launch holds the bindings that open the apps, in the order of apps.All.
	Launch [6]key.Binding
}

func defaultKeys() keys {
	return keys{
		Quit:   key.New("app.quit", "quit", "ctrl+c"),
		Logout: key.New("app.logout", "log out", "q"),
		Leave:  key.New("app.leave", "keys to the desktop", "ctrl+\\"),
		Enter:  key.New("app.enter", "keys to the window", "enter"),
		Launch: [6]key.Binding{
			key.New("app.files", "files", "1"),
			key.New("app.notes", "notes", "2"),
			key.New("app.calc", "calculator", "3"),
			key.New("app.settings", "settings", "4"),
			key.New("app.terminal", "terminal", "5"),
			key.New("app.examples", "examples", "6"),
		},
	}
}

// Registering the bindings lets a key.Map rebind them by ID, for example from
// a config file.
var _ = key.Register(defaultKeys())
