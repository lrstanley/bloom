// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/vt"
)

// TestMonitor plays the tour. The graphs move with the clock, so the test waits for
// text to appear rather than comparing whole frames.
func TestMonitor(t *testing.T) {
	h := steep.NewHarness(t, newModel(), demo.Options("monitor", 104, 32, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }

	h.Wait("net eth0").Wait("by height")
	beat(3000)

	// The pointer finds what's received and sent at the same time, and fades the one
	// that it isn't on.
	h.Mouse(vt.MouseMotion, vt.MouseUnknown, 40, 8).Wait("rx  ").Wait("tx  ")
	beat(1800)
	h.Mouse(vt.MouseMotion, vt.MouseUnknown, 46, 13)
	beat(1800)
	h.Mouse(vt.MouseMotion, vt.MouseUnknown, 20, 26).Wait("cpu  ")
	beat(1500)

	// What's sent gets a scale of its own, and so more room.
	h.Mouse(vt.MouseMotion, vt.MouseUnknown, 70, 13)
	h.Key("s").Wait("eth0─own scales").Wait("20 MB/s")
	beat(2000)
	h.Mouse(vt.MouseMotion, vt.MouseUnknown, 64, 5)
	beat(1800)
	h.Mouse(vt.MouseMotion, vt.MouseUnknown, 20, 26).Wait("cpu  ")
	beat(1200)
	h.Key("s").Wait("eth0─one scale")

	h.Key("c").Wait("faint to full")
	beat(1500)
	h.Key("c").Wait("solid")
	beat(1500)
	h.Key("c").Wait("by height")

	h.Key("v").Wait("octant")
	h.Key("v").Wait("sextant")
	h.Key("v").Wait("quadrant")
	beat(1500)
	h.Key("v").Wait("half-block")
	beat(1500)
	h.Key("v").Wait("block ·")
	h.Key("v").Wait("box ·")
	beat(1500)
	h.Key("v").Wait("ascii ·")
	beat(1500)
	h.Key("v").Wait("braille")

	// The keys move the crosshair in the graph that has focus.
	h.Key("p").Key("tab").Key("end").Wait("cpu  ")
	for range 5 {
		h.Key("left")
		beat(250)
	}
	h.Key("q")
	h.WaitFinished()
}
