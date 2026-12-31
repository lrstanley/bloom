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

func TestDates(t *testing.T) {
	t.Parallel()

	now := func() time.Time { return time.Date(2026, time.November, 23, 10, 0, 0, 0, time.UTC) }
	h := steep.NewHarness(t, newModel(now), demo.Options("dates", 78, 22, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Pick dates…").Wait("? help")
	beat(700)

	// The stay is picked by its two ends. It can't cross a day that's closed,
	// and says so.
	h.Key("enter").Wait("[23]")
	beat(500)
	h.Key("right").Key("right").Key("enter").Wait("25 Nov 2026 → …")
	beat(400)
	h.Key("down").Wait("7 nights")
	beat(400)
	h.Key("down").Wait("5 Dec: closed for a wedding")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("closed"))
	h.Key("up").Key("right").Wait("8 nights")
	beat(300)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("range"))
	h.Key("enter").Wait("stay: 2026-11-25 to 2026-12-03").WaitNot("8 nights")
	beat(700)

	// A drag picks a range too.
	h.Locate(reel.Contains("25 Nov 2026")).LeftClick()
	h.Wait("8 nights")
	beat(400)
	from, to := h.Locate(reel.Contains("26 27 28")), h.Locate(reel.Contains("30  "))
	h.Mouse(vt.MousePress, vt.MouseLeft, from.X, from.Y)
	h.Mouse(vt.MouseMotion, vt.MouseLeft, from.X+3, from.Y)
	h.Wait("1 night ")
	beat(200)
	h.Mouse(vt.MouseMotion, vt.MouseLeft, to.X, to.Y)
	h.Wait("4 nights")
	beat(300)
	h.Mouse(vt.MouseRelease, vt.MouseLeft, to.X, to.Y)
	h.Wait("stay: 2026-11-26 to 2026-11-30").WaitNot("4 nights")
	beat(600)

	// The reminder is a single date, in the month after.
	h.Key("tab").Key("enter").Wait("[23]")
	beat(300)
	h.Key("pgdown").Wait("December 2026")
	beat(300)
	h.Key("down").Key("enter").Wait("reminder: 2026-12-30").Wait("Wed 30 Dec 2026")
	beat(600)

	// The other calendar is always there, and says what's on the cursor's day.
	h.Key("tab").Wait("[23]")
	h.Key("right").Key("right").Wait("standup, 1:1 with Jo")
	beat(800)
	h.Key("enter").Wait("agenda: 2026-11-25")
	beat(500)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("agenda"))

	h.Key("q")
	h.WaitFinished()
}
