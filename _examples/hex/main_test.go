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

func TestHex(t *testing.T) {
	t.Parallel()

	data, parts := sample()
	h := steep.NewHarness(t, newModel("hello", data, parts), demo.Options("hex", 120, 30, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("magic · 0x0")
	shot("magic")
	beat(1200)

	// From part to part, with what the bytes there are as numbers.
	for _, part := range []string{"type", "machine", "entry"} {
		h.Key("]").Wait(part + " · 0x")
		beat(600)
	}
	h.Wait("4194480")
	h.Locate(reel.Contains("little endian")).LeftClick()
	h.Wait("big endian")
	beat(900)
	shot("big endian")
	h.Key("e").Wait("little endian")
	beat(400)

	// Among the characters, text is looked for.
	h.Key("tab").Key("/").Wait("find text")
	h.Type("hello").Wait("1 of 2")
	beat(900)
	shot("found")
	h.Key("enter").Key("n").Wait("2 of 2")
	beat(700)
	h.Key("esc")
	for range 4 {
		h.Key("shift+right")
		beat(120)
	}
	h.Wait("5 bytes from 0xf6")
	shot("selected")
	beat(800)
	h.Key("esc").Key("shift+tab")

	// Other ways to write the bytes.
	h.Key("o")
	shot("colors")
	beat(1000)
	h.Key("w").Wait("7f45 4c46")
	beat(700)
	h.Key("w").Wait("7f454c46")
	beat(700)
	h.Key("w").Key("w").Wait("7f 45 4c 46") // by 8, and each on its own again
	beat(400)
	h.Key("b").Wait("01101000 01100101")
	shot("binary")
	beat(1200)

	h.Key("q")
	h.WaitFinished()
}

func TestSections(t *testing.T) {
	t.Parallel()
	data, _ := sample()
	if got := len(sections(data)); got != len(header()) {
		t.Errorf("a program without sections has %d parts", got)
	}
	if got := sections([]byte("hello")); got != nil {
		t.Errorf("text has the parts %v", got)
	}
}
