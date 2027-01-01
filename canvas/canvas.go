// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package canvas holds the cell grids the layout engine composites. A
// [Canvas] is a grid of cells, which can be parsed from a styled string. A
// [Cache] keeps parsed canvases between frames, [Canvas.Blit] copies one onto
// a frame, and a [Surface] hands cells to effects.
//
// See the [documentation] for guides and examples. It is also available for
// LLMs and agents as [llms.txt].
//
// [documentation]: https://bloomfx.dev/
// [llms.txt]: https://bloomfx.dev/llms.txt
package canvas

import (
	"image"
	"image/color"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Canvas is a grid of terminal cells. The cells are stored in one slice, so
// that copying rows is a memmove.
type Canvas struct {
	w, h     int
	cells    []uv.Cell
	lines    []uv.Line // views into cells, one per row
	method   ansi.Method
	rendered string // the last Render
	ends     []int  // where each row ends in rendered, without its newline
	sgr      []byte // scratch for the escape sequences of a Render

	// The surfaces last returned by Region and Layer, and the layer's mask.
	region, layer Surface
	mask          []bool
}

var _ uv.Screen = (*Canvas)(nil)

// New returns a canvas of w×h blank cells, measuring graphemes with method.
func New(w, h int, method ansi.Method) *Canvas {
	c := &Canvas{method: method}
	c.Resize(w, h)
	return c
}

// Resize changes the size of the canvas, reusing its storage when it is big
// enough, and blanks every cell.
func (c *Canvas) Resize(w, h int) {
	w, h = max(w, 0), max(h, 0)
	if cap(c.cells) < w*h {
		c.cells = make([]uv.Cell, w*h)
	}
	c.cells = c.cells[:w*h]
	if c.w != w || c.h != h || len(c.lines) != h {
		c.w, c.h = w, h
		c.lines, c.ends = c.lines[:0], c.ends[:0]
		for y := range h {
			c.lines = append(c.lines, uv.Line(c.cells[y*w:(y+1)*w:(y+1)*w]))
		}
	}
	c.Clear()
}

// Clear blanks every cell.
func (c *Canvas) Clear() {
	for i := range c.cells {
		c.cells[i] = uv.EmptyCell
	}
}

// Width returns the number of columns.
func (c *Canvas) Width() int { return c.w }

// Height returns the number of rows.
func (c *Canvas) Height() int { return c.h }

// Bounds implements [uv.Screen].
func (c *Canvas) Bounds() image.Rectangle { return image.Rect(0, 0, c.w, c.h) }

// CellAt implements [uv.Screen]. It returns nil outside the canvas.
func (c *Canvas) CellAt(x, y int) *uv.Cell {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return nil
	}
	return &c.cells[y*c.w+x]
}

// SetCell implements [uv.Screen]. Overwriting part of a wide glyph blanks the
// rest of it, as [uv.Line.Set] does.
func (c *Canvas) SetCell(x, y int, cell *uv.Cell) {
	if y >= 0 && y < c.h {
		c.lines[y].Set(x, cell)
	}
}

// WidthMethod implements [uv.Screen].
func (c *Canvas) WidthMethod() uv.WidthMethod { return c.method }

// Render returns the canvas as a styled string, one line per row, as
// [uv.Lines.Render] does.
func (c *Canvas) Render() string { return c.render(nil) }

// RenderRows is [Canvas.Render] for a canvas that was rendered before, and of
// which only some rows changed since. changed reports which, by row, or is nil for all
// of them. The others are copied from the last result, which is far cheaper.
func (c *Canvas) RenderRows(changed []bool) string {
	if len(c.ends) != c.h || len(changed) != c.h {
		return c.render(nil)
	}
	return c.render(changed)
}

// render renders the rows of changed, or all of them if it's empty.
func (c *Canvas) render(changed []bool) string {
	var b strings.Builder
	b.Grow(len(c.rendered))
	all := len(changed) == 0
	if all {
		c.ends = append(c.ends[:0], make([]int, c.h)...)
	}
	start := 0 // of the row in the last result
	for y, l := range c.lines {
		if y > 0 {
			b.WriteByte('\n')
		}
		end := c.ends[y]
		if all || changed[y] {
			renderLine(&b, l, &c.sgr)
		} else {
			b.WriteString(c.rendered[start:end])
		}
		start, c.ends[y] = end+1, b.Len()
	}
	c.rendered = b.String()
	return c.rendered
}

