// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"image"
	"image/color"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/cells"
	"bloomfx.dev/petals/internal/fit"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// painter draws a heatmap.
type painter struct {
	dims

	m       *Model
	st      *Styles
	look    Look
	mixes   bool
	focused bool
	method  ansi.Method

	over, pointed     image.Point // the cell under the pointer, and the one that's written
	hovered, pointing bool        // whether there are such cells

	inks [inkSteps + 1]ink

	scr  uv.Screen
	at   image.Point
	cell uv.Cell // one for all, because it escapes
}

// inkSteps is how many colors a continuous scale has.
const inkSteps = 60

// ink is a color of the ramp, once it's needed.
type ink struct {
	ready bool
	color color.Color
	shade string
}

// shades are the glyphs for values where the colors can't be mixed.
var shades = [...]string{"·", "░", "▒", "▓", "█"}

// Measure implements [bloom.Measurer].
func (p *painter) Measure(bloom.Size) bloom.Size { return bloom.Size{W: p.w, H: p.h} }

// Draw implements [uv.Drawable].
func (p *painter) Draw(scr uv.Screen, area uv.Rectangle) {
	p.scr, p.at = scr, area.Min
	if p.sight.X == 0 {
		p.text(0, 0, p.w, p.m.empty, p.st.Empty)
		return
	}
	p.rowLabels()
	if p.head {
		p.columnLabels()
	}
	more := cells.Style(p.st.More)
	for _, a := range p.arrows(p.m.data.size()) {
		p.put(a.at.X, a.at.Y, a.glyph, more)
	}
	if p.look == Half {
		p.halves()
	} else {
		p.fills()
	}
	p.footer()
}

// put draws a cell of the terminal that's one column wide.
func (p *painter) put(x, y int, glyph string, st uv.Style) { p.set(x, y, glyph, 1, st) }

func (p *painter) set(x, y int, glyph string, width int, st uv.Style) {
	if x < 0 || y < 0 || x+width > p.w || y >= p.h {
		return
	}
	p.cell = uv.Cell{Content: glyph, Width: width, Style: st}
	p.scr.SetCell(p.at.X+x, p.at.Y+y, &p.cell)
}

// text draws s in at most w columns, and returns how many it took.
func (p *painter) text(x, y, w int, s string, st lipgloss.Style) int {
	if w = min(w, p.w-x); w <= 0 {
		return 0
	}
	if p.method.StringWidth(s) > w {
		s = fit.Clip(s, w, "…", p.method)
	}
	look, at := cells.Style(st), 0
	for s != "" {
		glyph, width := ansi.FirstGraphemeCluster(s, p.method)
		s = s[len(glyph):]
		if width > 0 {
			p.set(x+at, y, glyph, width, look)
			at += width
		}
	}
	return at
}

// rowLabels draws the labels of the rows in sight. If two rows are in one of the terminal,
// it has the label of the first that has one, or of the one pointed at.
func (p *painter) rowLabels() {
	if p.labels == 0 {
		return
	}
	last := -1
	for i := range p.sight.Y {
		row := i + p.off.Y
		s, y := p.m.data.row(row), p.body.Min.Y+(i*p.dims.cell.Y+(p.dims.cell.Y-1)/2)/p.units
		here := p.pointing && p.pointed.Y == row
		if s == "" || y == last && !here {
			continue
		}
		st := p.st.Label
		if here {
			st = p.st.LabelPointed
		}
		n := p.text(0, y, p.labels, s, st)
		for ; n < p.labels; n++ {
			p.put(n, y, " ", uv.Style{}) // the label it replaces may be longer
		}
		last = y
	}
}

// head is the label of a column, and where it is.
type head struct {
	column, x int
	text      string
}

