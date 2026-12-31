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

// TestQuery plays the tour.
func TestQuery(t *testing.T) {
	h := steep.NewHarness(t, newModel(), demo.Options("query", 110, 22, effects.Mouse())...)
	caption := func(s string) { h.Caption(s, effects.CaptionSide(effects.SideBottom)) }
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := func(s string) {
		for _, r := range s {
			h.Type(string(r))
			beat(70)
		}
	}

	h.Wait("318 of 318").Wait("needs triage")
	beat(800)
	caption("Filters become chips as they're typed")
	typed("status:open ")
	h.Wait("166 of 318")
	beat(500)
	typed("la")
	h.Wait("what it's about")
	beat(700)
	h.Key("tab").Wait("~ contains")
	beat(1000)
	typed("b")
	h.Wait("label:b").WaitNot("~ contains")
	beat(700)
	h.AssertSnapshot(snapshot.WithSuffix("values"))
	h.Key("tab")
	beat(900)
	typed("author:!sam age:>30d ")
	beat(600)
	typed("timeout")
	h.Wait("5 of 318").Wait("timeout     ").WaitNot("days or weeks")
	beat(1200)
	h.AssertSnapshot(snapshot.WithSuffix("chips"))
	h.EndCaption()

	caption("ctrl+s saves the query")
	h.Key("ctrl+s").Wait("enter save")
	beat(500)
	typed("old timeouts")
	beat(400)
	h.Key("enter").Wait("• old timeouts")
	beat(1200)
	h.EndCaption()

	caption("A click runs a saved search, or finds a label")
	h.Locate(reel.Contains("needs triage")).LeftClick()
	h.Wait("• needs triage").Wait("32 of 318")
	beat(1200)
	h.Locate(reel.Contains("docs")).LeftClick()
	h.Wait("label:docs")
	beat(1200)
	h.EndCaption()

	h.Key("/")
	caption("Up goes back through the queries")
	h.Key("esc").Wait("Search, or filter by")
	beat(500)
	h.Key("up").Wait("label:docs")
	beat(700)
	h.Key("up").Wait("status:triage")
	beat(900)
	h.Key("esc").Wait("Search, or filter by")
	h.EndCaption()

	caption("What can't be used is marked, and left out")
	typed("status:opne crash")
	h.Wait(`there's no "opne"`).Wait("39 of 318").Wait("crash     ").WaitNot("tab accept")
	beat(1800)
	h.AssertSnapshot(snapshot.WithSuffix("invalid"))
	h.EndCaption()

	h.Key("ctrl+c")
	h.WaitFinished()
}
