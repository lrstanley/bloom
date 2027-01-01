// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"unicode"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// frame is the screen at one point in time. It's a [uv.Screen], for an [Emulator] to draw on.
type frame struct {
	w, h  int
	cells []uv.Cell // row after row
	rows  []uint64  // the n of the frame that each row last changed in
	state State
	n     uint64 // counts those of a run
	// unselect is how many selections there were by when the one of those changed its text.
	unselect uint64
}

// resize sets the size. What's in the cells is of no use then.
func (f *frame) resize(w, h int) {
	if f.w == w && f.h == h {
		return
	}
	f.w, f.h = w, h
	if n := w * h; cap(f.cells) < n {
		f.cells = make([]uv.Cell, n)
	} else {
		clear(f.cells[n:cap(f.cells)]) // of texts that aren't shown anymore
		f.cells = f.cells[:n]
	}
}

// compare finds which rows aren't what they were in last, the frame before this one.
func (f *frame) compare(last *frame) {
	f.rows = slices.Grow(f.rows[:0], f.h)[:f.h]
	known := last != nil && last.w == f.w && last.h == f.h && len(last.rows) == f.h
	for y := range f.rows {
		if known && slices.EqualFunc(f.row(y), last.row(y), sameCell) {
			f.rows[y] = last.rows[y]
		} else {
			f.rows[y] = f.n
		}
	}
}

// sameCell reports whether two cells are known to look the same.
func sameCell(a, b uv.Cell) bool {
	return a.Content == b.Content && a.Width == b.Width && a.Style.Attrs == b.Style.Attrs && a.Style.Underline == b.Style.Underline &&
		sameColor(a.Style.Fg, b.Style.Fg) && sameColor(a.Style.Bg, b.Style.Bg) && sameColor(a.Style.UnderlineColor, b.Style.UnderlineColor) &&
		a.Link == b.Link
}

// sameColor reports whether two colors are known to be the same. Those that an emulator has of
// its own may not be comparable.
func sameColor(a, b color.Color) bool {
	switch a.(type) {
	case nil, color.RGBA, color.NRGBA, color.RGBA64, color.NRGBA64, ansi.BasicColor, ansi.IndexedColor, ansi.RGBColor:
		return a == b
	}
	return false
}

// Bounds implements [uv.Screen].
func (f *frame) Bounds() uv.Rectangle { return image.Rect(0, 0, f.w, f.h) }

// WidthMethod implements [uv.Screen].
func (f *frame) WidthMethod() uv.WidthMethod { return ansi.GraphemeWidth }

// CellAt implements [uv.Screen].
func (f *frame) CellAt(x, y int) *uv.Cell {
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		return nil
	}
	return &f.cells[y*f.w+x]
}

// SetCell implements [uv.Screen].
func (f *frame) SetCell(x, y int, c *uv.Cell) {
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		return
	}
	at := &f.cells[y*f.w+x]
	if c == nil {
		*at = uv.EmptyCell
		return
	}
	if *at = *c; strings.ContainsFunc(c.Content, unicode.IsControl) {
		at.Content = " " // no terminal shows it, and one could act on it
	}
	for i := 1; i < c.Width && x+i < f.w; i++ {
		f.cells[y*f.w+x+i] = uv.Cell{} // it's of the wide one
	}
}

// row returns the cells of a row.
func (f *frame) row(y int) []uv.Cell {
	if y < 0 || y >= f.h {
		return nil
	}
	return f.cells[y*f.w : (y+1)*f.w]
}

// text returns the text of a row, between two columns that are included.
func (f *frame) text(y, from, to int) string {
	var b strings.Builder
	row := f.row(y)
	for x := max(from, 0); x <= to && x < len(row); x++ {
		switch c := &row[x]; {
		case c.Content != "":
			b.WriteString(c.Content)
		case c.Width != 0:
			b.WriteByte(' ')
		}
	}
	return b.String()
}
