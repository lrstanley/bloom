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

func TestTrace(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("trace", 120, 28, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("price item ×420")
	beat(1200)
	shot("whole")

	// What took the longest, and after that, what failed.
	h.Key("n").Wait("from price item")
	beat(1600)
	shot("slowest")
	h.Key("n").Wait("from create payment")
	beat(1600)
	shot("failed")
	h.Key("0").WaitSettle()
	beat(600)

	// Closer, until the block comes apart.
	for range 22 {
		h.Wheel(vt.MouseWheelUp, 50, 11)
		beat(60)
	}
	h.Wait("SELECT pri")
	beat(1200)
	shot("close")
	h.LeftDrag(90, 11, 50, 11, reel.Delay(demo.Hold(20*time.Millisecond)))
	beat(1200)
	h.Key("0").WaitSettle()
	h.Locate(reel.Contains("  pricing")).LeftClick()
	h.Wait("▸ pricing")
	beat(800)

	h.Key("v").Wait("SELECT price WHERE sku = ? ×420")
	beat(1600)
	shot("flame")

	// The steps of a build.
	h.Key("t").Wait("race detector")
	beat(800)
	h.Key("down").Key("down").Key("space").Wait("▸ lint")
	beat(1200)
	shot("build")

	h.Resize(60, 20)
	beat(800)
	shot("narrow")
	h.Key("q").WaitFinished()
}
