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

// TestGauges plays the tour. The gauges move with the clock, so the test waits
// for text to appear rather than comparing whole frames.
func TestGauges(t *testing.T) {
	h := steep.NewHarness(t, newModel(), demo.Options("gauges", 100, 26)...)
	t.Cleanup(func() { anim.SetMotion(anim.Full) })
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }

	h.Wait("/var/lib/docker").Wait("GB/256 GB").Wait("battery")
	h.Caption("Gauges change color at their thresholds")
	beat(4000)
	h.EndCaption()

	// The pointer over a core shows its value.
	h.Locate(reel.Contains("05")).Hover()
	h.Wait("05 ")
	beat(1500)

	h.Key("l").Wait("shared ")
	beat(1500)
	h.Key("b").Wait("lines ·").Wait("━").Wait("┃")
	beat(1500)
	h.Key("b").Wait("segments ·").Wait("■")
	h.Key("c").Wait("gradient ·")
	beat(2000)
	h.Key("b").Wait("blocks ·")
	h.Key("l")
	beat(1500)

	h.Key("m").Key("m").Wait("motion: off")
	h.Caption("Motion off: gauges jump")
	beat(1500)
	h.EndCaption()

	h.Key("q")
	h.WaitFinished()
}
