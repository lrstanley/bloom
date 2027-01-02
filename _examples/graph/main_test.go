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

func TestGraph(t *testing.T) {
	t.Parallel()
	h := steep.NewHarness(t, newModel(), demo.Options("graph", 132, 30, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}

	// The pipeline runs until a job fails, and the rest is skipped.
	h.Wait("⊘ production")
	shot("ran")

	// From job to job, and all that one holds up.
	h.Key("home")
	beat(500)
	for range 3 {
		h.Key("right")
		beat(500)
	}
	shot("selected")
	h.Key("t")
	beat(1400)
	shot("traced")
	h.Key("t").Key("t").Key("t")
	beat(400)

	// What's in the tests.
	h.Locate(reel.Contains("tests")).LeftClick()
	h.Wait("coverage")
	beat(1400)
	shot("unfolded")
	h.Key("space").Wait("+4")
	beat(600)
	h.Key("esc").Key("v")
	beat(900)
	h.Key("f")
	beat(1200)
	shot("compact")
	h.Key("v").Key("f").Key("r").Wait("Run 2")
	beat(1800)

	// Services find their places, and follow one that's dragged.
	h.Locate(reel.Contains("Services")).LeftClick()
	h.Wait("Drag a service")
	beat(2600)
	shot("services")
	h.Locate(reel.Contains("kafka")).LeftDrag(h.Locate(reel.Contains("kafka")).Offset(-14, 6), reel.Delay(30*time.Millisecond))
	beat(1800)
	shot("dragged")
	h.Key("q").WaitFinished()
}
