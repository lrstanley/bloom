// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cells

import (
	"bloomfx.dev/petals/internal/fit"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Brush draws cells, at places from the top left of an area. What's outside of it isn't drawn.
type Brush struct {
	Method ansi.Method

	cell uv.Cell // one for all, because it escapes
}

// Put draws a glyph that's width cells wide.
func (b *Brush) Put(scr uv.Screen, in uv.Rectangle, x, y int, glyph string, width int, st uv.Style) {
	if x < 0 || in.Min.X+x+width > in.Max.X || y < 0 || in.Min.Y+y >= in.Max.Y {
		return
	}
	b.cell = uv.Cell{Content: glyph, Width: width, Style: st}
	scr.SetCell(in.Min.X+x, in.Min.Y+y, &b.cell)
}

// Text draws s in at most w cells.
func (b *Brush) Text(scr uv.Screen, in uv.Rectangle, x, y, w int, s string, st uv.Style) {
	if w <= 0 {
		return
	}
	if b.Method.StringWidth(s) > w {
		s = fit.Clip(s, w, "…", b.Method)
	}
	at := 0
	for s != "" {
		glyph, width := ansi.FirstGraphemeCluster(s, b.Method)
		s = s[len(glyph):]
		if width > 0 {
			b.Put(scr, in, x+at, y, glyph, width, st)
			at += width
		}
	}
}

// Onto returns st on the fill of a row.
func Onto(st, fill uv.Style) uv.Style {
	if fill.Attrs&uv.AttrReverse != 0 {
		// What's reversed is drawn in the color of its background.
		st.Bg, st.Fg = st.Fg, nil
		st.Attrs |= uv.AttrReverse
		return st
	}
	if st.Bg == nil {
		st.Bg = fill.Bg
	}
	return st
}

// Over returns st under a fill whose own colors win, such as that of a selection.
func Over(st uv.Style, fill *uv.Style) uv.Style {
	out := *fill
	if out.Fg == nil {
		out.Fg = st.Fg
		out.Attrs |= st.Attrs
	}
	return out
}
