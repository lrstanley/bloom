// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"runtime"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/petals/media/terminal"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

func TestTerminal(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("it runs sh")
	}

	m := newModel("sh", terminal.Exec("sh").Env("PS1=$ ", "ENV="))
	t.Cleanup(m.Close)
	h := steep.NewHarness(t, m, demo.Options("terminal", 100, 26, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	run := func(s string) {
		h.Type(s, reel.Delay(demo.Hold(30*time.Millisecond))).Key("enter")
		beat(500)
	}

	// The tab and the border show what the program says about itself.
	h.Wait("$")
	run(`for i in 1 2 3 4 5 6; do printf "\033[3${i}mcolor $i\033[m  \033[4${i};30m on $i \033[m\n"; done`)
	h.Wait("color 6")
	run(`printf '\033]2;build\007\033]9;4;1;60\007'`)
	h.Wait("build 60%")
	shot("working")
	beat(900)

	// A second tab, and back.
	h.Key("alt+t").Wait("sh ×")
	run("seq 100")
	h.Wait("100")
	h.Key("shift+pgup").Wait("↑ 20")
	beat(700)
	h.Key(`ctrl+\`).Wait("type").Key("k").Key("k").Wait("↑ 22")
	shot("scrolled")
	beat(700)
	h.Key("enter").Key("ctrl+pgup").Wait("color 6")
	beat(600)

	// It says how the program ended, unless that was well.
	run("exit 3")
	h.Wait("exit code 3")
	shot("ended")
	beat(900)
	h.Locate(reel.Contains("enter restart")).LeftClick()
	h.WaitNot("exit code 3").Wait("$")
	run("exit")
	h.Wait("│79 ")
	h.Key("alt+w").WaitFinished()
}
