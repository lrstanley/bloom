// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import "bloomfx.dev/bloom/key"

// keys are the example's own bindings, which go on the outermost node, and on
// the dialog, which keeps keys from what's beneath it.
type keys struct {
	Scene, Backdrop, Burst, Full, Dialog, Close, Pause, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Scene:    key.New("app.scene", "scene", "tab"),
		Backdrop: key.New("app.backdrop", "backdrop", "b"),
		Burst:    key.New("app.burst", "burst", "s"),
		Full:     key.New("app.full", "full screen", "f"),
		Dialog:   key.New("app.dialog", "dialog", "d"),
		Close:    key.New("app.close", "close", "d", "esc"),
		Pause:    key.New("app.pause", "pause", "space"),
		Quit:     key.New("app.quit", "quit", "q", "ctrl+c").WithWeight(1),
	}
}

// Registering the bindings lets a key.Map rebind them by ID, for example from
// a config file.
var _ = key.Register(defaultKeys())
