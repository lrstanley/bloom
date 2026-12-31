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
	"getsteep.dev/steep/snapshot"
)

func TestStyles(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("styles", 108, 33, effects.Mouse())...)
	move := func(x, y int) *steep.Harness { return h.Mouse(vt.MouseMotion, vt.MouseUnknown, x, y) }
	h.Wait("Tones × variants").Sleep(demo.Hold(900 * time.Millisecond))

	// A tint, first dark and then light, restyles every part at once.
	h.Key("p").Wait("Tokyo Night").Sleep(demo.Hold(1200 * time.Millisecond))
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("tokyo-night"))

	// The pointer shows each part's hover state.
	for _, x := range []int{20, 32, 44, 56, 68} {
		move(x, 7).Sleep(demo.Hold(250 * time.Millisecond))
	}
	move(100, 30).Sleep(demo.Hold(300 * time.Millisecond))

	// On the raised layer, as in a dialog, every style is computed for
	// that layer.
	h.Key("l").Wait("surface").Sleep(demo.Hold(700 * time.Millisecond))
	h.Key("l").Wait("raised").Sleep(demo.Hold(1000 * time.Millisecond))

	// With fewer colors, shades give way to lines, then colors give way to
	// text attributes.
	h.Key("d").Wait("256").Sleep(demo.Hold(900 * time.Millisecond))
	h.Key("d").Wait("depth 16").Sleep(demo.Hold(1200 * time.Millisecond))
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("16"))
	h.Key("d").Wait("none").Sleep(demo.Hold(1200 * time.Millisecond))
	h.Key("d").Wait("truecolor").Sleep(demo.Hold(500 * time.Millisecond))

	h.Key("p").Wait("Catppuccin Latte").Sleep(demo.Hold(1200 * time.Millisecond))
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("latte"))
	h.Key("t").Wait("States of secondary").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("t").Wait("States of info").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("t").Wait("States of success").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("p").Wait("Gruvbox Dark").Sleep(demo.Hold(1200 * time.Millisecond))

	h.Key("q")
	h.WaitFinished()
}
