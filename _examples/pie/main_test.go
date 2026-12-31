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

func TestPie(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("pie", 110, 30, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("$16,000").WaitSettle()
	beat(1000)
	shot("all")

	// A service, by its name, and then a region.
	h.Locate(reel.Contains("storage    $4,320")).LeftClick()
	h.WaitNot("web servers").WaitSettle()
	beat(1000)
	shot("storage")
	h.Locate(reel.Contains("eu-west $2,050")).LeftClick()
	h.WaitNot("uploads").WaitSettle()
	beat(1000)
	shot("storage-in-eu-west")

	// The next months, with the filters still on.
	h.Key("n").Wait("June by service").WaitSettle()
	beat(700)
	h.Key("esc").Wait("uploads").WaitSettle()
	beat(700)
	h.Key("n").Wait("July by service").WaitSettle()
	beat(700)

	// Back to everything, with the keys.
	h.Key("shift+tab").Key("shift+tab").Key("esc").Wait("web servers").WaitSettle()
	h.Key("right").WaitSettle()
	h.Key("right").WaitSettle()
	h.Key("right").WaitSettle()
	beat(700)
	shot("july")

	h.Key("v").Wait("disc ·").WaitSettle()
	beat(700)
	h.Key("m").Wait("octant ·").WaitSettle()
	beat(700)
	h.Key("m").Wait("sextant ·")
	h.Key("m").Wait("quadrant ·").WaitSettle()
	beat(700)
	h.Key("g").Wait("legend: none").WaitSettle()
	shot("disc")
	h.Key("v").Wait("strip ·").WaitSettle()
	beat(1000)
	shot("strip")
	h.Key("q").WaitFinished()
}
