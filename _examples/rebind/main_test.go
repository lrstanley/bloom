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

func TestRebind(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("rebind", 112, 30, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	keys := func(ms int, ks ...string) {
		for _, k := range ks {
			h.Key(k)
			beat(ms)
		}
	}
	shot := func(name string) {
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("● 2 modified").Wait(`"player.next" = ["right", "n"]`)
	shot("start")
	beat(700)

	// Press the key that the binding gets. That's also one that quits the program.
	h.Key("enter").Wait("press a key…")
	beat(600)
	h.Key("ctrl+c").Wait("also quit (app.quit)")
	beat(700)
	h.Key("backspace").Wait("press a key…")
	beat(300)
	h.Key("f5").Wait("enter keep")
	beat(500)
	h.Key("enter").Wait(`"player.favorite" = ["f5"]`)
	beat(600)

	// A key that a sequence starts with has to wait, which is said but not asked about.
	h.Key("a").Wait("press a key…")
	beat(400)
	h.Key("g").Wait("~ g (favorite) waits a moment")
	beat(800)
	h.Key("enter").Wait("~ waits for g g")
	beat(1000)
	h.Key("u").WaitNot("~ waits for g g")
	beat(300)

	// A sequence ends once no other key follows.
	h.Key("a").Wait("press a key…")
	keys(300, "g", "l")
	h.Wait(`["f5", "g l"]`)
	beat(700)

	// What to do about a key that's taken.
	h.Locate(reel.Contains("space")).LeftClick()
	h.Wait("press a key…")
	beat(400)
	keys(300, "n", "enter")
	h.Wait("n is also next song").Wait("● 3 modified") // the last save doesn't show anymore
	shot("asked")
	beat(900)
	h.Key("s").Wait(`"player.play" = ["n"]`).Wait(`"player.next" = ["right", "space"]`)
	beat(800)
	h.Key("u").WaitNot(`"player.play"`)
	beat(500)

	// Find what a key does.
	h.Key("f").Wait("press a key to find…")
	beat(500)
	keys(300, "g", "enter")
	h.Wait(`"g"`).WaitNot("louder")
	beat(900)
	h.Key("esc").Wait("louder")

	// What can't be saved is tried again.
	h.Key("w")
	h.Locate(reel.Contains("↺ n")).LeftClick()
	h.Wait("keys.toml is read-only")
	beat(800)
	keys(200, "w", "ctrl+s")
	h.Wait("✓ saved").WaitNot(`"player.next"`)
	beat(600)

	// The player has the new keys.
	h.Key("tab").Wait("favorite")
	keys(300, "space", "n")
	h.Wait("▶ Naima")
	keys(300, "g", "l")
	h.Wait("♥")
	beat(700)
	h.Key("tab")

	h.WaitNot("✓ saved").Resize(44, 30)
	shot("narrow")
	beat(900)
	h.Key("q")
	h.WaitFinished()
}
