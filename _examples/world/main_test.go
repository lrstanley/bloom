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

func TestWorld(t *testing.T) {
	t.Parallel()

	// The requests are only there between the snapshots, and it's always the same time.
	m := newModel()
	m.paused = true
	m.now = func() time.Time { return time.Date(2026, 6, 3, 11, 0, 0, 0, time.UTC) }
	h := steep.NewHarness(t, m, demo.Options("world", 124, 34, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("All of the earth")
	shot("users")
	h.Key("p")
	beat(4000)

	// From country to country, with the list beside it.
	for _, k := range []string{"home", "right", "right", "down"} {
		h.Key(k)
		beat(600)
	}
	h.Key("p")
	beat(1600) // the last requests arrive
	shot("pointed")

	// Europe from nearby, and Asia.
	h.Key("esc").Key("r").Wait("North America")
	beat(1400)
	h.Key("r").Wait("Europe")
	beat(1600)
	shot("europe")

	// A globe, with the night.
	h.Key("v").Wait("globe")
	beat(800)
	h.Key("r").Wait("Asia")
	beat(1400)
	h.Key("0").Key("n").Key("p")
	beat(3000)
	h.Key("p")
	beat(1600)
	shot("globe")

	h.Key("v").Wait("flat")
	h.Locate(reel.Contains("Growth")).LeftClick()
	h.Wait("change in a month")
	h.Key("n").Key("r").Key("r").Key("r").Wait("All of the earth")
	beat(1500)
	shot("growth")
	h.Key("q").WaitFinished()
}
