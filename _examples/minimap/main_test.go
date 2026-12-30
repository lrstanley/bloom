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

func TestMinimap(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("minimap", 110, 34, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	click := func(label string) { h.Locate(reel.Contains(label)).LeftClick() }
	shot := func(name string) {
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("548 lines")
	beat(1000)
	h.AssertSnapshot(snapshot.WithSpinners(true))

	// The map follows the text, and goes from mark to mark.
	for range 4 {
		h.Key("down")
		beat(250)
	}
	h.Key("n").Wait("panic(")
	beat(700)
	h.Key("n").Wait("TODO")
	beat(700)
	h.Key("n")
	beat(700)
	shot("marks")

	// The part in sight can be dragged.
	h.MouseDrag(vt.MouseLeft, 100, 11, 100, 25, reel.Delay(demo.Hold(60*time.Millisecond)))
	beat(500)
	h.MouseDrag(vt.MouseLeft, 100, 25, 100, 2, reel.Delay(demo.Hold(60*time.Millisecond))).Wait("package server")
	beat(700)

	// The matches of a search are marked too.
	click("search")
	h.Type("Refund", reel.Delay(demo.Hold(90*time.Millisecond))).Wait("◆")
	beat(900)
	h.Key("enter")
	beat(900)
	shot("search")
	h.Key("ctrl+u")

	click("server.log")
	h.Wait("100000 lines")
	beat(1000)
	click("✗") // goes to the first error the glyph stands for
	h.Wait("ERROR POST")
	beat(1200)
	shot("log")
	click("All of it")
	beat(1200)
	shot("lines")
	click("half-block")
	beat(1000)
	shot("half-block")
	click("All of it")
	beat(800)
	click("marks")
	beat(1200)
	shot("marks-only")

	h.Key("ctrl+c")
	h.WaitFinished()
}
