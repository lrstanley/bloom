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

func TestBoard(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("board", 120, 32, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Rate limit the API").Wait("4/3 ▲")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))

	// Shift and the arrows move the card under the cursor.
	h.Key("down")
	beat(350)
	h.Key("shift+right").Wait("moved T-34 before T-27").Wait("5/3 ▲")
	beat(700)
	h.Key("shift+right").Wait("moved T-34 before T-20")
	beat(700)

	// A drag goes anywhere, into another lane too, and the cards make room on the way.
	h.Mouse(vt.MousePress, vt.MouseLeft, 50, 4)
	for x := 54; x <= 90; x += 4 {
		h.Mouse(vt.MouseMotion, vt.MouseLeft, x, min(4+(x-50)/4, 9)).Sleep(demo.Hold(45 * time.Millisecond))
	}
	h.Wait("╔══")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("dragged"))
	for y := 10; y <= 20; y++ {
		h.Mouse(vt.MouseMotion, vt.MouseLeft, 90, y).Sleep(demo.Hold(45 * time.Millisecond))
	}
	beat(400)
	h.Mouse(vt.MouseRelease, vt.MouseLeft, 90, 20).Wait("moved T-22 to the end of review")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("moved"))

	// A collapsed column takes cards as well. A click on its header expands it.
	h.Locate(reel.Contains("Sessions expire early")).LeftDrag(h.Locate(reel.Contains("▸ 3")))
	h.Wait("T-27 is done").Wait("▸ 4")
	beat(700)
	h.Locate(reel.Contains("▸ 4")).LeftClick()
	h.Wait("Sign in with a passkey")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("expanded"))

	// A click on a lane's heading folds it.
	h.Locate(reel.Contains("▾ Platform")).LeftClick()
	h.Wait("▸ Platform")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("folded"))
	h.Locate(reel.Contains("▸ Platform")).LeftClick()
	h.Wait("▾ Platform")
	beat(500)

	// n adds a card, s takes the lanes away, and v changes the look.
	h.Key("n").Wait("added T-41")
	beat(700)
	h.Key("s").Wait("without lanes")
	beat(900)
	h.Key("v").Wait("the cards are filled")
	beat(1000)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("filled"))
	h.Key("v").Wait("the cards are compact")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("compact"))
}
