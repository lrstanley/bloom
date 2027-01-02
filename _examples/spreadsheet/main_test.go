// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/petals/collection/spreadsheet"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

func TestSpreadsheet(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel("sales-2026", sample()), demo.Options("spreadsheet", 110, 24, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		t.Helper()
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("288,050")
	shot("start")
	beat(1000)

	// The sum of what's selected.
	h.Key("down").Key("right")
	for _, k := range []string{"shift+right", "shift+right", "shift+down", "shift+down"} {
		h.Key(k)
		beat(150)
	}
	h.Wait("Σ 105,650")
	shot("selected")
	beat(1200)

	// Another number, which the totals follow.
	h.Key("esc").Key("left").Key("up")
	h.Type("21000").Wait("fx 21000")
	beat(500)
	h.Key("enter").Wait("299,950")
	beat(900)

	// A formula whose cells are picked with the arrows, and filled to the right.
	h.Locate(reel.Contains("Average")).LeftClick()
	h.Key("down").Type("Highest").Key("tab").Wait("B9")
	h.Type("=max(")
	h.Key("up").Key("up").Key("up").Wait("=max(B6")
	for range 4 {
		h.Key("shift+up")
		beat(120)
	}
	h.Wait("=max(B2:B6").Wait("→ 21,000")
	shot("formula")
	beat(1200)
	h.Key("enter").Key("up").Wait("=max(B2:B6)")
	for range 4 {
		h.Key("shift+right")
	}
	h.Key("ctrl+r").Wait("Σ 205,300")
	shot("filled")
	beat(1200)
	h.Key("ctrl+z").Key("ctrl+y").Key("esc")

	// A row in between, which the totals take in.
	h.Locate(reel.Contains("Online")).LeftClick()
	h.Key("alt+i").Type("Abroad").Key("tab").Wait("B6    fx")
	h.Type("5000").Key("enter").Wait("71,000")
	shot("inserted")
	beat(1200)
	h.Key("ctrl+z").Key("ctrl+z").Key("ctrl+z").Wait("66,000")
	beat(400)

	// The other looks.
	h.Key("alt+l").Wait("zebra")
	shot("zebra")
	beat(1000)
	h.Key("alt+l").Wait("borderless")
	shot("borderless")
	beat(1200)

	h.Key("ctrl+q")
	h.WaitFinished()
}

func TestRead(t *testing.T) {
	t.Parallel()
	name := filepath.Join(t.TempDir(), "a.csv")
	if err := os.WriteFile(name, []byte("a,1\nb,\"2\"\n=SUM(B1:B2)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := read(name)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Value(spreadsheet.At("A3")).String(); got != "3" {
		t.Errorf("the sum is %s", got)
	}
	if _, err = read(name + "x"); err == nil {
		t.Error("there's no error for a file that isn't there")
	}
}
