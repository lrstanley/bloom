// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"regexp"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/vt"
	"getsteep.dev/steep/snapshot"
)

func TestNumbers(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("numbers", 72, 24, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := reel.Delay(demo.Hold(140 * time.Millisecond))
	// The track's knob is one of the characters that spinners are made of.
	spinners := snapshot.WithSpinners(true)
	h.Wait("1,250").Wait("f1 help")
	beat(700)

	// Keys step the timeout, and typing replaces it. What's typed can be past
	// the largest until the edit ends.
	h.Key("up").Wait("1,300")
	beat(300)
	h.Key("shift+up").Wait("1,800")
	beat(400)
	h.Type("45000", typed).Wait("45000").Wait("timeout: 30000")
	beat(400)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("typing"), spinners)
	h.Key("enter").Wait("30,000")
	beat(500)

	// Holding a button keeps stepping. How far depends on the timing, so the
	// timeout is then typed.
	less := h.Locate(reel.Contains("−"))
	h.Mouse(vt.MousePress, vt.MouseLeft, less.X, less.Y)
	h.WaitFor(reel.Matches(regexp.MustCompile(`timeout: 29[0-6]\d\d`)))
	h.Mouse(vt.MouseRelease, vt.MouseLeft, less.X, less.Y)
	beat(400)
	h.Type("2500", typed).Key("enter").Wait("2,500")
	beat(500)

	// A click steps once.
	h.Locate(reel.Contains("▼")).LeftClick()
	h.Wait("scale: 0.7 ")
	beat(400)

	// The wheel steps the focused number.
	h.Key("tab").Type("7", typed).Wait("retries: 7")
	h.Key("enter")
	h.Locate(reel.Contains("7  ↕")).Wheel(vt.MouseWheelUp)
	h.Wait("retries: 8")
	beat(500)

	// In the settings list, left and right step and up and down move.
	h.Key("tab").Key("right").Wait("tab width: 5")
	beat(300)
	h.Key("down").Key("left").Wait("margin: 79")
	beat(300)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("settings"), spinners)

	h.Key("tab").Key("shift+right").Wait("opacity: 0.95")
	beat(300)
	h.Key("right").Wait("opacity: 1 ")
	beat(500)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("track"), spinners)

	// F1 lists every key.
	h.Key("f1").Wait("previous setting")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("help"), spinners)
	h.Key("esc").WaitNot("previous setting")
	beat(400)

	h.Key("ctrl+c")
	h.WaitFinished()
}