// renderLine writes l to b, as [uv.Line.Render] would. The caller sizes b,
// which avoids growing and copying a new builder for each line.
func renderLine(b *strings.Builder, l uv.Line, sgr *[]byte) {
	var pen uv.Style
	var link uv.Link
	spaces := 0 // blanks not yet written, dropped at the end of the line
	for i := range l {
		c := &l[i]
		if c.Width == 0 && c.Content == "" {
			continue // the tail of a wide glyph
		}
		if c.Content == " " && c.Width == 1 && styleZero(&c.Style) && linkZero(&c.Link) {
			if !styleZero(&pen) {
				b.WriteString(ansi.ResetStyle)
				pen = uv.Style{}
			}
			if !linkZero(&link) {
				b.WriteString(ansi.ResetHyperlink())
				link = uv.Link{}
			}
			spaces++
			continue
		}
		for ; spaces > 0; spaces-- {
			b.WriteByte(' ')
		}
		if styleZero(&c.Style) && !styleZero(&pen) {
			b.WriteString(ansi.ResetStyle)
			pen = uv.Style{}
		}
		if !styleEqual(&c.Style, &pen) {
			*sgr = appendStyleDiff((*sgr)[:0], &pen, &c.Style)
			b.Write(*sgr)
			pen = c.Style
		}
		if c.Link != link && link.URL != "" {
			b.WriteString(ansi.ResetHyperlink())
			link = uv.Link{}
		}
		if c.Link != link {
			b.WriteString(ansi.SetHyperlink(c.Link.URL, c.Link.Params))
			link = c.Link
		}
		b.WriteString(c.Content)
	}
	for ; spaces > 0; spaces-- {
		b.WriteByte(' ')
	}
	if link.URL != "" {
		b.WriteString(ansi.ResetHyperlink())
	}
	if !styleZero(&pen) {
		b.WriteString(ansi.ResetStyle)
	}
}

// styleZero reports whether s has no style, as [uv.Style.IsZero] does. It
// checks each color for nil rather than comparing interfaces, which saves a
// noticeable amount of time over every cell of a frame.
func styleZero(s *uv.Style) bool {
	return s.Fg == nil && s.Bg == nil && s.UnderlineColor == nil && s.Underline == 0 && s.Attrs == 0
}

// linkZero reports whether l is no link, as [uv.Link.IsZero] does. IsZero
// compares the whole struct, which is measurably slower over every cell.
func linkZero(l *uv.Link) bool { return l.URL == "" && l.Params == "" }

// String returns the text of the canvas without styles, with trailing spaces
// trimmed from each line.
func (c *Canvas) String() string { return uv.Lines(c.lines).String() }

// Blit copies src onto c, with src's top-left cell at r.Min, and writes only
// inside clip. Cells of r that src does not cover are blanked.
//
// Cells without a background of their own keep the one already in c. Text
// drawn over a colored box therefore sits on the box's color, as it would
// inside a Lip Gloss style with a background.
//
// The canvas never holds half a glyph. A wide glyph cut by clip becomes
// blanks in its own style, and so does a wide glyph already in c that the
// copy cuts.
func (c *Canvas) Blit(src *Canvas, r, clip image.Rectangle) {
	area := r.Intersect(clip).Intersect(c.Bounds())
	if area.Empty() {
		return
	}
	at := r.Min
	for y := area.Min.Y; y < area.Max.Y; y++ {
		dst := c.lines[y]
		x0, x1 := area.Min.X, area.Max.X

		cutEdges(dst, x0, x1)
		var row uv.Line
		if y-at.Y < src.h {
			row = src.lines[y-at.Y]
		}
		copied := min(max(at.X+len(row), x0), x1)
		if !hasBg(dst[x0:x1]) {
			// Nothing beneath has a background to keep, so do a plain copy.
			if copied > x0 {
				copy(dst[x0:copied], row[x0-at.X:])
			}
			for x := copied; x < x1; x++ {
				dst[x] = uv.EmptyCell
			}
		} else {
			// A tail shows its lead's background, which is read before the
			// lead is overwritten.
			var under color.Color
			for x := x0; x < x1; x++ {
				if dst[x].Width > 0 {
					under = dst[x].Style.Bg
				}
				if x < copied {
					dst[x] = row[x-at.X]
				} else {
					dst[x] = uv.EmptyCell
				}
				if dst[x].Style.Bg == nil {
					dst[x].Style.Bg = under
				}
			}
		}
		fixEdges(dst, row, x0, x1, at.X)
	}
}

