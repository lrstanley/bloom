// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

func TestPIN(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("pin", 64, 19, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := reel.Delay(demo.Hold(140 * time.Millisecond))
	h.Wait("try 482917").Wait("f1 help")
	beat(700)

	// The server turns away the first passcode. The cells shake and clear, and
	// the error stays until the next one is started.
	h.Type("482", typed).Wait("│4│ │8│ │2│ │ │")
	beat(300)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("typing"))
	h.Type("911", typed).Wait("checking the passcode").Wait("that code is wrong or has expired")
	h.Wait("│ │ │ │ │ │ │ │ │ │ │ │")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("rejected"))

	// A pasted passcode fills every cell, without the text around it.
	h.Paste("Your code is 482-917.").Wait("│4│ │8│ │2│ │9│ │1│ │7│").
		WaitNot("that code is wrong").Wait("passcode accepted")
	beat(600)

	// The recovery code takes letters too. A click goes back to a cell, and
	// typing replaces what's in it.
	h.Type("A7K2", typed).Wait("A   7   K   2")
	beat(300)
	h.Locate(reel.Contains("7   K")).LeftClick()
	beat(300)
	h.Type("9", typed).Wait("A   9   K   2")
	h.Key("end").Type("QX", typed).Wait("recovery code accepted")
	beat(500)

	// The new PIN is hidden, and turned away if it's too easy.
	h.Type("111111", typed).Wait("too easy to guess").Wait("·   ·   ·  –  ·   ·   ·")
	beat(600)
	h.Type("4829", typed).Wait("•   •   •  –  •   ·   ·").WaitNot("too easy")
	beat(400)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("masked"))
	h.Type("17", typed).Wait("PIN accepted")
	beat(800)

	h.Key("ctrl+c")
	h.WaitFinished()
}
