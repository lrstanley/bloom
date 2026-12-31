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

func TestTransitions(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("transitions", 124, 34)...)

	// Wait for one full loop: in, held, and out again.
	h.Wait("Ease: Slide with OutBack").Wait("t = 1.00").Sleep(demo.Hold(300 * time.Millisecond))
	h.Wait("t = 0.00").Sleep(demo.Hold(300 * time.Millisecond))
	h.Wait("t = 1.00")

	// When paused, the gallery settles fully shown, so it is the same
	// every time.
	h.Key("space").Wait("t = 1.00").Sleep(500 * time.Millisecond)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("gallery"))

	// The iris opens from its button, then closes again.
	h.Key("d").Wait("Opened by an iris").Sleep(900 * time.Millisecond)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("iris"))
	h.Key("esc").WaitNot("Opened by an iris").Sleep(700 * time.Millisecond)

	h.Key("u").Wait("Opened by unfolding").Sleep(900 * time.Millisecond)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("unfold"))
	h.Key("esc").WaitNot("Opened by unfolding").Sleep(demo.Hold(700 * time.Millisecond))

	h.Key("q")
	h.WaitFinished()
}
