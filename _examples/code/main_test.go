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
	"getsteep.dev/steep/reel/vt"
	"getsteep.dev/steep/snapshot"
)

func TestCode(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(false).samples(), demo.Options("code", 120, 40, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	click := func(label string) { h.Locate(reel.Contains(label)).LeftClick(); beat(500) }
	slowly := reel.Delay(demo.Hold(90 * time.Millisecond))
	shot := func(name string) {
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("package server")
	beat(1000)
	h.WaitSettle().AssertSnapshot(snapshot.WithSpinners(true))

	// A completion, taken from the words in the text.
	h.Key("ctrl+g").Type("36", slowly).Key("enter")
	beat(400)
	h.Key("end").Key("enter").Type("func setup() {", slowly).Key("enter").Type("s.reg := newServ", slowly)
	beat(400)
	h.Key("esc").Key("enter").Type("s.creat", slowly).Wait("  createExport  ") // in the menu, as the text has it too
	beat(900)
	shot("completions")
	h.Key("tab")
	beat(500)
	for range 16 {
		h.Key("ctrl+z")
	}

	// Folds, and the problems in them.
	h.Key("alt+0").Wait("⋯")
	beat(900)
	h.Key("f8")
	beat(900)
	shot("folds")
	click("Messages below")
	h.Wait("└ a closed queue")
	beat(1200)
	click("Messages below")
	h.Key("alt+=")
	click("Coverage")
	click("over ")
	beat(700)
	shot("beside the lines")
	click(" line ")
	click("Coverage")
	click("beside")
	for _, name := range []string{"glint", "crayon", "chroma"} {
		click(name)
	}

	// The keys of vim.
	click("vim")
	h.Key("f6").Wait("NORMAL")
	h.Type("gg", slowly).Type("Vjj", slowly).Wait("V-LINE")
	beat(700)
	h.Type(":", slowly).Type("s/net/web/", slowly)
	beat(700)
	shot("vim")
	h.Key("esc").Key("esc")

	// A log of 100,000 lines, whose errors are marked on the map.
	click("server.log")
	h.Wait("14:00:00.000")
	beat(600)
	click("✗") // goes to the first error the sign stands for
	h.Wait("ERROR POST")
	beat(900)
	shot("log")
	click("half-block")
	click("All of the text")
	shot("lines")
	click("All of the text")
	click("marks")
	shot("marks")
	click("braille")

	// Nothing in a file reaches the terminal.
	click("suspicious.sh")
	h.Wait("^[[2J")
	click("Whitespace")
	beat(1500)
	shot("suspicious")

	click("Whitespace")

	// A language of the program's own, with an assistant in the program.
	click("alerts.rules")
	h.Wait("alert")
	beat(900)
	shot("rules")

	// The program also says what a name is while the mouse rests on it.
	h.Locate(reel.Contains("disk.used")).Hover().Wait("How much of the disk")
	beat(900)
	shot("hover")

	// The theme under the cursor is the one on screen.
	h.Key("f7").Wait(" themes")
	for range 6 {
		h.Key("up")
		beat(250)
	}
	h.Type("/", slowly).Type("gruvbox l", slowly).Wait("5 of ")
	beat(900)
	shot("themes")
	h.Key("esc").Type("/", slowly).Type("tokyonight", slowly).Key("enter")
	beat(500)
	click("Options")

	// Scrolling moves the caret, and the first lines of what's around it stay.
	click("modeless")
	click("server.go")
	h.Wait("package server")
	for range 9 {
		h.Wheel(vt.MouseWheelDown, 50, 20)
		beat(120)
	}
	beat(700)
	shot("scrolled")

	h.Key("ctrl+q")
	h.WaitFinished()
}
