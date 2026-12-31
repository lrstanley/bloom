// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/petals/media/fig/fonts"
	"getsteep.dev/steep"
)

func TestFonts(t *testing.T) {
	t.Parallel()

	m := newModel()
	h := steep.NewHarness(t, m, demo.Options("fig-fonts", 110, 30)...)
	h.Wait("› standard").Wait("column paint").Sleep(demo.Hold(900 * time.Millisecond))

	// Show each of the paints on the standard font.
	for _, p := range m.st.paints[1:] {
		h.Key("right").Wait(p.name + " paint").Sleep(demo.Hold(450 * time.Millisecond))
	}
	// Go back to the paint that colors each glyph on its own.
	for range 4 {
		h.Key("left").Sleep(demo.Hold(120 * time.Millisecond))
	}
	h.Wait("glyph paint").Sleep(demo.Hold(300 * time.Millisecond))

	// Show every font in turn, each revealed a glyph at a time as it is
	// picked, until the standard font comes around again.
	for i := range fonts.Names {
		name := fonts.Names[(standard+1+i)%len(fonts.Names)]
		h.Key("down").Wait("› " + name).Sleep(demo.Hold(380 * time.Millisecond))
	}

	// On the standard font again, show the paint that fills letters in.
	h.Wait("› standard").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("right").Key("right").Key("right").Key("right").Wait("filled paint").Sleep(700 * time.Millisecond)
	h.WaitSettle().AssertSnapshot()

	h.Key("up").Wait("› smslant").Sleep(demo.Hold(600 * time.Millisecond))
	h.Key("q")
	h.WaitFinished()
	if m.font != standard-1 || m.paint != len(m.st.paints)-1 {
		t.Fatalf("font %d, paint %d, want %d and %d", m.font, m.paint, standard-1, len(m.st.paints)-1)
	}
}
