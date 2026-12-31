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

func TestTreeTable(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("treetable", 100, 24, effects.Mouse())...)
	demo.ResizeInBand(t, h)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("SIZE ▼").Wait("▾ node_modules/").Wait("typescript/")
	beat(1000)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"), snapshot.WithSpinners(true))

	// Right steps into a directory and opens the ones inside it. Left goes back
	// out, and closes them.
	h.Key("right").Key("right").Wait("tsserver.js")
	beat(700)
	h.Key("right").Key("down").Key("down")
	beat(500)
	h.Key("left").Key("left").WaitNot("tsserver.js")
	beat(500)

	// A click on an arrow opens a directory too.
	h.Locate(reel.Contains("▸ .git/")).LeftClick()
	h.Wait("▸ objects/")
	beat(700)

	// Files are sorted in their directory, so none leaves it.
	h.Locate(reel.Contains("NAME")).LeftClick()
	h.Wait("NAME ▲")
	beat(900)
	h.Locate(reel.Contains("SIZE")).LeftClick()
	h.Locate(reel.Contains("SIZE")).LeftClick()
	h.Wait("SIZE ▼")
	beat(600)

	// The filter keeps the directories the matches are in, and the footer adds
	// up only the matches.
	h.Key("/").Type(".js").Wait("client.js")
	beat(1200)
	h.Key("esc").WaitNot("client.js")
	beat(400)

	// Z closes everything, then opens it all.
	h.Key("Z").Wait("▸ node_modules/")
	beat(600)
	h.Key("Z").Wait("pack-8f3a.pack")
	beat(900)

	// Lines show which directory each file is in.
	h.Key("v").Wait("guides ·").Wait("╰── tsc.js")
	beat(1000)

	// A click on an arrow closes a directory again.
	h.Locate(reel.Contains("▾ typescript/")).LeftClick()
	h.WaitNot("locales.json")
	beat(600)

	// Marking a directory marks everything in it. Deleting it changes every
	// size and share it was part of.
	h.Key("space").Wait("4 selected")
	beat(900)
	h.Key("d").Wait("deleted 4").WaitNot("typescript/")
	beat(1100)
	h.Key("r").Wait("restored").Wait("typescript/")
	beat(700)

	// As the window narrows, the least important columns go first.
	h.Resize(60, 24).WaitNot("UPDATED")
	beat(700)
	h.Resize(44, 24)
	beat(800)
	h.Resize(100, 24).Wait("UPDATED")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("end"), snapshot.WithSpinners(true))
}
