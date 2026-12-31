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

func TestMenubar(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("menubar", 64, 18, effects.Mouse())...)
	demo.ResizeInBand(t, h)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Watering").Wait("23 words")
	beat(700)

	// An edit gives the Edit menu something to undo. Alt+e opens it from the
	// text, and u picks the item.
	h.Type("..").Wait("hose...").Wait("notes.md •")
	beat(500)
	h.Key("alt+e").Wait("nothing undone")
	beat(800)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("edit"))
	h.Key("u").WaitNot("hose...").WaitNot("notes.md •")
	beat(700)

	// F10 goes to the bar, and the arrows from there to an item of a submenu.
	h.Key("f10")
	beat(400)
	for range 2 {
		h.Key("right")
		beat(300)
	}
	h.Key("down").Wait("Line numbers")
	beat(500)
	h.Key("m").Wait("Reverse video")
	beat(600)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("submenu"))
	h.Key("r").WaitNot("Line numbers")
	beat(700)

	// The shortcuts beside the items work while no menu is open.
	h.Type("!").Wait("notes.md •")
	beat(400)
	h.Key("ctrl+s").WaitNot("notes.md •")
	beat(500)
	h.Key("ctrl+l").Wait("1 Watering")
	beat(700)

	// With one menu open, moving onto another title switches to that.
	h.Locate(reel.Contains("File")).LeftClick().Wait("Save")
	beat(500)
	h.Locate(reel.Contains("Edit")).Hover()
	h.Wait("Undo")
	beat(300)
	h.Locate(reel.Contains("View")).Hover()
	h.Wait("Theme")
	beat(300)
	h.Locate(reel.Contains("Theme")).LeftClick().Wait("Catppuccin Latte")
	beat(500)
	h.Locate(reel.Contains("Catppuccin Latte")).LeftClick().WaitNot("Theme")
	beat(700)

	// Titles that don't fit are in the menu of the ».
	h.Resize(18, 18).Wait("»")
	h.Locate(reel.Contains("»")).LeftClick().Wait("Help")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("folded"))
	h.Key("esc").WaitNot("Help")
	h.Resize(64, 18).Wait("Help")
	beat(900)

	h.Key("ctrl+c")
	h.WaitFinished()
}
