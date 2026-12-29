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

func TestMultiSelect(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("multiselect", 84, 32, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	press := func(ks ...string) {
		for _, k := range ks {
			h.Key(k).Sleep(demo.Hold(250 * time.Millisecond))
		}
	}
	h.Wait("New deploy").Wait("pick some services")
	beat(600)

	// The menu stays open while options are picked.
	h.Key("enter").Wait("2/6")
	beat(500)
	press("down", "down", "space")
	h.Wait("services: api, web, worker").Wait("3/6")
	beat(500)

	// Typing searches. A letter typed after a pick starts another search.
	h.Type("se", reel.Delay(120*time.Millisecond)).WaitNot("20 pods").Wait("search")
	beat(500)
	h.Key("space").Wait("worker, search")
	beat(400)
	h.Type("bill", reel.Delay(120*time.Millisecond)).Wait("4 pods").WaitNot("6 pods")
	beat(300)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("search"))
	h.Key("enter").Wait("5/6").Wait("+1")
	beat(700)

	// All stops at the limit, and the other options say why they can't be picked.
	h.Key("backspace").Wait("20 pods")
	beat(300)
	h.Key("ctrl+a").Wait("6/6").Wait("+2")
	beat(500)
	h.Key("end").Wait("⊘ max 6")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("full"))
	h.Key("esc").WaitNot("filter…")
	beat(400)

	// The reviewers leave the menu as they're picked, and the field grows.
	h.Key("tab").Sleep(demo.Hold(300 * time.Millisecond))
	h.Key("enter").Wait("Chidi")
	beat(500)
	press("enter", "down", "enter", "enter")
	h.Wait("reviewers: Ana, Chidi, Elena")
	beat(300)
	h.Locate(reel.Contains("Mei ")).LeftClick()
	h.Wait("reviewers: Ana, Chidi, Elena, Mei").Wait("4 picked")
	beat(300)
	h.Type("so", reel.Delay(120*time.Millisecond)).WaitNot("Bruno")
	h.Key("enter").Wait("Elena, Mei, Sofia").Wait("Bruno")
	beat(600)
	// The arrows select a chip, and removing it puts it back in its place.
	press("left", "left", "left")
	h.Wait("backspace remove")
	beat(400)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("hidden"))
	h.Key("backspace").Wait("reviewers: Ana, Chidi, Mei, Sofia")
	beat(700)
	press("esc", "esc")
	h.WaitNot("filter…")
	beat(400)

	// The regions are numbered in the order that they're picked.
	h.Key("tab").Sleep(demo.Hold(300 * time.Millisecond))
	h.Key("v").Wait("Virginia")
	beat(300)
	h.Key("space").Wait("order: us-east-1")
	beat(300)
	h.Key("backspace").Wait("Dublin")
	press("home", "space")
	h.Wait("order: us-east-1, eu-west-1")
	press("down", "down", "down", "space")
	h.Wait("order: us-east-1, eu-west-1, ap-south-1")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("ordered"))
	// A click on a chip's mark removes it, and the others move up.
	h.Locate(reel.Contains("Virginia ×")).Offset(9, 0).LeftClick()
	h.Wait("order: eu-west-1, ap-south-1")
	beat(800)

	h.Key("esc").WaitNot("filter…")
	beat(300)

	// A few options need no search.
	h.Locate(reel.Contains("Ana, Li")).LeftClick()
	h.Wait("2 picked").Wait("Sofia")
	beat(500)
	h.Locate(reel.Contains("[ ] Sofia")).LeftClick()
	h.Wait("notify: Ana, Li, Sofia")
	beat(500)
	h.Locate(reel.Contains("ctrl+a all")).Offset(8, 0).LeftClick()
	h.Wait("notify: Ana, Raj, Li, Sofia")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("list"))

	h.Key("ctrl+c")
	h.WaitFinished()
}
