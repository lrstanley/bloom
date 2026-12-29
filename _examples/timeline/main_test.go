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

func TestTimeline(t *testing.T) {
	t.Parallel()

	noon := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)
	m := newModel(demo.Hold(900*time.Millisecond), func() time.Time { return noon })
	h := steep.NewHarness(t, m, demo.Options("timeline", 84, 26, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle()
		h.AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("load older").Wait("t times")
	shot("start")
	beat(900)

	// Enter shows the details, which can be anything.
	h.Key("enter").Wait("refunds/client.go")
	beat(700)
	h.Key("down")
	beat(400)
	h.Key("enter").Wait("runner-eu-4")
	shot("expanded")
	beat(900)

	// A click on what an event is about opens it.
	h.Locate(reel.Contains("api v1.13.1")).LeftClick()
	h.Wait("opened api v1.13.1")
	beat(700)

	// Something new goes on top, and the cursor stays with its event.
	h.Key("n").Wait("ci started on main run 81")
	beat(700)

	// Older events are loaded at the end, and the cursor goes on to them.
	h.Key("end")
	beat(400)
	h.Key("enter").Wait("priya released")
	shot("loaded")
	beat(1000)

	// The times can show the time of day.
	h.Key("t").WaitNot("d ago")
	beat(800)
	h.Key("t").Wait("d ago")
	beat(500)

	h.Key("/")
	h.Type("mar").Wait("3 of 11")
	shot("filtered")
	beat(1000)
	h.Key("esc").Wait("priya released")
	h.Key("home")
	beat(500)

	// The events go on both sides of the rail, and then one to a line.
	h.Key("v").Wait("ci failed on main  ●")
	shot("alternating")
	beat(900)
	h.Key("d").WaitNot("priya released") // pushed out of sight
	shot("comfortable")
	beat(1000)
	h.Key("v").WaitNot("error rate")
	beat(900)
	h.Key("d").Wait("priya created") // the last one, now that they all fit
	shot("brief")
	beat(1000)

	h.Key("q")
	h.WaitFinished()
}
