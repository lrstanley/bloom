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

func TestHeatmap(t *testing.T) {
	t.Parallel()

	// The services stay as they are until the snapshot of them.
	m := newModel()
	m.paused = true
	h := steep.NewHarness(t, m, demo.Options("heatmap", 116, 24, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	click := func(label string) { h.Locate(reel.Contains(label)).LeftClick() }
	shot := func(name string) {
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("Less")
	beat(1000)
	shot("commits")

	// Around the calendar, and into a day.
	for _, k := range []string{"left", "left", "left", "up", "pgup", "pgup"} {
		h.Key(k)
		beat(150)
	}
	h.Key("enter").WaitSettle()
	beat(800)
	shot("opened")

	// The looks and the scales.
	for _, name := range []string{"filled", "half"} {
		h.Key("v").Wait(name + " ·")
		beat(800)
	}
	shot("half")
	h.Key("v").Wait("squares ·")
	for _, name := range []string{"breaks", "continuous", "quantiles"} {
		h.Key("c").Wait("· " + name)
		beat(600)
	}
	h.Key("v").Wait("filled ·")

	click("Services")
	h.Wait("by minute")
	shot("services")
	h.Key("p")
	beat(4000)
	h.Key("p")

	click("Metrics")
	h.WaitSettle()
	beat(500)
	shot("metrics")
	h.Key("q").WaitFinished()
}
