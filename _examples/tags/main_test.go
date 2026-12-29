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

func TestTags(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("tags", 84, 24, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typing := func(s string) { h.Type(s, reel.Delay(100*time.Millisecond)) }
	h.Wait("New pull request").Wait("type a topic")
	beat(600)

	// A comma makes a tag of what's typed, and one with a space is invalid.
	typing("go,tui,")
	h.Wait("topics: go, tui")
	typing("bubble tea,")
	h.Wait("a topic can't have spaces")
	beat(900)

	// The menu suggests topics as they're typed.
	typing("lip")
	h.Wait("lipgloss-table").WaitNot("41,300") // that of cli, which has only "li"
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("menu"))
	h.Key("down").Sleep(demo.Hold(400 * time.Millisecond))
	h.Key("enter").Wait("topics: go, tui, bubble tea, lipgloss-v2").WaitNot("lipgloss-table")
	beat(700)

	// Left selects a tag, and enter edits it in its place.
	h.Key("left").Wait("enter edit").Sleep(demo.Hold(300 * time.Millisecond))
	h.Key("left").Sleep(demo.Hold(500 * time.Millisecond))
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("selected"))
	h.Key("enter").Wait("topics: go, tui, lipgloss-v2")
	beat(400)
	h.Key("backspace", reel.Repeat(4), reel.Delay(90*time.Millisecond)).Type("tea").Key("enter")
	h.Wait("topics: go, tui, bubbletea, lipgloss-v2").WaitNot("can't have spaces")
	beat(700)

	// Someone who's there already isn't added twice.
	h.Key("tab").Wait("Reviewers")
	typing("ana")
	h.Key("enter").Wait(`"ana" is already added`)
	beat(700)
	typing("to")
	h.Wait("infra")
	beat(400)
	h.Key("enter").Wait("5/5 max")
	typing("m")
	h.Wait("no more than 5")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("full"))

	// A click on the mark removes a tag.
	h.Locate(reel.Contains("raj ×")).Offset(4, 0).LeftClick()
	h.Wait("reviewers: ana, li, sofia, tom")
	beat(900)
	h.Key("enter").Wait("reviewers: saved 4")
	beat(900)

	h.Key("ctrl+c")
	h.WaitFinished()
}
