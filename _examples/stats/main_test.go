// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/snapshot"
)

func TestStats(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("stats", 96, 16)...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) {
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name), snapshot.WithSpinners(true))
	}
	h.Wait("up to Mar 22 · outlined")
	shot("outlined")
	beat(1200)

	// The digits that change roll over.
	for _, day := range []string{"Mar 23", "Mar 24", "Mar 25"} {
		h.Key("right").Wait("up to " + day).WaitSettle()
		beat(500)
	}
	h.Key("f").Wait("filled")
	shot("filled")
	beat(1500)
	h.Key("f").Wait("bare")
	shot("bare")
	beat(1500)
	h.Key("f").Wait("outlined")

	// In less room, there are fewer columns, and then smaller tiles.
	h.Resize(60, 16)
	shot("narrow")
	beat(1500)
	h.Resize(96, 10)
	shot("low")
	beat(1000)
	h.Resize(96, 6)
	shot("lower")
	beat(1500)
	h.Resize(96, 16).Wait("30 days")
	beat(800)

	h.Key("q")
	h.WaitFinished()
}
