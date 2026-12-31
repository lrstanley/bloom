// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import "bloomfx.dev/bloom/key"

// keys are the example's own bindings, which go on the outermost node, so
// they work wherever the pointer is.
type keys struct {
	NextTint, PrevTint, Tour, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		NextTint: key.New("app.next-tint", "tint", "t"),
		PrevTint: key.New("app.prev-tint", "previous tint", "T").WithSecondary(), // implied by t, so short help omits it
		Tour:     key.New("app.tour", "tour", "?"),
		Quit:     key.New("app.quit", "quit", "q", "ctrl+c").WithWeight(1).WithPriority(), // during the tour too
	}
}

// Registering the bindings lets a key.Map rebind them by ID, for example from
// a config file.
var _ = key.Register(defaultKeys())
