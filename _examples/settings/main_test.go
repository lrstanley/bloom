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

func TestSettings(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("settings", 112, 30, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	keys := func(ms int, ks ...string) {
		for _, k := range ks {
			h.Key(k)
			beat(ms)
		}
	}
	h.Wait("● 5 modified").Wait("tab-size = 2")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"), snapshot.WithSpinners(true))
	beat(700)

	// A change goes to the file, and a reset takes the key out of it.
	keys(200, "right", "right")
	h.Wait("tab-size = 4").Wait("○ Tab size")
	beat(600)
	h.Key("r").WaitNot("tab-size =")
	beat(700)
	h.Key("u").Wait("tab-size = 4")
	beat(500)
	h.Locate(reel.Contains("↺ node_modules")).LeftClick()
	h.WaitNot("exclude =")
	beat(700)

	// Each control changes in place.
	h.Locate(reel.Contains("off                 ▾")).LeftClick()
	h.Wait("after a delay")
	beat(500)
	keys(200, "down", "enter")
	h.Wait(`auto-save = "delay"`)
	beat(500)

	// A search looks at the descriptions too.
	h.Key("/")
	h.Type("server")
	h.Wait("1 found").WaitNot("Tab size")
	keys(200, "enter", "enter")
	h.Type("gopls")
	h.Key("enter").Wait(`language = "gopls"`)
	beat(500)
	h.Key("esc").Wait("Tab size")
	h.Key("m").WaitNot("Insert spaces")
	beat(700)
	h.Key("m").Wait("Insert spaces")

	// What can't be saved is tried again.
	keys(200, "w", "down", "right")
	h.Wait("config.toml is read-only")
	beat(700)
	keys(200, "w", "ctrl+s")
	h.Wait("✓ saved").WaitNot("read-only")
	beat(500)

	// The arrangements, and then the looks.
	h.Key("a").Wait("Editor › Tab size")
	beat(600)
	h.Key("a").WaitNot("Scrollback")
	keys(300, "shift+tab", "down", "down", "tab")
	h.Wait("Contrast")
	beat(500)
	h.Key("a").Wait("Terminal")
	keys(400, "v", "]")
	h.Wait("How many lines of output are kept.")
	beat(600)
	keys(200, "a")
	h.Wait("▾ Terminal")
	keys(700, "v", "v")

	// The labels and the controls can be elsewhere in their columns.
	h.Key("c").Wait("│                    ━━━●")
	beat(800)
	h.Key("c").WaitNot("│                    ━━━●")
	beat(800)
	h.Key("c").Wait("       Tab size │")
	beat(1000)
	h.Key("c").WaitNot("       Tab size │")
	beat(400)

	// In a narrow window, the file makes way, and every look has room for its labels.
	h.WaitNot("✓ saved").Resize(44, 30).WaitSettle().AssertSnapshot(snapshot.WithSuffix("narrow-grid"), snapshot.WithSpinners(true))
	beat(900)
	for _, look := range []string{"lines", "detailed", "cards"} {
		h.Key("v").WaitSettle().AssertSnapshot(snapshot.WithSuffix("narrow-"+look), snapshot.WithSpinners(true))
		beat(900)
	}

	h.Key("q")
	h.WaitFinished()
}
