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

func TestSheets(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("sheets", 90, 24, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) { h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name)) }
	h.Wait("Deployments").WaitSettle()
	beat(800)

	// The logs leave the table live, and follow it.
	h.Key("l").Wait("starting api v1.14").WaitSettle()
	beat(700)
	h.Key("down").Wait("starting worker v1.14")
	beat(400)
	h.Key("down").Wait("starting billing v1.13")
	shot("logs")
	beat(700)
	h.MouseDrag(vt.MouseLeft, 45, 14, 45, 18, reel.Delay(40*time.Millisecond)).WaitNot("retry 2 of 5").WaitSettle()
	beat(600)

	// The details are modal, and the commit goes over them.
	h.Key("enter").Wait("by alice")
	shot("details")
	beat(1000)
	h.Key("o").Wait("bob, 11 minutes ago")
	shot("stacked")
	beat(1000)
	h.MouseDrag(vt.MouseLeft, 50, 17, 24, 17, reel.Delay(25*time.Millisecond)).Wait("retry(5, func() error {").WaitSettle()
	beat(900)
	// The title of the one below leads back to it.
	h.LeftClick(30, 1).WaitNot("bob, 11 minutes ago").WaitSettle()
	beat(700)
	h.Key("r").WaitNot("by alice").WaitNot("failed").WaitSettle()
	beat(800)

	// On the other side, and in a box.
	h.Key("v").Wait("sheets: boxed").Key("s").Key("enter").Wait("by alice").WaitSettle()
	beat(500)
	h.Key("o").Wait("bob, 11 minutes ago")
	shot("boxed")
	beat(900)
	h.Key("esc").WaitNot("bob, 11 minutes ago").WaitSettle()
	beat(400)

	// Dragged far enough, a sheet closes.
	h.MouseDrag(vt.MouseLeft, 43, 12, 2, 12, reel.Delay(20*time.Millisecond)).WaitNot("by alice").WaitSettle()
	beat(600)

	// Styles of the program's own.
	h.Key("down").Wait("starting cron v1.12").Key("alt+0").WaitSettle() // and the logs at their first size
	for _, name := range []string{"spacious", "floating", "accent"} {
		h.Key("v").Wait("sheets: " + name).WaitSettle()
		beat(500)
		h.Key("enter").Wait("by alice")
		shot(name)
		beat(1000)
		h.Key("esc").WaitNot("by alice").WaitSettle()
		if name == "spacious" {
			h.Key("s").WaitSettle() // back to the right
		}
	}
	h.Key("l").WaitNot("Logs").WaitSettle()
	beat(600)

	h.Key("q")
	h.WaitFinished()
}

// In a small terminal, the sheet leaves only a little of the page.
func TestNarrow(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), steep.WithWindowSize(40, 14), steep.WithTimeout(20*time.Second))
	h.Wait("Deployments").Key("down").Key("down").Key("enter").Wait("status").WaitSettle().AssertSnapshot()
	h.Key("esc").WaitNot("status").Key("q")
	h.WaitFinished()
}
