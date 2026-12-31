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
	"getsteep.dev/steep/reel/effects"
)

// TestTimers plays the tour. The timers move with the clock, so the test waits for
// text to appear rather than comparing whole frames.
func TestTimers(t *testing.T) {
	h := steep.NewHarness(t, newModel(), demo.Options("timers", 100, 21, effects.Mouse())...)
	t.Cleanup(func() { anim.SetMotion(anim.Full) })
	caption := func(s string) { h.Caption(s, effects.CaptionSide(effects.SideBottom)) }
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }

	h.Wait("○ ready").Wait("space start").Wait("Tokens expire in")
	beat(600)
	h.Key("space").Wait("● running")
	caption("A stopwatch with laps")
	beat(2300)
	h.Key("l").Wait("lap 2")
	beat(1600)
	h.Key("l").Wait("lap 3").Wait("best")
	beat(2100)
	h.Key("l").Wait("lap 4")
	h.EndCaption()
	beat(1000)

	h.Locate(reel.Contains("start")).LeftClick()
	caption("A countdown, in digits, a ring or one row")
	beat(2500)
	h.Key("v").Wait("ring ·")
	beat(2500)
	h.Key("v").Wait("inline ·")
	beat(1500)
	h.Key("v").Wait("digits ·")
	h.EndCaption()

	h.Key("space").Wait("■ paused").Wait("space resume")
	beat(1200)
	h.Key("space")
	beat(1500)
	caption("Tokens change color as they expire, and n renews them")
	h.Wait("expired")
	beat(2500)
	h.Key("n").WaitNot("expired")
	beat(2000)
	h.EndCaption()

	h.Key("m").Key("m").Wait("motion: off")
	h.Key("r").Wait("○ ready")
	h.Key("q")
	h.WaitFinished()
}