// Stretchable reports whether [Canvas.BlitStretched] can draw c at a larger
// size by repeating its column and row at mid. Typically, c is a Lip Gloss
// frame drawn around a middle at least two cells wide and tall, and mid is
// the middle's top-left cell.
//
// It is true if the column at mid.X is the same as the one after it, the row
// at mid.Y is the same as the one below it, and every glyph is one cell wide.
func (c *Canvas) Stretchable(mid image.Point) bool {
	if mid.X < 0 || mid.Y < 0 || mid.X+1 >= c.w || mid.Y+1 >= c.h {
		return false
	}
	for i := range c.cells {
		if c.cells[i].Width != 1 {
			return false
		}
	}
	for y := range c.h {
		if !cellSame(&c.lines[y][mid.X], &c.lines[y][mid.X+1]) {
			return false
		}
	}
	for x := range c.w {
		if !cellSame(&c.lines[mid.Y][x], &c.lines[mid.Y+1][x]) {
			return false
		}
	}
	return true
}

func cellSame(a, b *uv.Cell) bool {
	return a.Content == b.Content && a.Width == b.Width && styleEqual(&a.Style, &b.Style) &&
		a.Link.URL == b.Link.URL && a.Link.Params == b.Link.Params
}

// BlitStretched is [Canvas.Blit] of src stretched to the size of r. The
// columns before mid.X and the rows before mid.Y go at r's top-left, and
// those after them go at its bottom-right. The column at mid.X and the row at
// mid.Y repeat to fill the space between.
//
// [Canvas.Stretchable] must report true for src and mid. If r is smaller than
// src, src is drawn as Blit draws it.
func (c *Canvas) BlitStretched(src *Canvas, mid image.Point, r, clip image.Rectangle) {
	if r.Dx() < src.w || r.Dy() < src.h {
		c.Blit(src, r, clip)
		return
	}
	area := r.Intersect(clip).Intersect(c.Bounds())
	if area.Empty() {
		return
	}
	// How many columns and rows come after the middle. They are placed by
	// counting back from r's far edges.
	right, bottom := src.w-mid.X-1, src.h-mid.Y-1
	from := func(d, n, m, tail int) int {
		switch {
		case d < m:
			return d
		case d >= n-tail:
			return m + 1 + tail - (n - d)
		}
		return m
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		dst := c.lines[y]
		row := src.lines[from(y-r.Min.Y, r.Dy(), mid.Y, bottom)]
		x0, x1 := area.Min.X, area.Max.X
		cutEdges(dst, x0, x1)
		var under color.Color // as in Blit
		for x := x0; x < x1; x++ {
			if dst[x].Width > 0 {
				under = dst[x].Style.Bg
			}
			dst[x] = row[from(x-r.Min.X, r.Dx(), mid.X, right)]
			if dst[x].Style.Bg == nil {
				dst[x].Style.Bg = under
			}
		}
		fixEdges(dst, nil, x0, x1, 0)
	}
}

func hasBg(l uv.Line) bool {
	for i := range l {
		if l[i].Style.Bg != nil {
			return true
		}
	}
	return false
}

// ClearArea blanks the cells of r, including their backgrounds, as in a new
// canvas. It also blanks any wide glyph that r cuts.
func (c *Canvas) ClearArea(r image.Rectangle) {
	r = r.Intersect(c.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		dst := c.lines[y]
		cutEdges(dst, r.Min.X, r.Max.X)
		for x := r.Min.X; x < r.Max.X; x++ {
			dst[x] = uv.EmptyCell
		}
		fixEdges(dst, nil, r.Min.X, r.Max.X, 0)
	}
}

// Blank blanks the glyphs in r, but unlike [Canvas.ClearArea] keeps their
// backgrounds. Anything then drawn over r without a background of its own
// sits on the color beneath, as with [Canvas.Blit].
func (c *Canvas) Blank(r image.Rectangle) { c.Blit(&nothing, r, r) }

// nothing is a canvas with no cells, which blits as blanks.
var nothing Canvas

// bgAt returns the background shown at x in l. The tail of a wide glyph shows
// its lead's background.
func bgAt(l uv.Line, x int) color.Color {
	if i := leadIndex(l, x); i >= 0 {
		return l[i].Style.Bg
	}
	return nil
}

// setOver sets the cell at x, y to cell. If cell has no background of its
// own, it keeps the one already there, as [Canvas.Blit] does.
func (c *Canvas) setOver(x, y int, cell *uv.Cell) {
	if y < 0 || y >= c.h || x < 0 || x >= len(c.lines[y]) {
		return // ignored, as Line.Set does, such as from a Screen kept too long
	}
	line := c.lines[y]
	if cell.Style.Bg != nil {
		line.Set(x, cell)
		return
	}
	bg := bgAt(line, x)
	line.Set(x, cell)
	line[x].Style.Bg = bg
}

