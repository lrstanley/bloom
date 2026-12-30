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
	"getsteep.dev/steep/snapshot"
)

func TestColors(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("colors", 72, 25, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := reel.Delay(demo.Hold(110 * time.Millisecond))
	click := func(label string) { h.Locate(reel.Contains(label)).LeftClick() }
	snap := func(name string) {
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("ansi 204").Wait("#7aa2f7")
	beat(900)
	snap("square")

	// Drag through the square, and then along the hues.
	h.LeftDrag(19, 3, 27, 6, typed).WaitNot("#ff6f91")
	beat(600)
	h.LeftDrag(31, 12, 20, 12, typed)
	beat(700)
	snap("dragged")
	h.Key("shift+left").Key("shift+left")
	beat(700)

	// Type a color. Everything else follows.
	h.LeftClick(42, 3).Paste("#ffc29b")
	h.Wait("255 194 155")
	beat(800)
	h.Key("enter").Wait("Picked #ffc29b")
	beat(700)

	click("Sliders")
	h.Wait("r ▌")
	beat(700)
	h.LeftDrag(22, 5, 10, 5, typed)
	beat(700)
	snap("sliders")
	click("Grid")
	h.Wait(strings.Repeat("██ ", 10))
	beat(700)
	h.LeftClick(16, 6).Wait("Picked #3be33b")
	beat(900)
	snap("grid")
	click("Square")
	h.Wait("▀▀▀")
	beat(600)

	// A click on the sample of a field opens a picker. Esc goes back.
	h.LeftClick(26, 19).Wait("esc cancel")
	beat(900)
	snap("open")
	h.LeftDrag(21, 5, 30, 8, typed)
	beat(500)
	h.Key("esc").WaitNot("esc cancel").Wait("Border is #7aa2f7")
	beat(700)
	h.LeftClick(57, 19).Wait("take the swatch")
	beat(700)
	snap("open-grid")
	h.Key("right").Key("right").Key("down").Key("down")
	beat(500)
	h.Key("enter").WaitNot("take the swatch").Wait("Text is #")
	beat(1200)
	snap("picked")

	h.Key("ctrl+c")
	h.WaitFinished()
}
