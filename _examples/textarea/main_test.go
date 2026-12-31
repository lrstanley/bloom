// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

func TestTextArea(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("textarea", 76, 30, effects.Mouse())...)
	demo.ResizeInBand(t, h)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := reel.Delay(demo.Hold(45 * time.Millisecond))
	h.Wait("Commit message").Wait("Anything the reviewer should know")
	beat(700)

	// The commit message grows from 4 rows to 6 as text is typed. Then it
	// scrolls, with its scrollbar on the border.
	h.Type("fix(router): keep the trailing slash", typed).Key("enter").Key("enter")
	h.Type("The matcher trimmed the slash before comparing, so /api/ and /api "+
		"hit different handlers. Compare cleaned paths and redirect once.", typed).Wait("168/500")
	h.Key("enter").Type("Fixes the flaky router test.", typed).Wait("197/500")
	h.Key("enter").Type("Refs: #4211", typed).Wait("209/500").WaitNot("fix(router)")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("scrolled"))

	// Up moves by the rows the lines wrap to, and scrolls back to the top.
	for range 6 {
		h.Key("up")
		beat(120)
	}
	h.Wait("fix(router)")
	beat(500)
	h.Key("alt+enter").Wait("message: submitted")
	beat(700)

	// The caret is on the first row, so up brings back the messages from
	// before. Down from the last row goes forward again, to the text that was
	// in the area.
	h.Key("up").Wait("match a trailing wildcard")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("history"))
	for range 4 { // up its 4 rows, and then to the message before
		h.Key("up")
		beat(150)
	}
	h.Wait("explain how routes")
	beat(700)
	h.Key("down").Wait("match a trailing wildcard")
	beat(400)
	h.Key("down").Wait("Refs: #4211")
	beat(700)

	// The notes grow from one row, in their filled well.
	h.Key("tab").Type("Ran the router suite 200 times without a flake.", typed)
	h.Key("enter").Type("Needs a note in the changelog.", typed).Wait("notes: 2 lines")
	beat(700)

	// A long paste becomes a chip, while the value has all of its lines. The
	// caret steps over it. Ctrl+o opens it, and undo folds it again.
	h.Key("enter").Type("Before: ", typed)
	h.Paste(strings.Repeat("--- FAIL: TestRouter/trailing_slash (0.00s)\n", 24)).Wait("Pasted").Wait("notes: 27 lines")
	beat(900)
	h.Key("left")
	beat(350)
	h.Key("right")
	beat(350)
	h.Key("ctrl+o").Wait("--- FAIL")
	beat(900)
	h.Key("ctrl+z").Wait("Pasted")
	beat(700)

	// A file attached is a chip too. The program finds it again on submit.
	h.Type(" See ", typed).Key("ctrl+t").Wait("trace.json")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("chips"))
	h.Key("alt+enter").Wait("notes: 48 KB attached")
	beat(900)
	h.Key("backspace").WaitNot("trace.json")
	beat(500)
	h.Key("ctrl+u").WaitNot("Pasted").Key("backspace").Wait("notes: 2 lines")
	beat(500)

	// The lines of the hosts file scroll sideways rather than wrap.
	h.Locate(reel.Contains("db.internal.example.com")).LeftClick()
	h.Key("end").Type(" postgres.internal.example.com", typed).Wait("db postgres.internal.example.com")
	beat(800)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("done"))

	// The area types "?", so the bar offers f1. It opens the list of every
	// key, including the area's.
	h.Key("f1").Wait("undo")
	beat(1500)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("help"))
	h.Key("esc").WaitNot("undo")
	beat(500)

	// On a smaller screen, the areas get narrower, and their captions are
	// cut and then dropped. Then each area shrinks, starting with the last,
	// to its frame and a row of text, and keeps the caret in view.
	h.Resize(54, 22).Wait("in the app…")
	beat(700)
	h.Resize(48, 16).WaitNot("line numbers")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("small"))
	h.Resize(76, 30).Wait("line numbers")
	beat(700)

	h.Key("ctrl+c")
	h.WaitFinished()
}
