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

func TestPalette(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("palette", 96, 24, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typing := func(s string) { h.Type(s, reel.Delay(110*time.Millisecond)) }
	h.Wait("NOTES").Wait("# Notes")
	beat(700)

	// : lists every action with its key, beside the app's own commands.
	// README.md can't be deleted, and the palette says why.
	h.Key(":").Wait("Search commands").Wait("README.md is protected")
	beat(1400)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("open"))

	// Typing narrows the list, best match first, and enter runs a command.
	typing("sidebar")
	h.Wait("Toggle sidebar")
	beat(800)
	h.Key("enter").WaitNot("Search commands").WaitNot("todo.md")
	beat(900)

	// A command that was run recently comes first the next time.
	h.Key(":").Wait("Recent")
	beat(1000)
	h.Key("enter").WaitNot("Search commands").Wait("todo.md")
	beat(700)

	// Theme is a page of tints, each previewed as the cursor rests on
	// it. Tab completes the command's name, and pressing it again opens
	// the page.
	h.Key(":")
	typing("the")
	h.Key("tab")
	beat(600)
	h.Key("tab").Wait("Pick a theme")
	beat(700)
	for range 3 {
		h.Key("down")
		beat(700)
	}
	h.Wait("›   Kanagawa Wave")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("theme"))
	// Esc goes back to what was typed and puts the old tint back. A click on
	// a tint picks it.
	h.Key("esc").WaitNot("Pick a theme").Wait("change the colors")
	beat(600)
	h.Key("enter").Wait("Pick a theme")
	beat(500)
	h.Locate(reel.Contains("Dracula")).LeftClick()
	h.WaitNot("Pick a theme").Wait("ran Dracula")
	beat(1000)

	// @ goes to a heading of the open note. The note scrolls as the
	// cursor moves.
	h.Key(":")
	typing("@")
	h.Wait("Go to a heading")
	beat(500)
	typing("them")
	h.Wait("Themes")
	beat(900)
	h.Key("enter").WaitNot("Go to a heading")
	beat(900)

	// / searches every note, and streams in what it finds, a note at a time.
	h.Key(":")
	typing("/the")
	h.Wait("Searching").Wait("line 2")
	beat(600)
	h.Wait("todo.md").WaitNot("Searching")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("search"))
	h.Key("esc").Key("esc").WaitNot("Search every note")
	beat(400)
	h.Key("esc").WaitNot("Search commands")

	// A right click on a note goes to it, and lists what can be done with it.
	h.WaitSettle().Locate(reel.Contains("ideas.md")).RightClick()
	h.Wait("# Ideas").Wait("Rename")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("menu"))
	h.Locate(reel.Contains("Rename")).LeftClick()
	h.Wait("renaming ideas.md")
	beat(700)

	// The palette can also go across the top, or on a line at the bottom,
	// like vim's ":".
	h.Key("s").Wait("palette sheet")
	h.Key(":").Wait("Search commands")
	beat(1200)
	h.Key("esc").Key("s").Wait("palette inline")
	h.Key(":").Wait("Search commands")
	beat(500)
	typing("read")
	h.Wait("Toggle read-only")
	beat(700)
	h.Key("enter").Wait("read-only on")
	beat(600)
	// Read-only mode blocks writes, and the palette says so.
	h.Key(":").Wait("read-only mode is on")
	beat(1500)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("inline"))
	h.Key("esc")

	h.Key("ctrl+c")
	h.WaitFinished()
}
