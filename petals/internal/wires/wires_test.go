// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package wires

import "testing"

func TestGlyph(t *testing.T) {
	t.Parallel()
	for w := Ways(1); w <= Across|Along; w++ {
		if g := w.Glyph(); g == "" || g == " " || g == w.Heavy() {
			t.Errorf("%04b is %q, and heavy %q", w, g, w.Heavy())
		}
	}
	if got := (Up | Right).Glyph() + (Left | Right).Glyph() + (Down | Left).Glyph(); got != "╰─╮" {
		t.Errorf("a line that goes down is %q", got)
	}
	if got := (Up | Right).Heavy() + (Left | Right).Heavy() + (Down | Left).Heavy(); got != "┗━┓" {
		t.Errorf("a thick one is %q", got)
	}
}
