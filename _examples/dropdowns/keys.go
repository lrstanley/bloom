// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import "bloomfx.dev/bloom/key"

// keys are the app's own bindings. Quit goes on the outermost node, and
// Settings is the settings button's own key, so both work wherever the focus
// is.
//
// The dialog is a modal layer, which stops keys from going further. Quit is
// a priority binding, so it still works while the dialog is open.
type keys struct {
	Quit, Settings key.Binding
}

func defaultKeys() keys {
	return keys{
		Quit:     key.New("app.quit", "quit", "q", "ctrl+c").WithPriority(),
		Settings: key.New("app.settings", "settings", "s"),
	}
}

// Registering the bindings lets a key.Map rebind them by ID, for example
// from a config file.
var _ = key.Register(defaultKeys())
