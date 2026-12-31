// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/snapshot"
)

// column returns the column where text starts, in the first line of view that
// contains it. It returns -1 if no line does.
func column(view, text string) int {
	for line := range strings.SplitSeq(view, "\n") {
		if i := strings.Index(line, text); i >= 0 {
			return i
		}
	}
	return -1
}

// row returns the index of the first line of view that contains text, or -1
// if none does.
func row(view, text string) int {
	i := 0
	for line := range strings.SplitSeq(view, "\n") {
		if strings.Contains(line, text) {
			return i
		}
		i++
	}
	return -1
}

// sees calls ok on the screen repeatedly until it returns true, and reports
// whether it did. A busy machine can take a while to get there.
func sees(h *steep.Harness, ok func(view string) bool) bool {
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(8 * time.Millisecond) {
		if ok(h.View()) {
			return true
		}
	}
	return false
}

func TestLaunch(t *testing.T) {
	t.Parallel()

	m := newModel()
	// The numbers change only when the test sends an update, so that the
	// snapshots don't depend on timing.
	m.stats.every = time.Hour
	h := steep.NewHarness(t, m, demo.Options("launch", 100, 28)...)

	// Cards shimmer as placeholders until the data arrives. The data takes
	// their place without moving anything.
	h.Wait("deploy").Wait("████").WaitNot("Requests")
	loading := row(h.View(), "╰")
	h.Wait("Requests").Wait("1,021").Wait("updates: 0").Sleep(600 * time.Millisecond)
	if loaded := row(h.View(), "╰"); loaded != loading {
		t.Fatalf("the cards' bottom moved from line %d to %d as the data arrived", loading, loaded)
	}
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("loaded"))

	// An update rolls the numbers to their new values. While paused, the next
	// update is ignored.
	h.SendProgram(statsMsg(1)).Wait("updates: 1").Wait("1,069").Sleep(demo.Hold(900 * time.Millisecond))
	h.Key("ctrl+p").Wait("(paused)").SendProgram(statsMsg(2)).Sleep(300 * time.Millisecond)
	if v := h.View(); !strings.Contains(v, "updates: 1 (paused)") {
		t.Fatalf("a paused update went through:\n%s", v)
	}
	h.Key("ctrl+p").WaitNot("(paused)")

	// The tour spotlights each card in turn and decodes what it says.
	h.Key("ctrl+t").Wait("Traffic").Wait("tour: 1").Sleep(demo.Hold(1200 * time.Millisecond))
	h.Key("enter").Wait("How long the slowest").Wait("tour: 2").Sleep(1200 * time.Millisecond)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("tour"))
	h.Key("enter").Wait("Failed requests").Sleep(demo.Hold(1200 * time.Millisecond))
	h.Key("enter").WaitNot("Failed requests").Wait("tour: 0").Sleep(demo.Hold(300 * time.Millisecond))

	// A wrong confirmation shakes the input.
	h.Type("paymets", reel.Delay(30*time.Millisecond)).Wait("paymets")
	h.Key("enter")
	cols := map[int]bool{}
	if !sees(h, func(v string) bool {
		if c := column(v, "paymets"); c >= 0 { // or it's a frame without the input
			cols[c] = true
		}
		return len(cols) > 1
	}) {
		t.Fatalf("the input did not move while shaking: columns %v", cols)
	}
	h.Wait(`type "payments" to confirm`).Sleep(demo.Hold(300 * time.Millisecond))

	// The right name deploys, with confetti that settles and a LIVE badge.
	for range len("paymets") {
		h.Key("backspace")
	}
	h.Type("payments", reel.Delay(30*time.Millisecond)).Key("enter")
	if !sees(h, func(v string) bool { return strings.ContainsAny(v, "✦•") }) {
		t.Fatal("no confetti was drawn")
	}
	h.Wait("payments is live").Wait("LIVE").WaitNot("✦").WaitNot("•").Sleep(1200 * time.Millisecond)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("live"))

	h.Key("ctrl+c")
	h.WaitFinished()
}
