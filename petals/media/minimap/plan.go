// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"image"
	"slices"

	"bloomfx.dev/bloom"
)

// sight is which lines of the text are in sight.
type sight struct {
	first, last int
	// lastFirst is what first is when the text is scrolled to its end.
	lastFirst int
	// scrolls is whether some of the text is out of sight. lastFirst can be 0 even
	// then, if the first line is wrapped.
	scrolls bool
}

// view returns the viewport as the model scrolls it now. f is a frame it's in, which
// can be older than the position and the text. The map would otherwise be a frame
// behind the text, until something else redraws it.
func (m *Map) view(f *bloom.Frame) (v bloom.ViewportView, ok bool) {
	v, ok = f.Viewport(m.of)
	if !ok || v.Width <= 0 || v.Rows <= 0 {
		return v, false
	}
	v.Pos = *m.pos
	return v, true
}

// rowOf returns the row that line starts at, counted over all of the text, wrapped.
func rowOf(v bloom.ViewportView, line int) int {
	v.Pos = bloom.ViewportPos{}
	at, _ := v.CellOf(bloom.Pos{Line: line})
	return at.Y
}

// topRow returns the row at the top of v.
func topRow(v bloom.ViewportView) int {
	at, _ := v.CellOf(bloom.Pos{})
	return -at.Y
}

// seen returns the lines in sight in v.
func seen(v bloom.ViewportView) sight {
	s := sight{first: v.PosAt(image.Point{}).Line, last: v.PosAt(image.Pt(0, v.Rows-1)).Line}
	v.Pos = v.Bottom()
	s.lastFirst, s.scrolls = v.PosAt(image.Point{}).Line, topRow(v) > 0
	return s
}

// sight returns the lines in sight, for a map that's h cells tall.
func (m *Map) sight(f *bloom.Frame, h int) sight {
	v, ok := m.view(f)
	if !ok {
		// Before the first frame, the best guess is that the viewport is as tall as
		// the map.
		end := max(m.buf.Len()-h, 0)
		first := min(max(m.pos.Line, 0), end)
		return sight{first: first, last: min(first+h, m.buf.Len()) - 1, lastFirst: end, scrolls: end > 0}
	}
	if r, placed := f.Rect(m.id); placed && r.Dy() == v.Rows {
		v.Rows = max(h, 1) // they're beside each other, and are resized together
	}
	return seen(v)
}

// plan is where the lines go on a map.
type plan struct {
	lines, rows int // of the text, and of the map in cells
	// per is how many lines a cell stands for. With 0, the text is spread over all of
	// the rows, as on a scrollbar.
	per   int
	off   int // how many cells the map is scrolled by
	shown int // how many cells have some of the text
	// from and to are the cells beside the part in sight. There are none if all of
	// the text is.
	from, to int
}

// newPlan returns the plan for a map of the given rows, with down rows of dots in
// each, or 0 for a map without the text. limit is the most lines a dot can stand
// for, or 0.
func newPlan(lines, rows, down, limit int, s sight) plan {
	p := plan{lines: lines, rows: rows}
	total := rows
	if down > 0 {
		dots := max(rows*down, 1)
		perDot := max((lines+dots-1)/dots, 1)
		if limit > 0 {
			perDot = min(perDot, limit)
		}
		p.per = perDot * down
		total = (lines + p.per - 1) / p.per
	}
	p.shown = min(total, rows)
	if !s.scrolls || rows <= 0 {
		return p
	}
	first := min(s.first, s.lastFirst)
	p.off = scale(first, s.lastFirst, total-p.shown)
	size := min(max(scale(s.last-s.first+1, lines, total), 1), max(p.shown-1, 1))
	p.from = min(max(scale(first, s.lastFirst, total-size)-p.off, 0), p.shown-size)
	p.to = p.from + size
	return p
}

// scale returns n of from as a part of to, rounded.
func scale(n, from, to int) int {
	if from <= 0 {
		return 0
	}
	return (n*to + from/2) / from
}

// cell returns the lines that cell y stands for, from the first up to the last.
func (p plan) cell(y int) (from, to int) {
	if p.per > 0 {
		from = (p.off + y) * p.per
		return min(from, p.lines), min(from+p.per, p.lines)
	}
	if p.rows <= 0 {
		return 0, 0
	}
	at := func(y int) int { return (y*p.lines + p.rows - 1) / p.rows }
	return at(y), at(y + 1)
}

// middle returns the line in the middle of what cell y stands for.
func (p plan) middle(y int) int {
	from, to := p.cell(y)
	return min((from+to)/2, p.lines-1)
}

// moved returns the first line in sight once the part in sight has moved from line
// first by cells.
func (p plan) moved(first, cells, lastFirst int) int {
	travel := p.shown - (p.to - p.from)
	if travel <= 0 {
		return first
	}
	by := scale(max(cells, -cells), travel, lastFirst)
	if cells < 0 {
		by = -by
	}
	return min(max(first+by, 0), lastFirst)
}

// in returns the first of lines, which are in order, that's at least from and less
// than to.
func in(lines []int, from, to int) (line int, ok bool) {
	i, _ := slices.BinarySearch(lines, from)
	if i < len(lines) && lines[i] < to {
		return lines[i], true
	}
	return 0, false
}

// marked returns the first line from from up to to that's marked, and its group. It's
// the last group with one, whose mark shows.
func (m *Map) marked(from, to int) (g *Marks, line int) {
	for i := range slices.Backward(m.marks) {
		if l, ok := in(m.marks[i].Lines, max(from, 0), min(to, m.buf.Len())); ok {
			return &m.marks[i], l
		}
	}
	return nil, 0
}
