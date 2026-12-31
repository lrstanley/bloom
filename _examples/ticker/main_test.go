// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
)

func TestTicker(t *testing.T) {
	t.Parallel()

	m := newModel()
	h := steep.NewHarness(t, m, demo.Options("ticker", 56, 14)...)

	// Long names are cut off. The selected one waits a moment, then scrolls.
	h.Wait("markets").Wait("Globex International Holdings G…").Wait("Stark Industries Advanced Resea…")
	h.Wait("ACME Corp").Sleep(demo.Hold(500 * time.Millisecond))

	// Moving the selection starts over with the next name. It is cut off at
	// first, then scrolls until its end is in view.
	h.Key("down").Sleep(demo.Hold(300 * time.Millisecond))
	h.Wait("Holdings Group")
	h.Key("down").Key("down").Wait("Umbrella Pharmaceuticals and Bi…").Wait("Biotechnology")

	// The banner slides in, holds, and slides out again.
	h.Key("b").Wait("Alert 1").Sleep(demo.Hold(400 * time.Millisecond))
	h.WaitNot("Alert 1")

	// While paused, nothing moves, so the screen is the same every time.
	h.Key("space").Wait("NEWS  Central bank holds").Wait("Umbrella Pharmaceuticals and Bi…").Sleep(300 * time.Millisecond)
	h.WaitSettle().AssertSnapshot()

	// A click on a row selects it, even while paused.
	h.LeftClick(10, 5).Sleep(demo.Hold(200 * time.Millisecond))
	h.Key("space").Sleep(demo.Hold(400 * time.Millisecond))

	h.Key("q")
	h.WaitFinished()
	if got := m.selected; got != 2 {
		t.Fatalf("selected = %d after clicking the third row, want 2", got)
	}
}
