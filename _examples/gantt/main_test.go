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

func TestGantt(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("gantt", 120, 26, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("Platform v2")
	beat(1200)
	shot("solid")

	// A task is moved until it's too early for what it waits for, and put back.
	h.Key("down").Key("down").Wait("after Schema migration")
	beat(600)
	for range 5 {
		h.Key("shift+left")
		beat(150)
	}
	h.Wait("Rate limiter is too early")
	beat(1200)
	h.Key("enter").Wait("owner")
	beat(1200)
	for range 5 {
		h.Key("u")
		beat(200)
	}
	h.Wait("Sat, Apr 4").WaitNot("is too early")
	beat(600)

	// The details follow the cursor.
	h.Locate(reel.Contains("Billing API")).LeftClick()
	h.Wait("jonas")
	shot("details")
	beat(1000)
	h.Key("esc").WaitNot("jonas")

	// Other scales and looks.
	h.Locate(reel.Contains("month")).LeftClick()
	beat(1000)
	shot("month")
	h.Locate(reel.Contains("day")).LeftClick()
	beat(1000)
	h.Key("t")
	shot("day")
	h.Locate(reel.Contains("week")).LeftClick()
	beat(600)
	h.Key("v")
	beat(1200)
	shot("outlined")
	h.Key("v")
	beat(1200)
	shot("compact")

	h.Resize(60, 20)
	beat(800)
	shot("narrow")
	h.Key("q").WaitFinished()
}

func TestUndo(t *testing.T) {
	t.Parallel()
	m := newModel()
	h := steep.NewHarness(t, m, steep.WithWindowSize(120, 26), steep.WithTimeout(20*time.Second))
	h.Wait("Platform v2").Key("shift+right").Key("shift+right").Key("alt+right")
	h.Wait("Auth rewrite moved")
	if got := when(m.plan.Tasks()[0]); got != "Thu, Mar 5 to Thu, Mar 26" {
		t.Errorf("it's %s", got)
	}
	h.Key("u").Key("u").Key("u").Key("u").Wait("Mar 3 → Mar 23")
	h.Key("q").WaitFinished()
}
