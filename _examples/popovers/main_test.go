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

func TestPopovers(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("popovers", 76, 18, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	point := func(x, y int) { h.Mouse(vt.MouseMotion, vt.MouseUnknown, x, y) }
	h.Wait("6 of 6 issues")
	beat(600)

	// The filter's popover holds a form. The focus goes into it, and back to the
	// button once it closes.
	h.LeftClick(5, 1).Wait("esc to close")
	point(44, 14)
	beat(700)
	h.Key("down").Wait("3 of 6 issues")
	beat(500)
	h.Key("tab").Type("wr", reel.Delay(120*time.Millisecond)).Wait("1 of 6 issues")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("filter"))
	h.Key("backspace", reel.Repeat(2)).Key("shift+tab").Key("up").Wait("6 of 6 issues")
	h.Key("esc").Wait("closed: escape").WaitNot("esc to close")
	beat(400)

	// The one without an arrow closes once an order is chosen.
	h.LeftClick(15, 1).Wait("(•) newest")
	beat(500)
	h.Key("t").WaitNot("newest")
	h.Wait("#228  Arrow keys")
	beat(700)

	// By title, both the first and the last issue are Tomo's. On the last row, the
	// card opens above the name. The pointer moves into it, and presses its button.
	point(67, 13)
	h.Wait("Contributor")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("card"))
	h.Locate(reel.Contains("View profile")).LeftClick()
	h.Wait("opened the profile of Tomo").WaitNot("Contributor")
	beat(600)

	// On the first row, there's room only below. The card closes a moment after
	// the pointer leaves.
	point(67, 3)
	h.Wait("Contributor")
	beat(900)
	point(30, 16)
	h.Wait("closed: pointer left").WaitNot("Contributor")
	beat(500)

	// The card opens for the focus too, and enter moves into it.
	h.Key("tab").Wait("View profile")
	beat(700)
	h.Key("enter").Key("enter").Wait("opened the profile of").WaitNot("View profile")
	beat(900)

	h.Key("ctrl+c")
	h.WaitFinished()
}
