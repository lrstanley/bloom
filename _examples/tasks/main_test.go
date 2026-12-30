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
	"getsteep.dev/steep/reel"
)

// TestTasks plays the tour. The work runs on the clock, so the test waits for
// text to appear rather than comparing whole frames.
func TestTasks(t *testing.T) {
	h := steep.NewHarness(t, newModel(), demo.Options("tasks", 100, 26)...)
	t.Cleanup(func() { anim.SetMotion(anim.Full) })
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }

	// Three layers run at once. One fails its check, and the others go on.
	h.Wait("3 running").Wait("MB/s")
	h.Wait("digest mismatch").Wait("1 failed")
	h.Caption("A task that fails stays put, and the others go on")
	beat(1800)
	h.EndCaption()

	// A click on "retry" pulls the layer again.
	h.Locate(reel.Contains("r retry")).LeftClick().WaitNot("digest mismatch")
	beat(1500)

	// The looks: thin lines, then only the percent, then blocks again.
	h.Key("v").Wait("look: line").Wait("━")
	beat(1200)
	h.Key("v").Wait("look: compact")
	beat(1200)
	h.Key("v").Wait("look: block")
	h.Key("b").WaitNot("╭")
	beat(1000)
	h.Key("b").Wait("╭")

	// Once everything is done, each task is a line.
	h.Wait("14 done", steep.WithTimeout(time.Minute))
	h.Wait("7 done", steep.WithTimeout(time.Minute))
	beat(1500)

	// With motion off, the bars jump, and the spinners are still. This time, the
	// key retries the layer.
	h.Key("m").Key("m").Wait("motion: off")
	h.Key("p").Wait("3 running")
	h.Caption("Motion off: bars jump, spinners stand still")
	h.Wait("r retry")
	h.Key("r").WaitNot("digest mismatch")
	beat(1500)
	h.EndCaption()

	h.Key("q")
	h.WaitFinished()
}
