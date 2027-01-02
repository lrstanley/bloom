// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package columns finds the column of its line that a character is drawn at, and the
// other way around, as the terminal measures them.
package columns

import (
	"image"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code"
)

// Columns are the columns of a text. They're only good until the text changes.
type Columns struct {
	view  *code.View
	buf   *bloom.Buffer
	vp    bloom.ViewportView
	shown bool // vp is set
	wraps bool
	left  int // the cell that lines start at
}

// Of returns the columns of the text of v, which f shows.
//
// Only the frame knows how the terminal measures text. Before the first one, and for a line
// that's in a closed fold or that wraps, they're measured with [ansi.GraphemeWidth], as those
// of a [bloom.Buffer] are.
//
// [ansi.GraphemeWidth]: https://pkg.go.dev/github.com/charmbracelet/x/ansi#GraphemeWidth
func Of(v *code.View, f *bloom.Frame) Columns {
	c := Columns{view: v, buf: v.Buffer(), wraps: v.Wraps()}
	if c.vp, c.shown = v.Viewport(f); c.shown {
		at, _ := c.vp.CellOf(bloom.Pos{})
		c.left = at.X
	}
	return c
}

// Column returns the column that p is drawn at, as [bloom.Buffer.Column] does.
func (c *Columns) Column(p bloom.Pos) int {
	p = c.buf.Clamp(p)
	if !c.whole(p.Line) {
		return c.buf.Column(p)
	}
	at, _ := c.vp.CellOf(p)
	return at.X - c.left
}

// At returns the character at a column of line, as [bloom.Buffer.AtColumn] does.
func (c *Columns) At(line, column int) bloom.Pos {
	p := c.buf.Clamp(bloom.Pos{Line: line})
	if !c.whole(p.Line) {
		return c.buf.AtColumn(p.Line, column)
	}
	at, _ := c.vp.CellOf(p)
	// A column can be past the end of every line.
	return c.vp.PosAt(at.Add(image.Pt(min(max(column, 0), math.MaxInt32), 0)))
}

// whole reports whether the frame can show all of a line on one row.
func (c *Columns) whole(line int) bool {
	if !c.shown {
		return false
	}
	if f, ok := c.view.FoldedAt(line); ok && line > f.From {
		return false
	}
	if !c.wraps {
		return true
	}
	from, _ := c.vp.CellOf(bloom.Pos{Line: line})
	to, _ := c.vp.CellOf(bloom.Pos{Line: line, Col: len(c.buf.Text(line))})
	return from.Y == to.Y && to.X-from.X < c.vp.Width
}