// columnLabels draws the labels over the columns.
func (p *painter) columnLabels() {
	heads, all := p.heads(1)
	if !all && !p.m.data.sparse() {
		// The same columns have labels wherever the heatmap is scrolled to.
		for _, every := range [...]int{2, 3, 4, 5, 6, 10, 12, 15, 20, 24, 30, 50, 60, 100} {
			if heads, all = p.heads(every); all {
				break
			}
		}
	}
	for _, h := range heads {
		st := p.st.Label
		if p.pointing && p.m.data.heads(h.column, p.pointed) {
			st = p.st.LabelPointed
		}
		p.text(h.x, 0, p.w-h.x, h.text, st)
	}
}

// heads returns the labels of the columns in sight whose number is a multiple of every. It
// leaves out those that would touch the next one, or that would be cut, and reports
// whether there were none that touch.
func (p *painter) heads(every int) (out []head, all bool) {
	all = true
	end := math.MaxInt // where the next one starts
	for i := p.sight.X - 1; i >= 0; i-- {
		column := i + p.off.X
		if column%every != 0 {
			continue
		}
		s := p.m.data.column(column, i == 0)
		if s == "" {
			continue
		}
		x := p.body.Min.X + i*p.dims.cell.X
		switch w := p.method.StringWidth(s); {
		case x+w > p.w:
		case x+w >= end:
			all = false
		default:
			out, end = append(out, head{column, x, s}), x
		}
	}
	return out, all
}

// ink returns the color of t, a place on the scale.
func (p *painter) ink(t float64) *ink {
	k := &p.inks[int(math.Round(t*inkSteps))]
	if !k.ready {
		strong := t
		if p.m.fit.halved && p.st.Ramp != nil && style.HasColor(p.st.Ramp(0)) {
			strong = math.Abs(2*t - 1) // the color says which side of the middle it's on
		}
		k.ready, k.shade = true, shades[int(math.Round(strong*float64(len(shades)-1)))]
		if p.st.Ramp != nil {
			if c := p.st.Ramp(t); style.HasColor(c) {
				k.color = c
			}
		}
	}
	return k
}

// mark is what a cell stands out for.
type mark uint8

const (
	unmarked mark = iota
	hovered
	cursor
)

func (p *painter) mark(c image.Point) mark {
	switch {
	case p.focused && c == p.m.cur:
		return cursor
	case p.hovered && c == p.over:
		return hovered
	}
	return unmarked
}

// value returns the ink of a cell, or nil if it's empty, and whether it's there at all.
func (p *painter) value(c image.Point) (k *ink, there bool) {
	v, ok := p.m.data.at(c)
	if !ok || math.IsNaN(v) {
		return nil, ok
	}
	return p.ink(p.m.fit.place(v)), true
}

// hoverMix is how far the color of the cell under the pointer is to that of the cursor.
const hoverMix = 0.4

// fill returns the color that fills a cell, or nil for none.
func (p *painter) fill(c image.Point) color.Color {
	k, there := p.value(c)
	if !there {
		return nil
	}
	switch p.mark(c) {
	case cursor:
		return p.st.Glow
	case hovered:
		if k == nil {
			k = p.ink(0)
		}
		return blend.Mix(k.color, p.st.Glow, hoverMix)
	case unmarked:
	}
	if k == nil {
		return nil
	}
	return k.color
}

// halves draws the cells of [Half].
func (p *painter) halves() {
	at := func(x, y int) color.Color {
		c := image.Pt(x/p.dims.cell.X, y/p.dims.cell.Y)
		if c.Y >= p.sight.Y {
			return nil
		}
		return p.fill(c.Add(p.off))
	}
	for y := range p.body.Dy() {
		for x := range p.body.Dx() {
			a, b := at(x, 2*y), at(x, 2*y+1)
			glyph, st := "▀", uv.Style{Fg: a, Bg: b}
			switch {
			case a == nil && b == nil:
				continue
			case a == nil:
				glyph, st = "▄", uv.Style{Fg: b}
			case b != nil && blend.Same(a, b):
				glyph, st = " ", uv.Style{Bg: a}
			}
			p.put(p.body.Min.X+x, p.body.Min.Y+y, glyph, st)
		}
	}
}

