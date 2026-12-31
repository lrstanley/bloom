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

func TestWizard(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(demo.Hold(1200*time.Millisecond)), demo.Options("wizard", 84, 30, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("step 1 of 3").Wait("enter next field")
	beat(600)

	// A page has to be valid before the next one shows.
	h.Key("pgdown").Wait("required")
	beat(700)
	h.Type("api").WaitNot("New service ─").Key("tab").Key("tab").Key("enter").Wait("Singapore")
	beat(400)
	h.Key("down").Key("enter").WaitNot("Singapore")
	beat(400)
	h.Key("pgdown").Wait("step 2 of 3").Wait("Port*").WaitNot("Region*")
	beat(500)

	// Fields come in for a public service, and have to be filled in too.
	h.Locate(reel.Contains("reachable")).LeftClick()
	h.Wait("Domain*").Wait("━━━●") // the end of the switch's slide
	beat(500)
	h.Key("ctrl+s").Wait("required").Wait("Basics ━━━━ ◉") // the end of the line's fill
	beat(500)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("invalid"))
	h.Type("api.example.com").WaitNot("required").Key("ctrl+s").Wait("step 3 of 3").Wait("Replicas").WaitNot("Domain*")
	beat(500)

	// The name turns out to be taken, which goes back to its page.
	h.Locate(reel.Contains("I know what")).LeftClick()
	h.Wait("☑")
	beat(400)
	h.Key("ctrl+s").Wait("already taken").Wait("step 1 of 3").Wait("│  Description  ").Wait("Basics ──── ✓")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("taken"))

	// Leaving asks first.
	h.Key("esc").Wait("Discard the changes?")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("asking"))
	h.Key("esc").WaitNot("Discard the changes?")
	beat(300)

	// A click on a step goes to its page, and pgup goes back.
	h.Locate(reel.Contains("Rollout")).LeftClick()
	h.Wait("already taken") // not past a page with an error
	beat(600)
	h.Type("-2").WaitNot("already taken")
	beat(300)
	h.Locate(reel.Contains("Rollout")).LeftClick()
	h.Wait("step 3 of 3").Wait("Replicas").WaitNot("Region*")
	beat(700)
	h.Key("pgup").Wait("step 2 of 3").Wait("Domain*").WaitNot("Replicas").Wait("Basics ━━━━ ◉ Network ──── ✓")
	beat(700)

	// The looks of the inputs, and the labels above them.
	h.Key("f3").Wait("│       Domain*  │ api.example.com ") // the end of the page's slide too
	beat(1100)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("boxed"))
	h.Key("f3").Wait("  api.example.com ").Wait("     ──────────")
	beat(1100)
	h.Key("f3").WaitNot("     ──────────")
	beat(1100)
	h.Key("f3").Key("f4").Wait("│    Domain*  ")
	beat(1300)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("above"))
	h.Key("f4")
	beat(600)

	// The same form on one page, which scrolls with the focus.
	h.Key("f2").Wait("Network ─").WaitNot("step 2 of 3")
	beat(1100)
	h.Key("f3")
	beat(900)
	for range 8 {
		h.Key("tab")
		beat(350)
	}
	h.Wait("Replicas")
	beat(500)
	h.Key("ctrl+s").Wait("Created api-2")
	beat(1400)

	h.Key("ctrl+c")
	h.WaitFinished()
}
