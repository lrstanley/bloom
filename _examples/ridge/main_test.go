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

func TestRidge(t *testing.T) {
	t.Parallel()

	// The latencies stay as they are until the snapshots of them.
	m := newModel()
	m.paused = true
	h := steep.NewHarness(t, m, demo.Options("ridge", 116, 32, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	click := func(label string) { h.Locate(reel.Contains(label)).LeftClick() }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("paused")
	shot("latency")

	// Back to an overloaded moment, and along it.
	for range 5 {
		h.Key("up")
		beat(250)
	}
	h.Wait("≥ 250ms")
	beat(800)
	shot("pointed")
	h.Key("esc").WaitNot("≥ 250ms")

	// New ones come in, and the view tilts.
	h.Key("p").Wait("slower than")
	beat(4000)
	h.Key("t")
	beat(2000)
	h.Key("v").Wait("filled")
	beat(1500)
	h.Key("t")
	beat(1500)
	h.Key("v").Wait("solid")
	beat(2500)
	h.Key("p").Wait("paused")

	// The months of a few cities.
	click("Climate")
	h.Wait("December")
	beat(1000)
	shot("climate")
	h.Key("v").Wait("lines")
	beat(800)
	h.Key("v").Wait("filled")
	for _, city := range []string{"Lisbon", "Sydney"} {
		h.Key("n").Wait(city)
		beat(1200)
	}
	shot("sydney")
	h.Key("o")
	beat(1500)
	shot("ordered")
	h.Key("c").Wait("by ridge")
	beat(1200)
	shot("colors")
	h.Key("q").WaitFinished()
}
