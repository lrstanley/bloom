// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"slices"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/bloom/_examples/internal/project"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

func TestFinder(t *testing.T) {
	t.Parallel()

	m := newModel(project.Large(), false, false)
	h := steep.NewHarness(t, m, demo.Options("finder", 110, 28, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typing := func(s string) { h.Type(s, reel.Delay(130*time.Millisecond)) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name))
	}

	// Files show while the rest are still being read, and typing finds those there are.
	h.Wait("scanning")
	beat(500)
	typing("lyrst")
	h.Wait("layer/stack.go").WaitNot("scanning").Wait("return top, true")
	shot("found")
	beat(1200)

	// What .gitignore ignores isn't found, unless it's asked for.
	h.Key("esc")
	typing("stack.js")
	h.Wait("No matches")
	beat(700)
	h.Key("alt+i").Wait("Find file · with ignored").Wait("node_modules/vite/stack.js").WaitNot("scanning")
	shot("ignored")
	beat(1200)
	h.Key("alt+i").WaitNot("with ignored").WaitNot("scanning")
	h.Key("esc")
	typing("lyrst")
	h.Wait("return top, true")

	// Marks stay while another query finds more.
	h.Key("tab").Wait("1 marked")
	beat(600)
	h.Key("esc")
	typing("serve logger")
	h.Wait("type Logger struct")
	beat(600)
	h.Key("tab").Wait("2 marked")
	shot("marked")
	beat(900)

	// The mouse goes to a result, and the wheel moves on.
	h.Locate(reel.Contains("serve/testdata/start/logger.go")).LeftClick()
	beat(900)

	// Without the preview, and with the query at the bottom.
	h.Key("ctrl+o").WaitNot("type Logger struct")
	beat(700)
	h.Key("ctrl+r")
	shot("reverse")
	beat(1200)
	h.Key("ctrl+r").Key("ctrl+o").Wait("type Logger struct")
	beat(900)

	h.Key("enter")
	h.WaitFinished()
	picked := []string{m.picked[0].Text, m.picked[1].Text}
	if want := []string{"layer/stack.go", "server/logger.go"}; len(m.picked) != 2 || !slices.Equal(picked, want) {
		t.Errorf("picked %q, want %q", picked, want)
	}
}

func TestInline(t *testing.T) {
	t.Parallel()

	m := newModel(project.Large(), true, false)
	h := steep.NewHarness(t, m, demo.Options("finder-inline", 72, 12)...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("scanning").WaitNot("scanning")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("all"))
	beat(700)
	h.Type("apcol", reel.Delay(130*time.Millisecond)).Wait("api/color.go")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("found"))
	beat(1000)
	h.Key("down")
	beat(500)
	h.Key("enter")
	h.WaitFinished()
	if len(m.picked) != 1 || m.picked[0].Text != "web/api/color.go" {
		t.Errorf("picked %v", m.picked)
	}
}
