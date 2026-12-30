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

func TestTreemap(t *testing.T) {
	t.Parallel()

	// The prices stay as they are until the snapshot of them.
	m := newModel()
	m.paused = true
	h := steep.NewHarness(t, m, demo.Options("treemap", 110, 34, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	click := func(label string) { h.Locate(reel.Contains(label)).LeftClick() }
	shot := func(name string) {
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("trips/")
	beat(1000)
	shot("disk")

	// Into a directory and one of the ones in it, and out by the breadcrumbs.
	click("photos/")
	h.Wait("› photos/")
	beat(700)
	shot("photos")
	h.Key("backspace").WaitSettle()
	beat(500)

	// What's deleted leaves its room to the rest.
	click("windows.qcow2")
	beat(500)
	h.Key("d").Wait("deleted windows.qcow2").WaitSettle()
	beat(700)
	shot("deleted")
	h.Key("r").Wait("restored").WaitSettle()
	beat(500)

	// The looks and the tilings.
	for _, name := range []string{"filled", "soft", "boxes", "cushion", "compact"} {
		h.Key("v").Wait(name + " ·")
		beat(800)
	}
	shot("compact")
	h.Key("v").Wait("lines ·")
	h.Key("v").Wait("filled ·")
	h.Key("v").Wait("soft ·")
	for _, name := range []string{"sliced", "strips", "icicle", "jigsaw"} {
		h.Key("t").Wait("· " + name)
		beat(800)
	}
	shot("jigsaw")

	click("Market")
	h.Wait("NIMB")
	shot("market")
	h.Key("p")
	beat(6000)
	click("Volumes")
	h.Wait("postgres").WaitSettle()
	beat(1500)
	shot("volumes")
	h.Key("q").WaitFinished()
}
