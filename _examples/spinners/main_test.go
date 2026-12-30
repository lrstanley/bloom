// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/bloom/anim"
	"getsteep.dev/steep"
)

// TestSpinners plays the tour. The spinners and times change with the clock,
// so the test waits for text to appear rather than comparing whole frames.
func TestSpinners(t *testing.T) {
	h := steep.NewHarness(t, newModel(), demo.Options("spinners", 96, 22)...)
	t.Cleanup(func() { anim.SetMotion(anim.Full) })
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }

	// The build runs a step at a time, and each step finishes with its mark.
	h.Wait("Fetching sources").Wait("✓ Fetched sources")
	h.Wait("Compiling bloom")
	beat(2800)
	h.Wait("✓ Compiled bloom")
	h.Wait("! Linted, with 2 warnings")
	h.Wait("✓ Tests passed")
	h.Wait("✗ Deploy failed: the registry timed out")
	beat(1200)

	// Reverse every spinner, then turn them forward again.
	h.Key("v").Wait("reversed")
	beat(2000)
	h.Key("v").Wait("forward")
	beat(500)

	// With motion reduced, the wide spinners stand still and breathe. With it
	// off, all of them are still, but their time still counts up.
	h.Key("m").Wait("motion: reduced")
	beat(1800)
	h.Key("m").Wait("motion: off")
	beat(1200)
	h.Key("m").Wait("motion: full")

	// Run the build again from the start.
	h.Key("r").Wait("Fetching sources")
	h.Wait("✓ Fetched sources")
	beat(1500)

	h.Key("q")
	h.WaitFinished()
}
