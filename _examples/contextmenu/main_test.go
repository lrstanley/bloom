// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"regexp"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/vt"
)

func TestContextMenu(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("contextmenu", 64, 16, effects.Mouse())...)
	h.Wait("right click a file").Sleep(demo.Hold(600 * time.Millisecond))

	hold := func(d time.Duration) { h.Sleep(demo.Hold(d)) }
	hover := func(text string) {
		h.Locate(reel.Contains(text)).Hover().Wait("▎ " + text) // the highlight follows
		hold(250 * time.Millisecond)
	}
	click := func(text string) { h.Locate(reel.Contains(text)).LeftClick() }

	// The list's border is row 0, so view.go is on row 3. Its menu opens at
	// the pointer.
	h.RightClick(8, 3).Wait("Duplicate")
	hover("Open")
	hover("Duplicate")
	click("Duplicate")
	h.Wait("duplicated view.go").Wait("view copy.go").WaitNot("Copy path")
	hold(500 * time.Millisecond)

	// Near the right edge, the menu of the empty space opens to the left of
	// the pointer and above it. Its submenu opens once the pointer rests on
	// its item.
	h.RightClick(58, 13).Wait("New file")
	hover("New file")
	click("New file")
	h.Wait("created untitled-1.txt").WaitNot("New file")
	hold(500 * time.Millisecond)
	h.RightClick(58, 13).Wait("Sort by")
	hover("Sort by")
	h.Wait("Type")
	hover("Name")
	h.WaitSettle().AssertSnapshot()
	click("Name")
	h.Wait("sorted by name").WaitNot("New file")
	hold(500 * time.Millisecond)

	// go.mod sorts to row 1. A right click on another file while a menu is
	// open moves the menu there.
	h.RightClick(10, 5).Wait("selected untitled-1.txt").Wait("Copy path")
	hold(400 * time.Millisecond)
	h.RightClick(50, 1).Wait("selected go.mod").WaitFor(reel.Matches(regexp.MustCompile(`go\.mod .* Open `)))
	for _, item := range []string{"Open", "Duplicate", "Copy path", "◇ Rename", "Delete"} {
		hover(item)
	}
	h.WaitSettle().AssertSnapshot()
	click("Delete")
	h.Wait("deleted go.mod").WaitNot("Copy path")
	hold(500 * time.Millisecond)

	// Typing finds an item, and enter picks it. Escape closes a menu without
	// running anything.
	h.RightClick(8, 2).Wait("Copy path")
	h.Type("co").Key("enter").Wait("copied ~/project/").WaitNot("Copy path")
	hold(500 * time.Millisecond)
	h.RightClick(8, 2).Wait("Copy path")
	h.Key("esc").WaitNot("Copy path")
	hold(600 * time.Millisecond)

	// A click outside a menu closes it and still selects the file under the
	// pointer, although the menu is gone before the button is released.
	h.RightClick(30, 2).Wait("Copy path")
	hold(400 * time.Millisecond)
	h.Mouse(vt.MousePress, vt.MouseLeft, 10, 6).WaitNot("Copy path")
	h.Mouse(vt.MouseRelease, vt.MouseLeft, 10, 6).Wait("selected view copy.go")
	hold(600 * time.Millisecond)

	h.Key("q")
	h.WaitFinished()
}
