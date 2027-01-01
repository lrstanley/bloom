// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import "bloomfx.dev/bloom/key"

// keys are the example's own bindings, which go on the outermost node. They
// work wherever the focus is, except while the dialog is open, because it is
// modal.
type keys struct {
	Restart, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Restart: key.New("app.restart", "restart", "enter").WithWeight(1),
		Quit:    key.New("app.quit", "quit", "q", "ctrl+c").WithWeight(2),
	}
}

// Registering the bindings lets a key.Map rebind them by ID, for example from
// a config file.
var _ = key.Register(defaultKeys())
