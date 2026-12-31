// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"regexp"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

// clockRe matches the time at the end of the bottom line.
var clockRe = regexp.MustCompile(`\d\d:\d\d(\s*)\z`)

func TestStatusBar(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("statusbar", 84, 18, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("powerline").Wait("in 80 columns").Wait("ttl 4m")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("looks"), snapshot.WithTransform(func(b []byte) []byte {
		return clockRe.ReplaceAll(b, []byte("15:04$1"))
	}))

	// The mode is a badge, in a tone of its own. A click switches it too.
	h.Key("i").Wait("INSERT")
	beat(600)
	h.Key("v").Wait("VISUAL")
	beat(600)
	h.Locate(reel.Nth(1, reel.Contains("VISUAL"))).LeftClick().Wait("NORMAL")
	beat(600)

	// The spinner and its count show while tasks run.
	h.Key("t").Wait("1 task")
	beat(400)
	h.Key("t").Wait("2 tasks")
	beat(800)

	// The session's time stops warning once a click renews it.
	h.Locate(reel.Nth(2, reel.Contains("ttl 4m"))).LeftClick().Wait("ttl 30m")
	beat(800)

	// A click on the branch opens the branches next to it.
	h.Locate(reel.Nth(1, reel.Contains("⎇ feat/status-bar"))).LeftClick().Wait("fix/focus")
	beat(700)
	h.Key("up").Key("enter").WaitNot("fix/focus").Wait("⎇ main")
	beat(700)

	// As the bar gets narrower, its segments are shortened, and then left
	// out. The mode and the file are the last to go.
	h.Key("t").Wait("task")
	for _, want := range []string{"74", "68", "62", "56", "50", "44", "38", "32", "26", "20"} {
		h.Key("left").Wait("in " + want + " columns")
		beat(350)
	}
	h.WaitFor(reel.Matches(narrowRe))
	beat(900)
	for _, want := range []string{"26", "32", "38", "44", "50", "56", "62", "68", "74", "80"} {
		h.Key("right").Wait("in " + want + " columns")
		beat(150)
	}
	beat(900)

	h.Key("q")
	h.WaitFinished()
}

// narrowRe matches the narrow bar once only the mode and the file are left in
// it.
var narrowRe = regexp.MustCompile(`(?m)^ *N +statusbar\.go *$`)
