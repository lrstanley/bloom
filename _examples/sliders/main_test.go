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
	"getsteep.dev/steep/reel/vt"
	"getsteep.dev/steep/snapshot"
)

func TestSliders(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("sliders", 84, 22, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	// The thumbs are one of the characters that spinners are made of.
	spinners := snapshot.WithSpinners(true)
	// drag moves the pointer along row y from x to to, with the button held.
	drag := func(x, to, y int) {
		h.Mouse(vt.MousePress, vt.MouseLeft, x, y)
		for x != to {
			x += max(min(to-x, 1), -1)
			h.Mouse(vt.MouseMotion, vt.MouseLeft, x, y)
			beat(35)
		}
	}
	h.Wait("a mixer").Wait("40%")
	beat(900)

	// The arrows step, and pgup takes a big step.
	h.Key("right").Wait("volume: 41")
	h.Key("right").Wait("volume: 42")
	beat(300)
	h.Key("pgup").Wait("volume: 52")
	beat(500)

	// A click on a tick goes right to its value.
	h.Locate(reel.Contains("75%")).LeftClick().Wait("volume: 75")
	beat(700)

	// Tab goes to the start of the range, then to its end.
	h.Key("tab").Key("right").Wait("ports: 8210–8700")
	beat(300)
	h.Key("pgup").Wait("ports: 8310–8700")
	beat(400)
	h.Key("tab").Key("end").Wait("ports: 8310–9000")
	beat(700)

	// A drag takes the thumb along, with its value over it.
	bar := h.Locate(reel.Contains("Quality"))
	drag(bar.X+12, bar.X+30, bar.Y)
	h.Wait(" 47% ")
	beat(600)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("bubble"), spinners) // the glides are over
	h.Mouse(vt.MouseRelease, vt.MouseLeft, bar.X+30, bar.Y)
	beat(400)

	heat := h.Locate(reel.Contains("Heat"))
	drag(heat.X+38, heat.X+52, heat.Y)
	h.Mouse(vt.MouseRelease, vt.MouseLeft, heat.X+52, heat.Y)
	h.Wait("heat: 29")
	beat(600)

	// In the mixer, up and down move a fader, and left and right move between
	// the channels.
	h.Key("tab").Key("pgdown").Wait("L: 70")
	beat(300)
	h.Key("right").Key("pgup").Wait("R: 65")
	beat(300)
	h.Key("right").Key("home").Wait("S: 0")
	beat(300)
	h.Key("right").Key("down").Wait("M: 94")
	beat(800)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("end"), spinners)

	h.Key("ctrl+c")
	h.WaitFinished()
}
