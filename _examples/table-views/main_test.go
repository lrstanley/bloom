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

func TestTableViews(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("table-views", 72, 24, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }

	// The first service starts open. Enter and a click open others.
	h.Wait("▾ api-gateway").Wait("12 of 12").Wait("▸ billing")
	beat(900)
	h.Key("down").Key("down").Key("enter").Wait("▾ billing").Wait("restarted 4 times")
	beat(900)
	h.Locate(reel.Contains("notifier")).LeftClick()
	h.Wait("▾ notifier").Wait("stopped by joel")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("rows"))
	h.Locate(reel.Contains("▾ api-gateway")).LeftClick()
	h.Wait("▸ api-gateway").WaitNot("12 of 12")
	beat(600)

	// A click on a column's title sorts by it.
	h.Locate(reel.Contains("cpu")).LeftClick()
	h.Wait("cpu ↑")
	beat(600)

	// The same table as cards is still sorted, and has the same
	// services open.
	h.Key("v").Wait("Sort by").Wait("cpu ↑")
	beat(600)
	h.Key("home").Wait("stopped by joel")
	beat(900)
	h.Locate(reel.Contains("name")).LeftClick()
	h.Wait("name ↑").WaitNot("cpu ↑")
	beat(600)
	h.Key("/").Type("eu-w").Wait("/ eu-w").Wait("3 of 7").WaitNot("notifier")
	beat(900)
	h.Key("enter").WaitNot("apply filter")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("cards"))
}
