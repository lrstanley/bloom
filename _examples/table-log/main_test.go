// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/vt"
)

// added matches the button that says how many requests are new.
var added = regexp.MustCompile(`\d+ new ↓`)

func TestTableLog(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("table-log", 88, 22, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }

	// The table starts at its newest request, and stays there as more come in.
	h.Wait("following").Wait("of 5000 requests")
	last := lastRow(t, h)
	h.WaitNot(last)
	beat(2200)

	// One step of the wheel stops that. The requests in sight then stay where
	// they are, while others are added at the end and dropped from the start.
	at := h.Locate(reel.Contains("/v1/"))
	at.Wheel(vt.MouseWheelUp).Wait("scrolled up")
	beat(150)
	at.Wheel(vt.MouseWheelUp)
	beat(150)
	at.Wheel(vt.MouseWheelUp).WaitFor(reel.Matches(added)).WaitSettle()
	rows := body(h.View())
	first := added.FindString(h.View())
	h.WaitNot(first)
	beat(2200)
	if got := body(h.View()); got != rows {
		t.Errorf("the rows moved as requests were added:\n%s\n\nwere:\n%s", got, rows)
	}

	// The button goes to the newest, and the table follows again.
	h.Locate(reel.Matches(added)).LeftClick()
	h.Wait("following").WaitFor(reel.NotMatches(added))
	beat(1400)

	// A filter shows the new requests that match it.
	h.Key("/").Type("503", reel.Delay(80*time.Millisecond)).Wait("/ 503")
	h.Key("enter").Wait("following").WaitNot("5000 of 5000").WaitNot(" 200 ")
	beat(2400)
	h.Key("esc").Wait("5000 of 5000").Wait("following")
	beat(900)

	// Sorting pauses it, until the requests are in order again.
	h.Locate(reel.Contains("TOOK")).LeftClick()
	h.Wait("sorted")
	beat(1000)
	h.Locate(reel.Contains("TOOK")).LeftClick()
	beat(1400)
	h.Locate(reel.Contains("TOOK")).LeftClick()
	h.Key("G").Wait("following")
	beat(1600)
	h.Key("q")
	h.WaitFinished()
}

// stamp matches the time that a row starts with.
var stamp = regexp.MustCompile(`\d\d:\d\d:\d\d\.\d{3}`)

// body returns the rows in view that start with a time.
func body(view string) string {
	var rows []string
	for line := range strings.SplitSeq(view, "\n") {
		if stamp.MatchString(line) {
			rows = append(rows, line)
		}
	}
	return strings.Join(rows, "\n")
}

// lastRow returns the time of the last row in view.
func lastRow(t *testing.T, h *steep.Harness) string {
	t.Helper()
	all := stamp.FindAllString(h.View(), -1)
	if len(all) == 0 {
		t.Fatalf("no requests in view:\n%s", h.View())
	}
	return all[len(all)-1]
}
