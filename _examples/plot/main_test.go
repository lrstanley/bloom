// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/vt"
)

// TestPlot plays the tour. Requests come in on the clock, so the test waits for
// text to appear rather than comparing whole frames.
func TestPlot(t *testing.T) {
	h := steep.NewHarness(t, newModel(), demo.Options("plot", 104, 32, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }

	point := func(x, y int) *steep.Harness { return h.Mouse(vt.MouseMotion, vt.MouseUnknown, x, y) }

	// The pointer finds the values of every service. The plot moves on beneath
	// it.
	h.Wait("requests/s").Wait("braille")
	beat(800)
	point(30, 9).Wait("━━ jobs  ")
	beat(700)
	point(58, 11)
	beat(1500)

	// A click in the legend hides a service, and the scale fits the rest.
	h.Locate(reel.Contains("api")).Hover()
	beat(900)
	h.Locate(reel.Contains("api")).LeftClick().WaitNot("1000 ┤" + strings.Repeat("┈", 40))
	beat(1200)
	h.Locate(reel.Contains("api")).LeftClick()
	beat(500)

	// On a logarithmic scale, the small one can be read too.
	h.Key("y").Wait("100 ┤")
	beat(1300)

	h.Key("y").Wait("1000 ┤")

	// The wheel zooms in at the pointer, and a drag goes back.
	h.Wheel(vt.MouseWheelUp, 58, 9, reel.Repeat(5), reel.Delay(demo.Hold(150*time.Millisecond)))
	beat(500)
	h.LeftDrag(30, 9, 78, 9).Wait("history")
	beat(1200)
	h.Key("0").Wait("live")
	beat(600)

	// Points and bars.
	h.Key("p").Wait("paused")
	point(8, 26).Wait("812")
	beat(1000)
	h.Key("b").Wait("1052")
	beat(1200)
	h.Key("b").Wait("across")
	point(10, 24).Wait("not cached   90")
	beat(1200)
	point(78, 24)
	beat(700)

	// The markers.
	h.Key("v").Wait("octant")
	beat(1300)
	h.Key("v").Wait("sextant")
	beat(1300)
	h.Key("v").Wait("quadrant")
	beat(1300)
	h.Key("v").Wait("half-block")
	beat(1300)
	h.Key("v").Wait("block ·")
	beat(1000)
	h.Key("v").Wait("box ·")
	beat(1300)
	h.Key("v").Wait("ascii ·")
	beat(1000)
	h.Key("v").Wait("braille")

	// The keys go through the bars. What they show goes with the focus.
	h.Key("tab").Key("home").Wait("not cached  240")
	beat(700)
	h.Key("tab").WaitNot("not cached  240")
	beat(700)

	// Then they go through the points, and pick one.
	h.Key("home").Wait("duration  ")
	for range 6 {
		h.Key("right")
		beat(250)
	}
	h.Key("enter").Wait(" bytes in ")
	beat(1200)

	h.Key("q")
	h.WaitFinished()
}
