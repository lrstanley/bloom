// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/vt"
	"getsteep.dev/steep/snapshot"
)

func TestMarket(t *testing.T) {
	t.Parallel()

	// The price only moves between the snapshots.
	m := newModel()
	m.paused = true
	h := steep.NewHarness(t, m, demo.Options("market", 120, 36, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	point := func(x, y int) *steep.Harness { return h.Mouse(vt.MouseMotion, vt.MouseUnknown, x, y) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("earnings").Wait("sell at 68")
	beat(1200)
	shot("price")

	// The crosshair is in what was traded too, and the other way around.
	point(50, 9).Wait("close").Wait("traded  ")
	beat(1200)
	shot("crosshair")
	point(20, 27)
	beat(1200)
	point(100, 26).Wait("median")
	beat(1200)
	shot("moves")
	point(0, 0)

	h.Key("w").Wait("2 days")
	beat(1000)
	h.Key("b")
	beat(800)
	shot("candles")
	h.Key("w").Wait("7 days")
	beat(1000)
	h.Key("w").Key("b").Wait("4 days")

	for _, name := range []string{"octant", "sextant", "quadrant", "half-block", "block", "box", "ascii"} {
		h.Key("v").Wait("· " + name)
		beat(500)
	}
	shot("ascii")
	h.Key("v").Wait("braille")

	// Live, with the keys.
	h.Key("p").Key("end")
	for range 6 {
		h.Key("left")
		beat(250)
	}
	beat(2500)
	h.Key("q").WaitFinished()
}
