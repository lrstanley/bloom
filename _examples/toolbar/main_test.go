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

func TestToolbar(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("toolbar", 64, 21, effects.Mouse())...)
	demo.ResizeInBand(t, h)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("commits by week").Wait("Watch")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))

	// The arrows move within a toolbar, and enter presses an item.
	h.Key("right")
	beat(250)
	h.Key("right")
	beat(250)
	h.Key("enter").Wait("commits by month")
	beat(500)
	h.Locate(reel.Contains("Year")).LeftClick().Wait("commits by year")
	beat(700)

	// The alternative picked from the split button's menu becomes its main
	// action.
	h.Locate(reel.Contains("▾")).LeftClick().Wait("Rebase and merge")
	beat(600)
	h.Locate(reel.Contains("Squash and merge")).LeftClick().Wait("squash ·").WaitNot("Rebase and merge")
	beat(700)

	// The page's tools stay pressed. Their keys work from anywhere, and their
	// tooltips show them.
	h.Key("ctrl+u").Wait("underline: on")
	beat(500)
	h.Key("ctrl+b").Wait("bold: off")
	beat(500)
	h.Key("tab")
	beat(300)
	h.Key("right").Wait("Italic  ctrl+t")
	beat(700)
	h.Key("enter").Wait("italic: on")
	beat(500)
	h.Locate(reel.Contains(" • ")).Offset(1, 0).LeftClick().Wait("• Petals").Wait("list ·")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("text"))

	// One that can't run says why.
	h.Locate(reel.Contains("⊘ Publish")).Hover()
	h.Wait("Only editors can publish")
	beat(1000)
	h.Locate(reel.Contains("Pin")).LeftClick().Wait("pin: on")
	beat(700)

	// In a narrow window, the tools that don't fit are in the » menu.
	for _, w := range []int{54, 46, 38, 30} {
		h.Resize(w, 21)
		beat(250)
	}
	h.Wait("S  │  »")
	h.Locate(reel.Contains("S  │  »")).Offset(6, 0).LeftClick().Wait("Insert")
	beat(700)
	h.Resize(24, 21).Wait("U  │  »").Wait("Strikethrough")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("folded"))
	h.Key("esc").WaitNot("Insert")
	for _, w := range []int{30, 38, 46, 54, 64} {
		h.Resize(w, 21)
		beat(200)
	}
	h.Wait("Watch")
	beat(900)

	h.Key("ctrl+c")
	h.WaitFinished()
}
