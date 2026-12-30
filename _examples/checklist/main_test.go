// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/bloom/anim"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
)

// TestChecklist plays the tour. The pipelines run on the clock, so the test
// waits for text to appear rather than comparing whole frames.
func TestChecklist(t *testing.T) {
	h := steep.NewHarness(t, newModel(), demo.Options("checklist", 100, 26)...)
	t.Cleanup(func() { anim.SetMotion(anim.Full) })
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }

	// The install step writes a progress meter, which starts its line over
	// as it goes.
	h.Wait("go: downloading modules")
	// A finished step's row has its result.
	h.Wait("Checkout 0e62bb8")
	// The tests print as they run. The release fails to compile, which stops
	// it and skips its remaining steps.
	h.Wait("=== RUN   TestLayerOrder")
	h.Wait("undefined: Anchor").Wait("⊘ Publish")
	h.Caption("A failure stops the run: the rest is skipped")
	h.Wait("TestFocusRing/wraps")
	h.EndCaption()
	// The row of a step with sub-steps counts those that are done.
	h.Wait("Run tests 1 of 3 done")
	// One test warns, which doesn't stop CI. The run finishes as warned, and
	// its tests stay open to show which one warned.
	h.Wait("─ warned ─").Wait("TestSixel needs")
	h.Caption("A warning doesn't stop the run")
	beat(1500)
	h.EndCaption()

	// A click on the tests folds them away, and another click shows
	// them again.
	h.Locate(reel.Contains("Run tests")).LeftClick().WaitNot("bloom/focus")
	beat(800)
	h.Locate(reel.Contains("Run tests")).LeftClick().Wait("bloom/focus")
	beat(800)

	// A click on the focus tests shows what they printed, scrolled to the
	// end. Page up and down scroll it.
	h.Locate(reel.Contains("bloom/focus")).LeftClick().Wait("TestFocusRing/restore")
	beat(1000)
	h.Key("pgup").Wait("TestFocusRing/click").WaitNot("TestFocusRing/restore")
	beat(1000)
	h.Key("pgdown").Wait("TestFocusRing/restore")
	beat(800)
	// Enter, on the release's failed compile, hides what it printed.
	h.Key("tab").Key("down").Key("enter").WaitNot("undefined: Anchor")
	beat(800)

	// Switch to the tree look, then plain, then back to boxed.
	h.Key("v").Wait("look: tree").Wait("├ ✓ bloom/layer")
	beat(1200)
	h.Key("v").Wait("look: plain")
	beat(1000)
	h.Key("v").Wait("look: boxed")

	// With motion off, the spinners are still, but the times still count up.
	h.Key("m").Key("m").Wait("motion: off")
	h.Key("r").Wait("○ Publish")
	h.Caption("Motion off: spinners stand still")
	h.Wait("Install dependencies")
	beat(1500)
	h.EndCaption()

	h.Key("q")
	h.WaitFinished()
}