// fills draws the cells of [Squares] and [Filled].
func (p *painter) fills() {
	for y := range p.sight.Y {
		for x := range p.sight.X {
			c := image.Pt(x, y).Add(p.off)
			r := p.rect(c)
			for line := r.Min.Y; line < r.Max.Y; line++ {
				p.line(c, r.Min.X, r.Max.X, line)
			}
		}
	}
}

// line draws a row of the terminal of a cell, from x to end.
func (p *painter) line(c image.Point, x, end, y int) {
	k, there := p.value(c)
	if !there {
		return
	}
	if p.look == Filled && p.mixes {
		if fill := p.fill(c); fill != nil {
			for ; x < end; x++ {
				p.put(x, y, " ", uv.Style{Bg: fill})
			}
		}
		return
	}
	first, last, narrow := x, end-1, end-x == 1
	if p.look == Squares {
		first--
		if !narrow {
			end-- // the gap
		}
	}
	if k != nil {
		glyph := k.shade
		if p.look == Squares && p.mixes {
			glyph = p.st.Square
		}
		for at := x; at < end; at++ {
			p.put(at, y, glyph, uv.Style{Fg: k.color})
		}
	}

	var st uv.Style
	switch p.mark(c) {
	case unmarked:
		return
	case hovered:
		st = cells.Style(p.st.Hover)
	case cursor:
		if st = cells.Style(p.st.Cursor); p.look == Filled {
			st.Attrs |= uv.AttrReverse
		}
	}
	if narrow {
		p.put(last, y, "+", st) // there's no room for both
		return
	}
	p.put(first, y, "[", st)
	p.put(last, y, "]", st)
}

// leastName is the least room for the name of a cell in the readout.
const leastName = 3

// footer draws the legend, with the readout beside it or under it.
func (p *painter) footer() {
	if p.foot == 0 {
		return
	}
	x, y := p.body.Min.X, p.body.Max.Y
	if p.legend > 0 {
		p.key(min(x, max(p.w-p.legend, 0)), y)
		if p.foot > 1 {
			y++
		} else {
			x += p.legend + legendGap
		}
	}
	if p.m.unread {
		return
	}
	if !p.pointing {
		p.text(x, y, p.w-x, p.m.caption, p.st.Caption)
		return
	}
	c := p.m.data.cell(p.pointed)
	value := p.m.empty
	if !math.IsNaN(c.Value) {
		value = p.m.write(c.Value)
	}
	const between = " · "
	need := p.method.StringWidth(between) + p.method.StringWidth(value)
	if p.legend == 0 || p.foot > 1 {
		// Nothing is before it, so it may start further to the left.
		x = max(min(x, p.w-need-p.method.StringWidth(c.Label)), 0)
	}
	// The labels tell which cell it is too, so the value goes first.
	if room := p.w - x - need; c.Label != "" && room >= leastName {
		x += p.text(x, y, room, c.Label, p.st.Name)
		x += p.text(x, y, p.w-x, between, p.st.Caption)
	}
	p.text(x, y, p.w-x, value, p.st.Value)
}

// key draws the legend.
func (p *painter) key(x, y int) {
	low, high := p.m.ends()
	if low != "" {
		x += p.text(x, y, p.w, low, p.st.Legend) + 1
	}
	// Lower halves keep the colors apart from the cells over them.
	square := p.look == Squares && p.m.fit.kind != continuous
	draw := func(t float64, width int) {
		k := p.ink(t)
		glyph := k.shade
		switch {
		case p.mixes && square:
			glyph = p.st.Square
		case p.mixes:
			glyph = "▄"
		}
		for i := range width {
			if i == 0 || !square {
				p.put(x, y, glyph, uv.Style{Fg: k.color})
			}
			x++
		}
	}
	if n := p.m.fit.n; p.m.fit.kind == continuous {
		for i := range p.bar {
			draw(float64(i)/float64(p.bar-1), 1)
		}
	} else {
		for i := range n {
			draw(float64(i)/float64(max(n-1, 1)), swatch)
		}
	}
	if !square {
		x++ // the last square has a gap already
	}
	p.text(x, y, p.w-x, high, p.st.Legend)
}
