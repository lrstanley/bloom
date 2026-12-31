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

func TestButtons(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("buttons", 80, 22, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("hold to confirm").Wait("Hold to delete")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))

	// Tab moves the focus along the buttons, and enter presses.
	for range 3 {
		h.Key("tab")
		beat(250)
	}
	h.Key("enter").Wait("ghost pressed")
	beat(500)

	// A click presses a button, and so does the button's own key, wherever
	// the focus is.
	h.Locate(reel.Contains("Run")).LeftClick().Wait("Run pressed")
	beat(500)
	h.Key("ctrl+s").Wait("Save pressed")
	beat(500)
	h.Key("o").Wait("Open pressed")
	beat(600)

	// Deploy shows as loading, with a spinner in place of its glyph, until
	// the deploy is done.
	h.Locate(reel.Contains("Deploy")).LeftClick().Wait("deploying…")
	beat(300)
	h.AssertSnapshot(snapshot.WithSuffix("loading"), demo.Spinning())
	h.Wait("deployed", steep.WithTimeout(5*time.Second))
	beat(500)

	// Promote can't run, and a click on it says why.
	h.Locate(reel.Contains("Promote")).LeftClick().Wait("Needs a green build on main")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("blocked"))

	// Delete is held to confirm. Letting go too soon presses nothing.
	at := h.Locate(reel.Contains("Hold to delete")).Offset(2, 0)
	h.Mouse(vt.MousePress, vt.MouseLeft, at.X, at.Y)
	beat(500)
	h.Mouse(vt.MouseRelease, vt.MouseLeft, at.X, at.Y)
	beat(600)
	h.Mouse(vt.MousePress, vt.MouseLeft, at.X, at.Y)
	h.Wait("Hold to delete pressed", steep.WithTimeout(5*time.Second))
	h.Mouse(vt.MouseRelease, vt.MouseLeft, at.X, at.Y)
	beat(1000)

	h.Key("ctrl+c")
	h.WaitFinished()
}
