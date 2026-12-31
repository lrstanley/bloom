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
	"getsteep.dev/steep/snapshot"
)

func TestGlyphs(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("glyphs", 112, 30, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("BOX DRAWINGS LIGHT HORIZONTAL").Wait("Icons")
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("start"))

	// The arrows move over the glyphs, and ] goes from block to block.
	h.Key("right").Key("right")
	beat(300)
	h.Key("down").Wait("U+251A")
	beat(500)
	h.Key("]").Wait("UPPER HALF BLOCK")
	beat(400)
	h.Key("]").Key("]").Wait("LEFTWARDS ARROW")
	beat(700)

	// A search dims what doesn't match, and the arrows go from match to match.
	h.Key("/")
	beat(300)
	h.Type("double arrow").Wait("/ double arrow").Wait("45 of 2815").WaitSettle()
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("search"))
	h.Key("enter").Key("right").Key("right").Key("right").Key("right").Key("right").Wait("RIGHTWARDS DOUBLE ARROW")
	beat(500)
	h.Key("y").Wait("✓ copied")
	beat(700)

	// Enter inserts it into the message, which then has the focus.
	h.Key("enter").Wait("deploy ⇒").Wait("enter submit")
	beat(500)
	h.Type(" done ").Wait("deploy ⇒ done")
	beat(500)

	// The program's own icons have names, and a click inserts one.
	h.Locate(reel.Contains("check")).LeftClick()
	h.Wait("deploy ⇒ done ✓")
	beat(900)

	// The button opens the emoji, which only shows what's found. t goes from skin
	// tone to skin tone.
	h.Locate(reel.Contains("☺")).LeftClick()
	h.Wait("name or code point")
	beat(700)
	h.Type("thumbs").Wait("/ thumbs").Wait("thumbs up").WaitNot("✓ copied").WaitSettle()
	beat(700)
	h.Key("enter")
	beat(300)
	h.Key("t").Wait("U+1F3FB").Wait("👍🏻")
	beat(400)
	h.Key("t").Wait("U+1F3FC").Wait("👍🏼")
	beat(400)
	h.Key("t").Wait("U+1F3FD").Wait("👍🏽").WaitNot("👍🏻").WaitNot("👍🏼").WaitSettle()
	beat(700)
	h.AssertSnapshot(snapshot.WithSuffix("popover"))
	h.Key("enter").Wait("done ✓👍").WaitNot("thumbs up")
	beat(1000)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("end"))
}
