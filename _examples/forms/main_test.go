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
	"getsteep.dev/steep/snapshot"
)

func TestForms(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("forms", 100, 26)...)
	h.Wait("Profile").Wait("focus: name").Sleep(demo.Hold(500 * time.Millisecond))

	h.Type("Ada Lovelace", reel.Delay(40*time.Millisecond)).Wait("Ada Lovelace").Sleep(demo.Hold(300 * time.Millisecond))
	h.Key("tab").Type("ada@example.com", reel.Delay(40*time.Millisecond)).Wait("ada@example.com")
	if c := h.CursorPosition(); c.X == 0 {
		t.Fatalf("the cursor is not in the email input: %v", c)
	}

	// The language menu is anchored below its input, and enter picks
	// from it.
	h.Key("tab").Type("l").Wait("Haskell").Wait("Gleam").Sleep(demo.Hold(500 * time.Millisecond))
	h.Type("e").Wait("Gleam").WaitNot("Haskell").Sleep(demo.Hold(400 * time.Millisecond))
	h.Key("enter").WaitNot("start typing").Sleep(demo.Hold(300 * time.Millisecond))

	// The first save asks only once, then goes through.
	h.Key("tab").Key("tab").Wait("focus: profile").Key("enter").Wait("Save profile?").Wait("in the form: false")
	h.Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("tab").Wait("focus: confirm/cancel").Key("tab").Wait("focus: confirm/action").Key("enter")
	h.Wait("Profile saved").Wait("focus: profile").Sleep(demo.Hold(800 * time.Millisecond))
	h.WaitNot("Profile saved") // the toast hides itself, which keeps the snapshot below steady

	// The second save asks again, in a dialog on top.
	h.Key("enter").Wait("Save profile?").Sleep(demo.Hold(800 * time.Millisecond))
	h.Key("enter").Wait("Overwrite the saved profile?").Wait("dialogs open: 2").Sleep(1 * time.Second)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("stacked"))

	// Esc closes the top dialog, and a click outside closes the next one.
	h.Key("esc").WaitNot("Overwrite the saved profile?").Wait("focus: confirm/action").Sleep(demo.Hold(1 * time.Second))
	h.LeftClick(1, 1).WaitNot("Save profile?").Wait("focus: profile").Sleep(demo.Hold(600 * time.Millisecond))

	h.Key("ctrl+c")
	h.WaitFinished()
}
