// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"math"
	"slices"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	uv "github.com/charmbracelet/ultraviolet"
)

// eighths is how many parts a cell has along a bar.
const eighths = 8

var (
	// rising and across are cells with their first eighths filled, from the
	// bottom and from the left.
	rising = [eighths + 1]string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", fullBlock}
	across = [eighths + 1]string{" ", "▏", "▎", "▍", "▌", "▋", "▊", "▉", fullBlock}
	// textures fill the cells of a bar for each [Dash], to tell apart series
	// that share a color.
	textures = [numDashes]string{fullBlock, "▒", "░", "▓"}
)

// barLayer holds the bars on a [Canvas]. They're behind its dots, and finer:
// a cell has eight parts along a bar, whatever the marker. Across a bar, it's
// always whole cells.
type barLayer struct {
	sideways bool // bars go from left to right, rather than up
	// parts has the paint of each eighth, cell by cell, from the bottom or the
	// left. It's an index in paints plus one, or 0 for none. It's empty until
	// there's a bar.
	parts  []uint16
	paints []paint
	inks   map[paintKey]uint16 // the index of each paint, plus one
}

// paint is what a bar is filled with.
type paint struct {
	color color.Color
	dash  Dash
}

// paintKey is a paint that can be looked up. Colors that are drawn alike are the same.
type paintKey struct {
	r, g, b, a uint32
	colored    bool
	dash       Dash
}

func (p paint) key() paintKey {
	k := paintKey{dash: p.dash}
	if k.colored = style.HasColor(p.color); k.colored {
		k.r, k.g, k.b, k.a = p.color.RGBA()
	}
	return k
}

func (l *barLayer) reset() {
	clear(l.paints)
	clear(l.inks)
	l.parts, l.paints = l.parts[:0], l.paints[:0]
}

// paint returns the index of p in paints, plus one.
func (l *barLayer) paint(p paint) uint16 {
	k := p.key()
	if n, ok := l.inks[k]; ok {
		return n
	}
	if len(l.paints) < math.MaxUint16 {
		l.paints = append(l.paints, p)
	}
	if l.inks == nil {
		l.inks = map[paintKey]uint16{}
	}
	n := uint16(len(l.paints)) //nolint:gosec // limited above
	l.inks[k] = n
	return n
}

// bar fills a bar that's width cells thick from lane on. from and to are where
// it starts and ends, in eighths of a cell from the bottom of the canvas, or
// from the left if bars go sideways. What's off the canvas is left out.
func (c *Canvas) bar(lane, width, from, to int, p paint) {
	l := &c.bars
	lanes, long := c.cols, c.rows
	if l.sideways {
		lanes, long = long, lanes
	}
	from, to = max(min(from, to), 0), min(max(from, to), long*eighths)
	first, last := max(lane, 0), min(lane+width, lanes)
	if from >= to || first >= last {
		return
	}
	if len(l.parts) == 0 {
		n := c.cols * c.rows * eighths
		l.parts = slices.Grow(l.parts, n)[:n]
		clear(l.parts)
	}
	ink := l.paint(p)
	for at := from; at < to; at++ {
		for i := first; i < last; i++ {
			cell := (c.rows-1-at/eighths)*c.cols + i
			if l.sideways {
				cell = i*c.cols + at/eighths
			}
			l.parts[cell*eighths+at%eighths] = ink
			c.owners[cell] = c.series
		}
	}
}

// split returns what's in cell i as two parts: the paint of its first n
// eighths, and that of the rest. If there are more than two, it returns those
// that come nearest.
func (l *barLayer) split(i int) (first, rest uint16, n int) {
	if len(l.parts) == 0 {
		return 0, 0, 0
	}
	parts := l.parts[i*eighths : (i+1)*eighths]
	best := 0
	for k := eighths; k > 0 && best < eighths; k-- {
		a, many := most(parts[:k])
		b, more := most(parts[k:])
		if many+more > best {
			first, rest, n, best = a, b, k, many+more
		}
	}
	return first, rest, n
}

// most returns the paint that most of parts have, and how many do.
func most(parts []uint16) (ink uint16, n int) {
	for i, p := range parts {
		if i > 0 && p == parts[i-1] {
			continue
		}
		count := 0
		for _, q := range parts[i:] {
			if q == p {
				count++
			}
		}
		if count > n {
			ink, n = p, count
		}
	}
	return ink, n
}

// cell returns the glyph of cell i and its style, or "" if no bar is in it.
func (l *barLayer) cell(i int) (glyph string, st uv.Style) {
	first, rest, n := l.split(i)
	glyphs := &rising
	if l.sideways {
		glyphs = &across
	}
	switch {
	case first == 0 && rest == 0:
		return "", uv.Style{}
	case n == eighths:
		p := l.paints[first-1]
		return textures[int(p.dash)%numDashes], uv.Style{Fg: p.color}
	case rest == 0:
		return glyphs[n], uv.Style{Fg: l.paints[first-1].color}
	case first == 0:
		// No glyphs fill a cell from the other side, so the bar is the
		// background of one that fills what the bar doesn't.
		return glyphs[n], uv.Style{Fg: l.paints[rest-1].color, Attrs: uv.AttrReverse}
	}
	a, b := l.paints[first-1], l.paints[rest-1]
	if blend.Apart(a.color, b.color) {
		return glyphs[n], uv.Style{Fg: a.color, Bg: b.color}
	}
	// Their colors don't tell them apart, so the larger one takes the cell.
	if n*2 < eighths {
		a = b
	}
	return textures[int(a.dash)%numDashes], uv.Style{Fg: a.color}
}

// behind returns the color of the bar that fills most of cell i, or nil.
func (l *barLayer) behind(i int) color.Color {
	first, rest, n := l.split(i)
	if n*2 < eighths {
		first = rest
	}
	if first == 0 {
		return nil
	}
	return l.paints[first-1].color
}
