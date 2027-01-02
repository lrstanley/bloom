// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package columns

import (
	"math"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code"
	"github.com/charmbracelet/x/ansi"
)

const text = "\tplain\n❤️ab\n\n\x1b[31m世界\t❤️.\nif a {\n\tb❤️\n}\n" +
	"a line that is a lot wider than the view\n🇺🇸\u200b👨‍👩‍👧‍👦!"

// TestColumns checks that the columns are those of the buffer, where both measure the same way.
func TestColumns(t *testing.T) {
	t.Parallel()
	for _, wrap := range []bool{false, true} {
		v := code.New(text).Wrap(wrap).Folding(true)
		ui := bloom.New(bloom.WithWidthMethod(ansi.GraphemeWidth))
		ui.Render(20, 6, v)
		v.Fold(4)
		v.ScrollTo(bloom.ViewportPos{Line: 1, X: 3})
		ui.Render(20, 6, v)
		buf, c := v.Buffer(), Of(v, ui.Frame())
		for line := range buf.Len() {
			for col := range len(buf.Text(line)) + 1 {
				p := bloom.Pos{Line: line, Col: col}
				if got, want := c.Column(p), buf.Column(p); got != want {
					t.Errorf("wrap %v: %v is at column %d, want %d", wrap, p, got, want)
				}
			}
			for _, col := range []int{-1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 12, 30, 90, math.MaxInt} {
				if got, want := c.At(line, col), buf.AtColumn(line, col); got != want {
					t.Errorf("wrap %v: column %d of line %d is %v, want %v", wrap, col, line, got, want)
				}
			}
		}
	}
}

func TestMethod(t *testing.T) {
	t.Parallel()
	v, ui := code.New("❤️ab"), bloom.New()
	at := bloom.Pos{Col: len("❤️")}
	if c := Of(v, nil); c.Column(at) != 2 || c.At(0, 2) != at {
		t.Error("before the first frame, they aren't those of the buffer")
	}
	ui.Render(20, 3, v)
	if c := Of(v, ui.Frame()); c.Column(at) != 1 || c.At(0, 1) != at {
		t.Errorf("the emoji is %d cells wide, and column 1 is %v", c.Column(at), c.At(0, 1))
	}
}
