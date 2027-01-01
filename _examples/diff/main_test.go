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

func TestDiff(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(samples()), demo.Options("diff", 132, 34, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("0 of 5 hunks staged")
	shot("side by side")
	beat(1200)

	// The keys act on the hunk the cursor is on.
	h.Key("s").Wait("1 of 5 hunks staged")
	beat(700)
	h.Key("n")
	beat(500)
	h.Key("n")
	beat(500)
	h.Key("s").Wait("2 of 5 hunks staged")
	shot("staged")
	beat(900)

	// A reverted hunk is gone, until it's undone.
	h.Key("r").Wait("of 4 hunks staged")
	beat(900)
	h.Key("ctrl+z").Wait("2 of 5 hunks staged")
	beat(700)

	// The lines around the changes are there too.
	h.Key("E").WaitNot("⋯")
	shot("all lines")
	beat(900)
	h.Key("E").Wait("⋯")
	beat(500)

	// A click on the header of a file folds it.
	h.Key("home")
	h.Locate(reel.Contains("server/server.go")).LeftClick()
	h.Wait("package server")
	beat(900)
	shot("folded")
	h.Locate(reel.Contains("server/server.go")).LeftClick()
	beat(700)

	// One column, and bars in place of the fills.
	h.Key("v")
	shot("one column")
	beat(1200)
	h.Key("o")
	shot("bars")
	beat(1200)
	h.Key("v")
	beat(1000)
	h.Key("o")
	beat(600)

	h.Key("q")
	h.WaitFinished()
}
