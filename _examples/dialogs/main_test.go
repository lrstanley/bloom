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

func TestDialogs(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("dialogs", 76, 20, effects.Mouse())...)
	pause := func(d time.Duration) { h.Sleep(demo.Hold(d)) }
	h.Wait("payments-prod").Sleep(demo.Hold(600 * time.Millisecond))

	// The prompt doesn't take a name with a space.
	h.Key("r").Wait("Rename service")
	pause(500 * time.Millisecond)
	h.Type(" eu", reel.Delay(60*time.Millisecond)).Key("enter").Wait("no spaces")
	pause(700 * time.Millisecond)
	h.Key("backspace").Key("backspace").Key("backspace").Type("-eu", reel.Delay(60*time.Millisecond))
	h.Key("enter").Wait("renamed").WaitNot("Rename service")
	pause(600 * time.Millisecond)

	// The news scrolls. A click outside closes it.
	h.Key("w").Wait("Deploys start twice")
	pause(500 * time.Millisecond)
	h.Key("pgdown").WaitNot("Deploys start twice")
	pause(400 * time.Millisecond)
	h.Key("pgdown").Key("pgdown").Key("pgdown").Key("pgdown").Wait("errors go up")
	pause(500 * time.Millisecond)
	h.LeftClick(2, 1).WaitNot("What's new in")
	pause(400 * time.Millisecond)

	// Enter on the button that has the focus first changes nothing.
	h.Key("d").Wait("Discard changes?")
	pause(600 * time.Millisecond)
	h.Key("enter").WaitNot("Discard changes?").Wait("3 not saved")
	h.Key("d").Wait("Discard changes?").Sleep(demo.Hold(400 * time.Millisecond))
	h.Locate(reel.Contains("Discard  y")).LeftClick()
	h.Wait("0 not saved").WaitNot("Discard changes?")
	pause(600 * time.Millisecond)

	// Quitting asks again, in a dialog over the first. Esc goes back to it.
	h.Key("q").Wait("Save before you quit?")
	pause(500 * time.Millisecond)
	h.Key("y").Wait("Overwrite newer changes?")
	pause(800 * time.Millisecond)
	h.Key("esc").WaitNot("Overwrite newer changes?").Wait("Save before you quit?")
	pause(400 * time.Millisecond)
	h.Key("esc").WaitNot("Save before you quit?")

	// Deleting works only once the name is typed. The dialog waits for it.
	h.Key("x").Wait("Delete service?").Sleep(demo.Hold(400 * time.Millisecond))
	h.Type("payments-prod", reel.Delay(50*time.Millisecond)).Wait("  payments-prod   ").Wait("doesn't match yet")
	h.Sleep(400 * time.Millisecond) // until it has stopped moving
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("typed"))
	h.Type("-eu", reel.Delay(50*time.Millisecond)).WaitNot("doesn't match yet")
	pause(400 * time.Millisecond)
	h.Key("enter").Key("esc").Wait("deleted").WaitNot("Delete service?") // esc does nothing until it's done
	pause(800 * time.Millisecond)

	h.Key("ctrl+c")
	h.WaitFinished()
}
