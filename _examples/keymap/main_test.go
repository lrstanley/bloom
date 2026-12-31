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
	"getsteep.dev/steep/snapshot"
)

func TestKeymap(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("keymap", 96, 30)...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Bindings, innermost first").Wait("README.md").Sleep(demo.Hold(1200 * time.Millisecond))
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("files"))

	// Use the list's keys, then "g g". It is a sequence, so what comes next
	// is shown while it waits.
	h.Key("j").Key("j").Key("j")
	beat(500)
	h.Key("g").Wait("keys: g …").Wait("first").Sleep(demo.Hold(1100 * time.Millisecond))
	h.Key("g").WaitNot("keys: g").Sleep(demo.Hold(600 * time.Millisecond))

	// space f moves the focus to the filter, and the help panel follows.
	h.Key("space").Wait("keys: space …").Sleep(demo.Hold(1200 * time.Millisecond))
	h.Key("f").Wait("clear").Sleep(demo.Hold(700 * time.Millisecond))

	// The filter captures text, so q is typed. ctrl+u is active now,
	// and clears.
	h.Type("qo", reel.Delay(demo.Hold(120*time.Millisecond))).Wait("/ qo").Sleep(demo.Hold(700 * time.Millisecond))
	h.Key("ctrl+u").WaitNot("/ qo")
	h.Type("go", reel.Delay(demo.Hold(120*time.Millisecond))).Wait("/ go").Sleep(demo.Hold(900 * time.Millisecond))
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("filter"))
	h.Key("ctrl+u").Key("esc").WaitNot("clear")
	beat(500)

	// While the modal dialog is open, only its own keys and priority
	// ones work.
	h.Key("enter").Wait("Open ").Wait("(modal)").Sleep(max(demo.Hold(1400*time.Millisecond), 400*time.Millisecond))
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("dialog"))
	h.Key("esc").Wait("didn't open").WaitNot("Open README.md?").Sleep(demo.Hold(500 * time.Millisecond))

	// Draw keys another way, then in other glyphs. Then switch to another
	// keymap, which rebinds keys by ID, everywhere at once.
	h.Key("ctrl+l").Wait("brackets").Sleep(demo.Hold(1000 * time.Millisecond))
	h.Key("ctrl+g").Wait("symbols").Sleep(demo.Hold(1000 * time.Millisecond))
	h.Key("ctrl+k").Wait("keymap: emacs").Sleep(demo.Hold(1300 * time.Millisecond))
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("emacs"))
	h.Key("ctrl+n").Key("ctrl+n")
	beat(600)

	// In the emacs keymap, ctrl+x ctrl+c quits.
	h.Key("ctrl+x").Wait("keys: ⌃X …").Sleep(demo.Hold(1200 * time.Millisecond))
	h.Key("ctrl+c")
	h.WaitFinished()
}
