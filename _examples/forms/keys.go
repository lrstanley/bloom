// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import "bloomfx.dev/bloom/key"

// keys are the app's own bindings. Quit is a priority binding on the
// outermost node, so it works while typing. It also works while a dialog is
// open, although a dialog is a modal layer, which other keys don't go past.
type keys struct {
	Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Quit: key.New("app.quit", "quit", "ctrl+c").WithPriority(),
	}
}

// Registering the bindings lets a key.Map rebind them by ID, for example
// from a config file.
var _ = key.Register(defaultKeys())
