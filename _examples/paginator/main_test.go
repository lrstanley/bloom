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

func TestPaginator(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("paginator", 84, 24, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("1–10 of 288").Wait("q quit")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))
	beat(800)

	// The keys turn the page while the table has focus. The button stays under the
	// pointer.
	h.Key("n").Wait("11–20 of 288")
	beat(500)
	h.Locate(reel.Contains("›")).LeftClick()
	h.Wait("21–30 of 288")
	beat(500)
	h.Locate(reel.Contains("›")).LeftClick()
	h.Wait("31–40 of 288")
	beat(700)

	// To a page by its number.
	h.Locate(reel.Contains("…  29")).LeftClick()
	h.Wait("Go to").Wait("of 29")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("jump"))
	beat(600)
	h.Type("14").Wait("14   of 29")
	beat(500)
	h.Key("enter").Wait("131–140 of 288")
	beat(900)

	// Another size keeps the first row in sight.
	h.Locate(reel.Contains("▾")).LeftClick()
	h.Wait("50 ")
	beat(700)
	h.Key("down").Key("enter").Wait("126–150 of 288").WaitNot("▴")
	h.WaitSettle() // until the menu has closed
	h.AssertSnapshot(snapshot.WithSuffix("size"))
	beat(900)

	h.Key("v").Wait("6 / 12")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("compact"))
	beat(900)

	// The dots go through the notes, with the arrows once they have focus.
	h.Locate(reel.Contains("● ○")).LeftClick()
	h.Key("right").Wait("Deploys have owners").Wait("○ ● ○ ○")
	beat(700)
	h.Key("right").Wait("Failed deploys stay").Wait("○ ○ ● ○")
	beat(900)

	h.Key("q")
	h.WaitFinished()
}
