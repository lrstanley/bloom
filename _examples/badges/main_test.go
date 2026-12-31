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

func TestBadges(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("badges", 84, 18, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("99+").Wait("worker degraded").WaitNot("api live")
	beat(900)

	// The whole of a capped count, and the name behind initials, are in tooltips.
	h.Locate(reel.Contains("99+")).Hover()
	h.Wait("128")
	beat(600)
	h.Locate(reel.Contains(" MK ")).Hover()
	h.Wait("Mika Kaur, away")
	beat(700)

	// Without a filter, more services show.
	h.Locate(reel.Contains("needs-review ×")).Offset(13, 0).LeftClick()
	h.WaitNot("needs-review").Wait("api live")
	beat(700)
	h.Key("backspace").WaitNot("p1 ×").Wait("cron idle")
	beat(500)
	h.Key("backspace").Wait("Filters none").Wait("docs live")
	beat(1800) // while the live ones pulse

	// Taken off the air, the dots stand still.
	h.Key("l")
	h.Sleep(200 * time.Millisecond) // until the last beat has passed
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("all"), snapshot.WithSpinners(true))
	beat(600)
	h.Key("l")

	h.Key("f").Wait("p1 ×").WaitNot("api live")
	beat(500)
	h.Key("v").Wait("[backend ×]").Wait("[99+]")
	beat(800)
	h.Key("v").WaitNot("[backend ×]")
	beat(800)

	// In a narrow window, the labels wrap.
	h.Resize(44, 20).WaitNot("Drafts  12    On call").Wait("On call")
	beat(900)

	h.Key("q")
	h.WaitFinished()
}
