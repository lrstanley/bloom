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

func TestRatings(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("ratings", 66, 17, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	// The dots are characters that spinners are made of.
	spinners := snapshot.WithSpinners(true)
	h.Wait("everyone").Wait("not rated")
	beat(800)

	// The stars fill up to the pointer, and a click picks that score.
	stars := h.Locate(reel.Contains("☆☆☆☆☆ not rated"))
	for x, word := range []string{"undrinkable", "weak", "decent", "good", "outstanding"} {
		stars.Offset(x, 0).Hover()
		h.Wait(word)
		beat(250)
	}
	stars.Offset(3, 0).Hover()
	h.Wait("good")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("preview"), spinners)
	beat(400)
	stars.Offset(3, 0).LeftClick()
	h.Wait("(1,284)")
	beat(700)

	// The space before a star is for half of it.
	half := h.Locate(reel.Contains("☆ ☆ ☆ ☆ ☆"))
	for x := 4; x <= 7; x++ {
		half.Offset(x, 0).Hover()
		beat(200)
	}
	h.Wait("★ ★ ★ ★ ½ 4.5")
	half.Offset(7, 0).LeftClick()
	h.Wait("(8)")
	beat(700)

	// The keys step, or pick a score by its digit.
	h.Key("tab")
	beat(300)
	for _, want := range []string{"♥♡♡♡♡ 1", "♥♥♡♡♡ 2", "♥♥♥♡♡ 3"} {
		h.Key("right").Wait(want)
		beat(250)
	}
	h.Key("tab").Key("4").Wait("●●●●○ 4")
	beat(500)
	h.Key("tab").Key("2").Wait("■■□□□ 2")
	beat(400)
	h.Key("0").Wait("□□□□□ 0")
	beat(300)
	h.Key("3").Wait("■■■□□ 3")
	beat(700)

	h.Key("enter").Wait("you, submitted")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("submitted"), spinners)
	beat(1200)

	h.Key("q")
	h.WaitFinished()
}
