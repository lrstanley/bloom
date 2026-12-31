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

func TestAccordion(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("accordion", 72, 25, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Danger zone").Wait("GET /ready")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))
	beat(1000)

	// A click opens a section, and folds it again.
	h.Locate(reel.Contains("Networking")).LeftClick()
	h.Wait("renews in").WaitSettle()
	beat(900)
	h.Locate(reel.Contains("Networking")).LeftClick()
	h.WaitNot("ClusterIP").WaitSettle()
	beat(600)

	// The button in the header is its own, so the section stays open.
	h.Locate(reel.Contains("scale up")).LeftClick()
	h.Wait("4 replicas in production").Wait("GET /ready")
	beat(900)

	// The arrows go from Networking up into the accordion in Resources.
	h.Locate(reel.Contains("Networking")).LeftClick()
	h.Wait("renews in")
	h.Key("enter").WaitNot("ClusterIP")
	for range 2 {
		h.Key("up")
		beat(300)
	}
	h.Key("enter").Wait("cpu 500m").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("nested"))
	beat(900)
	h.Key("left").WaitNot("cpu 500m")
	beat(300)
	h.Key("left") // out to Resources
	beat(300)
	h.Key("left").WaitNot("probes").WaitSettle()
	beat(700)

	// Titled, with the boxes stacked and then split, and then boxed, divided and flush.
	h.Key("v").Wait("╭─ ▾ Environment")
	beat(900)
	h.Key("b").Wait("╭─ ▸ Resources").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("stacked"))
	beat(900)
	h.Key("b").Wait("boxes: split").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("split"))
	beat(900)
	h.Key("b").Wait("├─ ▸ Resources")
	h.Key("v").Wait("│ ▾ Environment").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("boxed"))
	beat(900)
	h.Key("v").Wait("─ ▾ Environment").WaitNot("╭").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("divided"))
	beat(900)
	h.Key("v").Wait("look: flush").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("flush"))
	beat(900)
	h.Key("v").Wait("───")

	// With one open at a time, opening the last closes the first.
	h.Key("s").Wait("one section at a time")
	h.Key("end")
	beat(400)
	h.Key("enter").Wait("Restart").WaitNot("LOG_LEVEL").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("single"))
	beat(900)

	h.Key("q")
	h.WaitFinished()
}

// The page scrolls to the header that has the focus.
func TestReveal(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), steep.WithWindowSize(44, 12), steep.WithTimeout(20*time.Second))
	h.Wait("Environment").WaitNot("Danger zone")
	h.Key("end").Wait("Danger zone").WaitNot("Environment").WaitSettle()
	h.AssertSnapshot()
	h.Key("home").Wait("Environment")
	h.Key("q")
	h.WaitFinished()
}
