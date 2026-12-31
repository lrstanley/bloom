// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

func TestDetails(t *testing.T) {
	t.Parallel()

	// The tour copies, and the clipboard belongs to whoever runs the tests.
	clip.Native = false
	h := steep.NewHarness(t, newModel(), demo.Options("details", 66, 23, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	keys := func(ms int, ks ...string) {
		for _, k := range ks {
			h.Key(k)
			beat(ms)
		}
	}
	h.Wait("click a value to copy it").Wait("q quit")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"), snapshot.WithSpinners(true))
	beat(700)

	// A click on a value copies it. One that's cut unfolds under the pointer.
	h.Locate(reel.Contains("https://api.acme.dev")).LeftClick()
	h.Wait("✓ copied").Wait("copied the endpoint")
	beat(700)
	image := h.Locate(reel.Contains("ghcr.io"))
	image.Hover()
	h.Wait("9f3a2b7c55d1e08a")
	beat(900)
	image.LeftClick()
	h.Wait("copied the image")
	beat(500)

	// The button reveals a secret, and the row counts down until it's hidden
	// again. The keys work too, and copying it doesn't reveal it.
	h.Locate(reel.Contains("○ show")).LeftClick()
	h.Wait("postgres://gateway@db/prod").Wait("◉ hide")
	beat(900)
	h.Locate(reel.Contains("◉ hide")).LeftClick()
	h.WaitNot("postgres")
	keys(200, "down", "enter")
	h.Wait("copied the api key").WaitNot("acme_51")
	beat(500)
	h.Key("v").Wait("acme_51Hq8Lx9Zd")
	beat(700)
	h.Key("v").WaitNot("acme_51")

	// The second list has two columns, and copies the whole of a short date.
	h.Key("tab")
	beat(300)
	keys(200, "right", "enter")
	h.Wait("copied the created")
	beat(700)

	// Wrapped, the image is on two lines. A new version changes the status.
	h.Key("w").Wait("9f3a2b7c55d1e08a")
	beat(500)
	h.Key("a")
	beat(700)
	h.Key("r").Wait("rolling out").Wait("2.5.1")
	beat(900)

	// In a narrow window, the second list has one column.
	h.Resize(44, 30).Wait("restarts")
	beat(900)

	h.Key("q")
	h.WaitFinished()
}
