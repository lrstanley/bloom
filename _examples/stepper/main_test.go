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

func TestStepper(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(demo.Hold(1200*time.Millisecond)), demo.Options("stepper", 76, 16, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Pick what to deploy").Wait("q quit")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))
	beat(800)

	// The line fills up to the next step. The build fails, which marks its step.
	h.Key("enter").Wait("Compiles").Wait("━ 2 ─")
	beat(700)
	h.Key("enter").Wait("undefined: serve").Wait("━ ✗ ─")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("failed"))
	beat(1000)
	h.Key("enter").Wait("Copy the secrets").Wait("━ 3 ─")
	beat(700)

	// The secrets are optional.
	h.Locate(reel.Contains("Skip")).LeftClick()
	h.Wait("Is this right?").Wait("━ 4").Wait("⊘")
	beat(700)

	// A click goes back to a step, and the ones after it stay finished.
	h.Locate(reel.Contains("Source")).Hover()
	beat(400)
	h.Locate(reel.Contains("Source")).LeftClick()
	h.Wait("Pick what to deploy").Wait("1 ─")
	beat(700)

	// So do the arrows, once the stepper has focus.
	h.Key("tab")
	h.Key("end").Wait("Is this right?").Wait("━ 4")
	beat(700)

	h.Key("v").Wait("step 4 of 4").Wait("●━")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("dots"))
	beat(900)
	h.Key("v").Wait("◉ Review")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("inline"))
	beat(900)
	h.Key("v").Wait("built in 4.1s")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("vertical"))
	beat(900)

	h.Locate(reel.Contains("Deploy  enter")).LeftClick()
	h.Wait("Deployed").Wait("✓ Review")
	beat(1000)
	h.Key("enter").Wait("Pick what to deploy").Wait("go build")
	beat(700)

	h.Key("q")
	h.WaitFinished()
}
