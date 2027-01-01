// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/bloom/_examples/internal/project"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
	"github.com/lrstanley/go-nf/glyphs/md"
)

func TestFiles(t *testing.T) {
	t.Parallel()

	m := newModel(project.Home(), "~", "code/bloom", true)
	h := steep.NewHarness(t, m, demo.Options("files", 116, 26, effects.Mouse())...)
	demo.ResizeInBand(t, h)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("steep/").Wait("sunset.png")
	beat(1000)

	// Right goes into a directory, and the preview follows the cursor.
	h.Key("right").Wait("bloom › assets").Wait("32 × 32 png")
	beat(600)
	h.Key("down").Wait("120 × 72 png")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("image"))
	h.Key("space").Wait("1 selected")
	beat(500)

	// Marks stay while going elsewhere. A double click opens a directory.
	h.Key("left").Wait("1 marked")
	beat(500)
	layer := reel.Contains(md.Folder.String() + " layer/")
	h.Locate(layer).LeftClick(reel.Repeat(2))
	h.Wait("bloom › layer").Wait("type Layer struct")
	beat(700)
	h.Key("space").Wait("2 selected").Key("J")
	beat(900)
	h.Key("o").Wait("picked sunset.png, layer.go")
	beat(700)

	// A jump finds a path anywhere below.
	h.Locate(reel.Contains("code")).LeftClick()
	h.Wait("bloom/").WaitNot("› layer")
	h.Key("z").Wait("steep/harness.go")
	beat(500)
	h.Type("blread").Wait("1/19")
	beat(700)
	h.Key("enter").Wait("Bloom lays out")
	beat(900)

	// What may hold a secret stays concealed.
	h.Key(".").Wait(".env")
	h.Key("home").Key("down").Key("down").Key("down").Wait("may hold secrets")
	beat(900)
	h.Key("v").Wait("BLOOM_TOKEN")
	beat(700)
	h.Key(".").WaitNot(".env")

	// Neither do files that .gitignore ignores, nor with I those that a program wrote.
	h.Key("i").Wait("dist/").Wait("ignored on")
	beat(900)
	h.Key("i").WaitNot("dist/")
	h.Key("I").WaitNot("go.sum").Wait("generated off")
	beat(900)
	h.Key("I").Wait("go.sum")
	beat(500)

	// The tree expands in place.
	h.Key("t").Key("home").WaitNot("steep/")
	h.Key("down").Key("down").Key("right").Wait("└──")
	h.Key("down").Wait("type Layer struct")
	beat(1000)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("tree"))
	h.Key("t").Wait("steep/")

	// A picker in a dialog.
	h.Key("a").Wait("Attach an image").Wait("not an image")
	beat(900)
	h.Key("right").Wait("icon.png · 369 B")
	h.Sleep(500 * time.Millisecond) // until it has stopped moving
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("dialog"))
	h.Key("enter").WaitNot("Attach an image").Wait("attached icon.png")
	beat(700)

	// As the window narrows, the parent goes, and then the preview.
	h.Resize(74, 26).WaitNot("steep/")
	beat(700)
	h.Resize(44, 26)
	beat(700)
	h.Resize(116, 26).Wait("steep/")
	beat(900)
}
