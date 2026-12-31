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

func TestTable(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("table", 110, 24, effects.Mouse())...)
	demo.ResizeInBand(t, h)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Services").Wait("CPU ▼").Wait("avg 41%")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))

	// A click on a title sorts by it, and another click reverses the order.
	h.Locate(reel.Contains("MEM")).LeftClick()
	h.Wait("MEM ▲")
	beat(600)
	h.Locate(reel.Contains("MEM")).LeftClick()
	h.Wait("MEM ▼")
	beat(800)

	// Dragging a title's edge resizes its column.
	edge := h.Locate(reel.Contains("STATUS")).Offset(-2, 0)
	edge.Hover()
	beat(300)
	edge.LeftDrag(edge.Offset(-8, 0), reel.Delay(40*time.Millisecond))
	h.WaitNot("billing-worker")
	beat(700)
	edge = edge.Offset(-8, 0)
	edge.LeftClick(reel.Repeat(2))
	h.Wait("billing-worker")
	beat(500)

	// Mark rows with space, then with a drag over them.
	h.Key("space").Key("down").Key("space").Wait("2 selected")
	beat(500)
	h.Locate(reel.Contains("ledger-sync")).LeftDrag(h.Locate(reel.Contains("mailer")), reel.Delay(40*time.Millisecond))
	h.Wait("5 marked")
	beat(800)
	h.Key("esc").WaitNot("selected")
	beat(400)

	// o opens a service to show its details, and closes it again.
	h.Key("o").Wait("registry.internal/")
	beat(900)
	h.Key("o").WaitNot("registry.internal/")

	// The filter matches any column.
	h.Key("/").Type("eu-w").Wait("4 of 10")
	beat(900)
	h.Key("esc").WaitNot("4 of 10")
	beat(400)

	// With a cell cursor, the owner is edited in place.
	h.Key("c").Key("right").Key("right")
	beat(500)
	h.Key("e").Key("ctrl+u").Type("nina")
	beat(500)
	h.Key("enter").Wait("owner is nina")
	beat(800)

	// Go through the looks, then group by region.
	h.Key("v").Wait("ruled ·")
	beat(800)
	h.Key("v").Wait("borderless ·")
	beat(800)
	h.Key("v").Key("g").Wait("eu-west · 4")
	beat(1000)

	// A click on a heading folds its group, and another click shows its rows
	// again. Z folds every group, then shows them all again.
	h.Locate(reel.Contains("us-east · 2")).LeftClick()
	h.Wait("▸ us-east · 2").WaitNot("auth-service")
	beat(700)
	h.Locate(reel.Contains("us-east · 2")).LeftClick()
	h.Wait("▾ us-east · 2")
	beat(500)
	h.Key("Z").Wait("▸ eu-west · 4").WaitNot("payments")
	beat(900)
	h.Key("Z").Wait("▾ eu-west · 4")
	beat(600)

	// A right click shows what a menu would be for.
	h.Locate(reel.Contains("payments")).RightClick()
	h.Wait("menu for payments")
	beat(800)
	h.Locate(reel.Contains("MEM")).RightClick()
	h.Wait("menu for the MEM column")
	beat(800)
	h.Key("g").Key("c").WaitNot("eu-west · 4")

	// As the window narrows, the REGION and UPDATED columns are dropped
	// first. The columns that are left scroll sideways past the pinned name.
	h.Resize(70, 24).WaitNot("UPDATED")
	beat(800)
	h.Resize(48, 24).Wait("▸│") // the mark for more columns, not a row's arrow
	beat(600)
	h.Locate(reel.Contains("joel")).Wheel(vt.MouseWheelRight)
	h.Wait("◂")
	beat(400)
	h.Locate(reel.Contains("joel")).Wheel(vt.MouseWheelRight)
	beat(800)
	h.Resize(110, 24).WaitNot("◂")
	beat(400)

	// A reload shows a skeleton, with a shine sweeping across it, until the
	// services are back.
	h.Key("r").Wait("loading…")
	beat(500)
	h.Wait("reloaded")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("end"))
}
