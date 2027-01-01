// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strconv"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
)

func TestTour(t *testing.T) {
	h := steep.NewHarness(t, newModel(), demo.Options("dashboard", 120, 30)...)
	demo.ResizeInBand(t, h)

	h.Wait("fleet").Sleep(demo.Hold(600 * time.Millisecond))
	h.Key("down").Sleep(demo.Hold(150 * time.Millisecond)).Key("down").Sleep(demo.Hold(150 * time.Millisecond)).Key("down")
	h.Wait("cache").Sleep(400 * time.Millisecond)

	// A click selects a service. The header is on row 0 and the sidebar's
	// border on row 1, with its title under it, so the sixth service, ingest, is
	// on row 8.
	h.LeftClick(4, 8).Wait("◆ fleet  ·  10 services  ·  ingest").Sleep(demo.Hold(400 * time.Millisecond))

	// The dialog slides up over a dimmed, desaturated backdrop. It starts on
	// cancel.
	h.Key("enter").Wait("Restart ingest?").Sleep(demo.Hold(900 * time.Millisecond))
	h.Key("right").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("enter").WaitNot("Restart ingest?").Wait("restarting ingest").Sleep(demo.Hold(500 * time.Millisecond))

	// Show a toast with each effect.
	for i, name := range []string{"fade", "slide", "wipe", "dissolve", "typewriter", "scramble"} {
		h.Key(strconv.Itoa(i + 1)).Wait("✓ " + name).Sleep(demo.Hold(900 * time.Millisecond))
	}

	// The sidebar springs to a rail and back.
	h.Key("ctrl+b").WaitNot("SERVICES").Sleep(demo.Hold(700 * time.Millisecond))
	h.Key("ctrl+b").Wait("SERVICES").Sleep(demo.Hold(700 * time.Millisecond))

	// A narrower terminal collapses the log panel first, and then folds the
	// sidebar. The status bar stays one row, and drops key hints before the
	// timing.
	h.Resize(84, 30).Wait("of 120fps").Sleep(demo.Hold(700 * time.Millisecond))
	h.Resize(60, 30).WaitNot("SERVICES").Wait("of 120fps").Sleep(demo.Hold(700 * time.Millisecond))
	h.Resize(120, 30).Wait("SERVICES").Sleep(demo.Hold(900 * time.Millisecond))

	h.Key("q")
	h.WaitFinished()
}