// fixEdges repairs the glyphs that copying a row into dst[x0:x1] cut at
// either end. There are three cases:
//
//   - tails copied without their lead
//   - a lead copied without its whole tail
//   - tails left in dst after the span, whose lead the copy overwrote
func fixEdges(dst, src uv.Line, x0, x1, offset int) {
	for x := x0; x < x1 && dst[x].Width == 0; x++ {
		bg := dst[x].Style.Bg
		dst[x] = blankAt(src, leadIndex(src, x-offset))
		if dst[x].Style.Bg == nil {
			dst[x].Style.Bg = bg
		}
	}
	for x := x1 - 1; x >= x0; x-- {
		if w := dst[x].Width; w > 0 {
			if x+w > x1 {
				blank := blankLike(&dst[x])
				for i := x; i < x1; i++ {
					dst[i] = blank
				}
			}
			break
		}
	}
	for x := x1; x < len(dst) && dst[x].Width == 0; x++ {
		dst[x] = blankLike(&dst[x])
	}
}

// cutEdges blanks the wide glyphs that a write to l[x0:x1] would leave half
// covered, which are those with a tail at x0 or at x1. The blanks keep the
// glyph's style, including its background.
func cutEdges(l uv.Line, x0, x1 int) {
	if l[x0].Width == 0 {
		blankGlyph(l, x0)
	}
	if x1 < len(l) && l[x1].Width == 0 {
		blankGlyph(l, x1)
	}
}

// blankGlyph blanks the whole wide glyph whose tail is at x, in its style.
func blankGlyph(l uv.Line, x int) {
	lead := leadIndex(l, x)
	if lead < 0 {
		return
	}
	blank, end := blankAt(l, lead), min(lead+l[lead].Width, len(l))
	for i := lead; i < end; i++ {
		l[i] = blank
	}
}

// leadIndex returns the index in l of the first cell of the glyph covering x,
// or -1 if there is none. The index is x itself unless x is the tail of a
// wide glyph.
func leadIndex(l uv.Line, x int) int {
	for x = min(x, len(l)-1); x >= 0; x-- {
		if l[x].Width > 0 {
			return x
		}
	}
	return -1
}

// blankAt returns a blank cell in the style and link of l[i], or a plain
// blank when i is -1.
func blankAt(l uv.Line, i int) uv.Cell {
	if i < 0 {
		return uv.EmptyCell
	}
	return blankLike(&l[i])
}

// blankLike returns a blank cell in the style and link of c.
func blankLike(c *uv.Cell) uv.Cell {
	blank := *c
	blank.Empty()
	return blank
}

// Screen returns a [uv.Screen] that draws onto c as if its top-left cell were
// at origin, and writes only inside clip. A glyph that would cross the edge
// of clip is drawn as blanks, so a [uv.Drawable] cannot write outside
// its area.
//
// The screen also has a method Visible() [image.Rectangle], which returns the part of its Bounds
// that's inside clip. In a frame of bloom's, that's what has to be drawn: what's in sight, and
// of that maybe only the rows that something changed in. A drawable that's much larger than what's in sight, as in something that
// scrolls, can look for it with a type assertion, and draw only that.
func (c *Canvas) Screen(origin, size image.Point, clip image.Rectangle) uv.Screen {
	return &screen{c: c, origin: origin, size: size, clip: clip.Intersect(c.Bounds())}
}

type screen struct {
	c      *Canvas
	origin image.Point
	size   image.Point
	clip   image.Rectangle
}

func (s *screen) Bounds() image.Rectangle     { return image.Rectangle{Max: s.size} }
func (s *screen) Visible() image.Rectangle    { return s.clip.Sub(s.origin).Intersect(s.Bounds()) }
func (s *screen) WidthMethod() uv.WidthMethod { return s.c.method }

func (s *screen) CellAt(x, y int) *uv.Cell {
	p := s.origin.Add(image.Pt(x, y))
	if !p.In(s.clip) {
		return nil
	}
	return s.c.CellAt(p.X, p.Y)
}

func (s *screen) SetCell(x, y int, cell *uv.Cell) {
	p := s.origin.Add(image.Pt(x, y))
	if !p.In(s.clip) {
		return
	}
	switch {
	case cell == nil:
		// A clear keeps the background too. A StyledString clears before
		// it draws.
		s.c.setOver(p.X, p.Y, &uv.EmptyCell)
	case p.X+cell.Width > s.clip.Max.X:
		blank := blankLike(cell)
		for i := p.X; i < s.clip.Max.X; i++ {
			s.c.setOver(i, p.Y, &blank)
		}
	default:
		s.c.setOver(p.X, p.Y, cell)
	}
}
