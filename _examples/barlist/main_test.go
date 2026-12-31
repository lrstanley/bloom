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

func TestBarList(t *testing.T) {
	t.Parallel()

	// The counts stay as they are but for a while in the middle.
	m := newModel()
	m.paused = true
	h := steep.NewHarness(t, m, demo.Options("barlist", 110, 22, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("Show all 14")
	beat(1000)
	shot("columns")

	// Into a route, with the keys and with the mouse.
	h.Key("down").Key("down").Key("enter").Wait("Clients of /api/v2/users/{id}")
	beat(800)
	h.Locate(reel.Contains("/api/v2/payments")).LeftClick()
	h.Wait("Clients of /api/v2/payments")
	beat(800)
	shot("opened")

	h.Locate(reel.Contains("Show all 14")).LeftClick()
	h.Wait("/favicon.ico")
	beat(800)
	shot("all")

	for _, look := range []string{"inside", "thin"} {
		h.Key("v").Wait(look + " ·")
		beat(800)
		shot(look)
	}
	h.Key("v").Wait("columns ·").Key("a").Wait("Show all 14")
	h.Key("p")
	beat(4000)
	h.Key("p")

	h.Resize(48, 24).Wait("Clients of")
	h.Key("q").WaitFinished()
}
