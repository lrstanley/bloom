// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/vt"
	"getsteep.dev/steep/snapshot"
)

func TestFeedback(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("feedback", 100, 22, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("One mark, wherever it shows").Wait("⊘ delete")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("marks"))

	// Move down the menu to delete, where enter says why it can't run.
	for range 3 {
		h.Key("j")
		beat(250)
	}
	h.Key("enter").Wait("can't delete: Your token needs delete on secret/app/db")
	beat(1200)

	// Rotate hasn't been checked. Trying it works, and its "?" goes away.
	h.Key("r").Wait("rotated: the server allowed it").WaitNot("r?")
	beat(1200)

	// The delete button is on row 13. A click on it deletes nothing, and its
	// tooltip says why at once.
	h.LeftClick(13, 13).Wait("Your token needs delete on secret/app/db")
	beat(1400)
	h.Mouse(vt.MouseMotion, vt.MouseUnknown, 60, 15)
	beat(600)

	// Read-only mode blocks every write, whatever the server allows.
	h.Key("o").Wait("read-only mode on").Wait("◇ edit")
	beat(1200)
	h.Key("e").Wait("can't edit: Read-only mode is on")
	beat(1200)

	// The marks are the same however the keys are drawn.
	h.Key("v").Wait("keys chips")
	beat(1200)
	h.Key("v").Wait("keys brackets").Wait("[c]")
	beat(1200)
	h.WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("read-only"))

	h.Key("ctrl+c")
	h.WaitFinished()
}
