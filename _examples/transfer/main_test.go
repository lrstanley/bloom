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

func TestTransfer(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("transfer", 90, 22, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	press := func(ks ...string) {
		for _, k := range ks {
			h.Key(k).Sleep(demo.Hold(250 * time.Millisecond))
		}
	}
	h.Wait("Runs in this order").Wait("0/11")
	beat(800)

	// Mark a few, and move them across.
	press("space", "down", "down", "space")
	h.Wait("2/11")
	beat(400)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("marked"))
	h.Key("right").Wait("formatters: trim-space, goimports, gofumpt, golines, biome")
	beat(800)

	// Move one of the chosen up.
	h.Key("tab").Wait("reorder")
	press("alt+up", "alt+up")
	h.Wait("trim-space, golines, goimports, gofumpt, biome")
	beat(600)

	// Filter one side, then move all that it shows.
	h.Key("shift+tab").Wait("add all")
	h.Key("/").Type("fmt", reel.Delay(120*time.Millisecond)).WaitNot("stylua").Wait("3 of 9")
	beat(500)
	h.Key("enter").Key("shift+right").Wait("rustfmt, shfmt, yamlfmt")
	beat(600)
	h.Key("esc").Wait("stylua")

	// The mouse marks and moves too, but what's required stays.
	h.Locate(reel.Contains("ruff")).LeftClick().Wait("1/6")
	beat(300)
	h.Locate(reel.Contains(" >  ")).LeftClick().Wait("0/9")
	beat(500)
	h.Locate(reel.Contains(" << ")).LeftClick().Wait("0/13").Wait("0/1")
	beat(900)

	// The languages keep their order and headings on both sides.
	h.Locate(reel.Contains("Languages")).LeftClick().Wait("Systems")
	beat(500)
	h.Locate(reel.Contains("Rust")).LeftClick().Wait("1/14")
	h.Key("right").Wait("languages: Go, Rust, Bash")
	beat(600)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("groups"))

	h.Resize(46, 26).Wait("↓↓")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("stacked"))

	h.Key("ctrl+c")
	h.WaitFinished()
}
