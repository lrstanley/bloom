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
	"getsteep.dev/steep/reel/vt"
	"getsteep.dev/steep/snapshot"
)

func TestCollection(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("collection", 90, 26, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("selection multiple").Wait("archive").Sleep(demo.Hold(900 * time.Millisecond))
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("tree"))

	// The cursor moves with keys, into a branch and out.
	for _, k := range []string{"j", "j", "j", "j", "l", "j", "j"} {
		h.Key(k)
		beat(220)
	}
	h.Wait("flate").Key("h").Key("h").WaitNot("flate")
	beat(400)

	// Mark items: a branch marks everything inside it, and shift with a move
	// marks a range.
	h.Key("space").Wait("5 selected")
	beat(300)
	h.Key("shift+down").Key("shift+down").Wait("10 selected")
	beat(600)

	// A click moves the cursor and marks. The wheel moves the cursor.
	h.Locate(reel.Contains("embed")).LeftClick().Wait("11 selected")
	beat(500)
	h.Locate(reel.Contains("errors")).Wheel(vt.MouseWheelDown)
	beat(500)

	// The filter matches fuzzily, and keeps each match's ancestors. The
	// matches are in the tree before anything is typed, so waiting for one
	// proves nothing. The query is drawn together with its matches, so the
	// waits are for the query.
	h.Key("/").Type("htst", reel.Delay(demo.Hold(140*time.Millisecond))).Wait("/ htst")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("filter"))
	h.Key("ctrl+u").Type("cry", reel.Delay(demo.Hold(140*time.Millisecond))).Wait("/ cry")
	beat(700)

	// Down moves from the filter to the list. There, a branch that matched
	// expands to show all its children.
	h.Key("down").Key("l").Wait("cipher")
	beat(500)
	h.Key("j").Key("j")
	beat(400)

	// Go through the looks, and a density with room between the rows.
	h.Key("v").Wait("look inverted")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("inverted"))
	h.Key("v").Wait("look arrow")
	beat(900)
	h.Key("z").Wait("density comfortable")
	beat(900)
	h.Key("v").Key("z").Wait("look bar").Wait("density compact")

	// In this mode only one item is selected at a time, and enter opens it.
	h.Key("s").Wait("selection single")
	h.Key("enter").Wait("opened crypto/cipher")
	beat(900)

	// The cursor glides between rows, also while a key is held.
	h.Key("g").Wait("glide on")
	beat(500)
	for _, k := range []string{"j", "j", "k", "j", "k", "k"} {
		h.Key(k)
		beat(350)
	}
	for _, k := range []string{"j", "k"} {
		for range 8 {
			h.Key(k)
			beat(33)
		}
		beat(500)
	}

	h.Key("q")
	h.WaitFinished()
}
