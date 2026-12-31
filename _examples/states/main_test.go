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

func TestStates(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(demo.Hold(time.Second)), demo.Options("states", 108, 31, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("No pipelines yet").Wait("q quit")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))
	beat(1500)

	// The details take the place of the art.
	h.Key("d").Wait("context deadline")
	h.WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("details"))
	beat(1500)
	h.Key("?").Wait("secrets:read")
	beat(1500)

	// Each pane fills once its button is pressed.
	h.Locate(reel.Contains("New pipeline")).LeftClick()
	h.Wait("build-and-test")
	beat(600)
	h.Key("x").Wait("fix/cache-keys")
	beat(600)
	h.Key("r").Wait("#418 passed")
	beat(600)
	h.Key("c").Wait("coverage.html")
	h.WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("full"))
	beat(900)

	h.Key("b").Wait("No pipelines yet").Wait("You're offline")
	beat(900)
	h.Key("v").Wait("⊘ Admins only")
	h.WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("compact"))
	beat(1500)

	h.Key("q")
	h.WaitFinished()
}
