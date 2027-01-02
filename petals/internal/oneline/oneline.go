// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package oneline scrolls an input that has one line of text.
package oneline

import (
	"bloomfx.dev/petals/input/textedit"

	"github.com/charmbracelet/x/ansi"
)

// Scroll returns the column that the text of ed is scrolled to in w cells. That's
// x, where it was left, moved as little as possible to bring the caret into sight.
// It's never past the end of the text, which matters after the text is set or the
// input is resized.
func Scroll(ed *textedit.Model, x, w int, method ansi.Method) int {
	line := ed.Line(0)
	end := method.StringWidth(line) + 1 // one more, for the caret's cell past the text
	caret := method.StringWidth(line[:min(ed.Cursor().Col, len(line))])
	w = max(w, 1)
	switch {
	case end <= w:
		x = 0
	case caret < x:
		x = caret
	case caret >= x+w:
		x = caret - w + 1
	}
	return min(x, max(end-w, 0))
}
