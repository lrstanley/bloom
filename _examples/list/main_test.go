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
	"getsteep.dev/steep/reel/vt"
	"getsteep.dev/steep/snapshot"
)

func TestList(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("list", 96, 30, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Services").Wait("No open incidents")
	beat(800)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))

	// Space marks, and the border shows how many are marked.
	h.Key("space").Wait("services: 1 marked")
	beat(400)
	h.Key("down").Key("space").Wait("2 selected")
	beat(700)

	// / filters, and highlights what matched under each group's heading. The
	// arrows still move while the filter is typed in.
	h.Key("/")
	beat(300)
	h.Type("ap").Wait("3 of 10")
	beat(800)
	h.Key("down").WaitSettle()
	beat(500)
	h.AssertSnapshot(snapshot.WithSuffix("filter"))
	h.Type("zz").Wait("No services match")
	beat(900)
	h.Key("esc").WaitNot("No services match").WaitNot("of 10")
	beat(600)

	// A drag marks a range.
	h.Locate(reel.Contains("billing")).LeftDrag(h.Locate(reel.Contains("notifier")))
	h.Wait("services: 5 marked")
	beat(800)

	// The next list is inverted, with a status under each row. Move in it
	// with keys, then the wheel.
	h.Key("tab")
	beat(400)
	h.Key("j").Key("j")
	beat(500)
	h.Locate(reel.Contains("search-index")).Wheel(vt.MouseWheelDown)
	h.WaitSettle()
	beat(700)

	// The actions have an arrow as the cursor. A click picks one.
	h.Locate(reel.Contains("Roll back")).LeftClick().Wait("actions: picked Roll back")
	beat(900)
	h.Key("z").WaitSettle()
	beat(1000)

	// The incidents have a slate in place of the rows, whose key opens one.
	h.Key("tab").WaitSettle()
	beat(500)
	h.Key("n").Wait("notifier is degraded")
	beat(1000)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("end"))
}
