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

func TestSecret(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("secret", 72, 20, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := reel.Delay(demo.Hold(110 * time.Millisecond))
	h.Wait("○ show").Wait("f1 help")
	beat(700)

	// There's a dot for each character while it's typed.
	h.Type("hunter2", typed).Wait("│ ●●●●●●● ").Wait("weak").Wait("password changed")
	beat(400)
	h.Key("enter").Wait("too easy to guess")
	beat(700)
	h.Key("ctrl+w").Type("Tr0ub4dor&3xk", typed).Wait("▰▰▰▰▱ strong").WaitNot("too easy")
	beat(500)

	// A click reveals it. It's hidden once it's submitted, or after a while.
	h.Locate(reel.Contains("○ show")).LeftClick().Wait("Tr0ub4dor&3xk").Wait("◉ hide")
	beat(1200)
	h.Key("enter").Wait("password submitted").WaitNot("Tr0ub4dor")
	beat(600)

	// The token refuses typing, and takes a paste without the spaces around it.
	// The password doesn't tell its length any more once the focus has left it.
	h.Key("tab").Wait("│ ●●●●●●●●●●●● ").Wait("paste").Type("tok", typed).Wait("paste only")
	beat(700)
	h.Paste(" tok_8f2c61d09b7e\n").Wait("✓ pasted").Wait("token changed")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("pasted"), snapshot.WithSpinners(true))
	h.Key("alt+c").Wait("✓ copied").WaitNot("tok_8f2c")
	beat(700)

	h.Key("tab").Wait("(hidden)").Key("ctrl+r").Wait("correct horse battery staple")
	beat(900)
	h.Key("ctrl+r").WaitNot("correct horse").Wait("(hidden)")
	beat(700)

	// Typing over a saved value that wasn't revealed replaces it.
	h.Key("shift+tab").Key("tab").Type("new one", typed).
		WaitNot("(hidden)").Wait("Passphrase  ●●●●●●● ")
	beat(500)
	h.WaitNot("✓ copied") // it goes away after a moment
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("typing"), snapshot.WithSpinners(true))
	h.Key("shift+tab").Wait("(hidden)")
	beat(700)

	// The bar at the bottom shows only some of the keys. F1 lists all of them.
	h.Key("f1").Wait("select all")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("help"), snapshot.WithSpinners(true))
	// A paste goes to its filter, and not to the token behind it.
	h.Paste("quit").WaitNot("select all")
	beat(600)
	h.Key("esc").Wait("select all").Key("esc").WaitNot("select all").Wait("passphrase changed")
	beat(400)

	h.Key("ctrl+c")
	h.WaitFinished()
}
