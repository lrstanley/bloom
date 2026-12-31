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

func TestTimes(t *testing.T) {
	t.Parallel()

	// It's a Friday, at 14:30 in Berlin.
	now := func() time.Time { return time.Date(2026, time.November, 27, 13, 30, 0, 0, time.UTC) }
	m, err := newModel(now)
	if err != nil {
		t.Fatal(err)
	}
	h := steep.NewHarness(t, m, demo.Options("times", 78, 21, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	keys := func(ms int, ks ...string) {
		for _, k := range ks {
			h.Key(k)
			beat(ms)
		}
	}
	h.Wait("Europe/Berlin UTC+1").Wait("ctrl+c quit")
	beat(700)

	// The start is typed over, and stepped. Another time zone keeps what's typed.
	keys(150, "2", "1", "4", "5")
	h.Wait("start: Fri 27 Nov 21:45 CET")
	keys(200, "left", "up")
	h.Wait("until Sat 00:15")
	beat(500)
	h.Key("z").Wait("America/New_York UTC−5")
	h.Wait("start: Fri 27 Nov 22:45 EST")
	beat(800)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))
	h.Key("Z").Wait("Europe/Berlin")
	beat(500)

	// The duration is read back as it's typed.
	h.Key("tab")
	beat(300)
	keys(60, "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	keys(150, "1", "5", "0")
	h.Wait("2h 30m until Sat 01:15")
	beat(700)
	keys(150, "x", "enter")
	h.Wait("try 1h30m, 90m or 2d")
	beat(800)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("wrong"))
	keys(150, "backspace", "m", "up", "up")
	h.Wait("2h 32m until Sat 01:17")
	beat(600)

	// The call has to be in office hours.
	h.Key("tab")
	beat(300)
	keys(200, "up", "up", "enter")
	h.Wait("must be 09:00 AM to 05:00 PM")
	beat(800)
	h.Key("down").Wait("call: 5:30PM")
	h.Key("down").Wait("call: 4:30PM").WaitNot("must be")
	beat(500)

	// A preset fills in the start, with its day.
	h.Locate(reel.Contains("tomorrow 09:00")).LeftClick()
	h.Wait("start: tomorrow 09:00, Sat 28 Nov 09:00 CET").Wait("until Sat 11:32")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("preset"))

	h.Key("ctrl+c")
	h.WaitFinished()
}
