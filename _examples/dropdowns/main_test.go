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
)

func TestDropdowns(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("dropdowns", 64, 24, effects.Mouse())...)
	h.Wait("press s").Sleep(demo.Hold(600 * time.Millisecond))

	// The profile's field is on the last row, so its menu opens above
	// the field.
	h.Locate(reel.Contains("default")).LeftClick()
	h.Wait("presentation").Sleep(demo.Hold(500 * time.Millisecond))
	at := h.Locate(reel.Contains("presentation"))
	at.Offset(0, -1).Hover().Sleep(demo.Hold(250 * time.Millisecond))
	at.Hover().Sleep(demo.Hold(250 * time.Millisecond))
	at.LeftClick()
	h.Wait("Profile: presentation").Sleep(demo.Hold(600 * time.Millisecond))

	// The theme previews each option across the screen as the cursor moves,
	// and esc puts the old theme back.
	h.Key("s").Wait("Settings").Sleep(300 * time.Millisecond)
	h.Key("enter").Wait("Latte").Sleep(demo.Hold(400 * time.Millisecond))
	h.Key("down").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("down").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("down").Wait("esc restores").Sleep(demo.Hold(700 * time.Millisecond))
	h.Key("esc").WaitNot("esc restores").Sleep(demo.Hold(600 * time.Millisecond))

	// Typing finds Frappé, and enter picks it.
	h.Key("f").Wait("Frappé").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("enter").Wait("Theme: Frappé").Sleep(demo.Hold(600 * time.Millisecond))

	// The region's menu hangs past the bottom edge of the dialog. Its
	// options are in groups, and Seoul can't be picked because it has
	// no quota.
	h.Locate(reel.Contains("Frankfurt")).LeftClick()
	h.Wait("Asia Pacific").Wait("no quota").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("up").Wait("Closest to most").Sleep(demo.Hold(600 * time.Millisecond))
	h.WaitSettle().AssertSnapshot()
	h.Key("enter").Wait("Region: Dublin").Sleep(demo.Hold(600 * time.Millisecond))

	// Backups can't be changed on this plan, and the field says why.
	h.Key("tab").Key("enter").Wait("need a paid plan").Sleep(demo.Hold(900 * time.Millisecond))

	h.Key("tab").Key("tab").Sleep(demo.Hold(300 * time.Millisecond))
	h.Key("enter").Wait("saved: Dublin, Frappé, 14pt").WaitNot("Settings").Sleep(demo.Hold(time.Second))

	h.Key("q")
	h.WaitFinished()
}
