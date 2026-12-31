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

func TestAlerts(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(demo.Hold(time.Second)), demo.Options("alerts", 76, 28, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Deploy failed").Wait("q quit")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))
	beat(1000)

	// The × folds the banner, and the page moves up.
	h.Locate(reel.Contains("×")).LeftClick()
	h.WaitNot("Maintenance tonight")
	beat(700)

	// The button's key works wherever the focus is.
	h.Key("r").Wait("Deployed web-api").WaitNot("Deploy failed").Wait("Deployed v2.14.0")
	h.WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("deployed"))
	beat(900)

	// Filled, bar, bordered and titled.
	h.Key("v").WaitNot("▌")
	beat(900)
	h.Key("d").Wait("    ! Token expires") // further in
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("comfortable"))
	beat(900)
	h.Key("d").WaitNot("    ! Token expires")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("filled"))
	beat(900)
	h.Key("v").Wait("▌")
	beat(900)
	h.Key("v").Wait("╭──")
	beat(900)
	h.Key("v").Wait("╭─ ✓ Deployed web-api")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("titled"))
	beat(900)

	h.Locate(reel.Contains("Remind me later")).LeftClick()
	h.WaitNot("Token expires")
	beat(700)

	// x dismisses the alert whose button has the focus.
	h.Key("tab")
	beat(400)
	h.Key("x").WaitNot("Deployed web-api")
	beat(700)

	h.Key("b").Wait("Maintenance tonight").Wait("Deploy failed").Wait("Remind me later")
	beat(1000)

	h.Key("q")
	h.WaitFinished()
}
