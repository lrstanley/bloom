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

func TestToggles(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("toggles", 72, 20, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Notify me about").Wait("Minimap")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))

	// Only some items are checked, so the select-all is mixed. Flipping it
	// checks every item that can be changed. Flipping it again unchecks
	// them, which leaves it mixed, because billing stays checked and can't
	// be changed.
	h.Key("space").Wait("all: checked")
	beat(700)
	h.Key("space").Wait("all: mixed")
	beat(700)

	// An item can be changed on its own.
	h.Key("tab")
	beat(300)
	h.Key("space").Wait("deploys: checked")
	beat(600)

	// A click on a label flips its checkbox. One that can't be changed
	// says why.
	h.Locate(reel.Contains("Weekly digest")).LeftClick().Wait("digest: checked")
	beat(600)
	h.Locate(reel.Contains("Billing")).LeftClick().Wait("Only admins can change billing")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("why"))

	// Checking the last unchecked item checks the select-all too.
	h.Locate(reel.Contains("Incidents")).LeftClick().Wait("all: checked")
	beat(700)

	// The knobs of the switches slide after a key or a click.
	h.Locate(reel.Contains("Dry run")).LeftClick().Wait("dry run: checked")
	beat(600)
	h.Key("tab")
	beat(300)
	h.Key("space").Wait("wrap: unchecked")
	beat(600)
	h.Key("tab")
	beat(300)
	h.Key("space").Wait("autosave: checked")
	beat(600)
	h.Locate(reel.Contains("Sync")).LeftClick().Wait("sync: unchecked")
	beat(600)
	h.Locate(reel.Contains("Previews")).LeftClick().Wait("previews: checked")
	beat(600)
	h.Locate(reel.Contains("Telemetry")).LeftClick().Wait("telemetry: checked")
	beat(600)
	h.Locate(reel.Contains("Auto-deploy")).LeftClick().Wait("auto-deploy: unchecked")
	beat(600)
	h.Locate(reel.Contains("Minimap")).LeftClick().Wait("minimap: checked")
	beat(600)
	h.Locate(reel.Contains("Git conflicts")).LeftClick().Wait("conflicts: checked")
	beat(1000)
	// Let the last knob come to rest.
	h.Sleep(300 * time.Millisecond)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("end"))

	h.Key("ctrl+c")
	h.WaitFinished()
}
