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

// TestSparklines plays the tour. The sparklines move with the clock, so the test waits
// for text to appear rather than comparing whole frames.
func TestSparklines(t *testing.T) {
	h := steep.NewHarness(t, newModel(), demo.Options("sparklines", 90, 29)...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }

	h.Wait("thresholds").Wait("▲ ").Wait("Errors went").Wait("braille · from zero")
	beat(3000)
	h.Key("s").Wait("from the lowest value")
	beat(2500)
	h.Key("s").Wait("from zero")
	h.Key("v").Wait("octant")
	h.Key("v").Wait("sextant")
	h.Key("v").Wait("quadrant")
	beat(2000)
	h.Key("v").Wait("half-block")
	h.Key("v").Wait("block ·")
	h.Key("v").Wait("box ·")
	beat(1000)
	h.Key("v").Wait("ascii ·")
	beat(1000)
	h.Key("v").Wait("braille")
	h.Key("down").Key("down")
	beat(1000)

	// In little room, the labels make way.
	h.Resize(34, 29).WaitNot("▼ ")
	beat(1500)
	h.Resize(90, 29).Wait("▼ ")
	h.Key("p")
	beat(800)
	h.Key("q")
	h.WaitFinished()
}
