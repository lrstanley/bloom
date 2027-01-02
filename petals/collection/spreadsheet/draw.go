// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/cells"
	uv "github.com/charmbracelet/ultraviolet"
)

// painter draws the cells in sight.
type painter struct {
	cells.Brush

	v  *View
	st *Styles

	head, headHere, number, numberHere, line, frozenLine, rule uv.Style
	cell, frozen, negative, failed, stripe, selects            uv.Style
	cursor                                                     uv.Style
	tones, refs                                                []uv.Style

	selected Range
	edge     int // the column whose edge is under the pointer, or -1

	scr uv.Screen
	in  uv.Rectangle
}

func (v *View) painter(st *Styles, focused bool) *painter {
	p := &painter{
		Method: v.drawn.method, v: v, st: st,
		head: cells.Style(st.Header), headHere: cells.Style(st.HeaderCurrent),
		number: cells.Style(st.Number), numberHere: cells.Style(st.NumberCurrent),
		line: cells.Style(st.SeparatorStyle), frozenLine: cells.Style(st.FrozenSeparatorStyle), rule: cells.Style(st.RuleStyle),
		cell: cells.Style(st.Cell), frozen: cells.Style(st.Frozen), negative: cells.Style(st.Negative), failed: cells.Style(st.Failed),
		stripe: cells.Style(st.Stripe), selects: cells.Style(st.Selection),
		cursor: cells.Style(st.Cursor), selected: v.Selection(), edge: -1,
	}
	if !focused {
		p.cursor = cells.Style(st.CursorBlurred)
	}
	if v.tone != nil {
		for i := range st.Tones {
			p.tones = append(p.tones, cells.Style(st.Tones[i]))
		}
	}
	if v.edit != nil {
		for i := range st.Refs {
			p.refs = append(p.refs, cells.Style(st.Refs[i].Fill))
		}
	}
	if v.press.held && v.press.part == onEdge {
		p.edge = v.press.at.Col
	} else if v.hover.on && !v.press.held {
		if part, at := v.under(v.hover.x, v.hover.y); part == onEdge {
			p.edge = at.Col
		}
	}
	return p
}

// Measure implements [bloom.Measurer].
func (p *painter) Measure(bloom.Size) bloom.Size {
	d := &p.v.drawn
	last := d.across[len(d.across)-1]
	return bloom.Size{W: last.x + last.w + last.sep, H: d.head + d.frozen.Row + d.rows}
}

// Draw implements [uv.Drawable].
func (p *painter) Draw(scr uv.Screen, area uv.Rectangle) {
	p.scr, p.in = scr, area
	d := &p.v.drawn
	p.header()
	for row := range d.frozen.Row {
		p.row(d.head+row, row)
	}
	for i := range d.rows {
		p.row(d.head+d.frozen.Row+i, d.top+i)
	}
}

// fill draws n spaces.
func (p *painter) fill(x, y, n int, st *uv.Style) {
	for i := range n {
		p.Put(p.scr, p.in, x+i, y, " ", 1, *st)
	}
}

// gap draws what's after a column.
func (p *painter) gap(y int, c *placed, fill *uv.Style) {
	glyph, st := p.st.Separator, p.line
	if c.col == p.v.drawn.frozen.Col-1 && p.st.FrozenSeparator != "" {
		glyph, st = p.st.FrozenSeparator, p.frozenLine
	}
	if c.x+c.w+c.sep == p.v.drawn.w {
		glyph = " " // there's the edge already
	}
	if c.sep > 0 {
		p.Text(p.scr, p.in, c.x+c.w, y, c.sep, glyph, cells.Onto(st, *fill))
	}
}

// header draws the letters of the columns, and the line under them.
func (p *painter) header() {
	d := &p.v.drawn
	p.fill(0, 0, d.gutter-d.sep, &p.head)
	p.Text(p.scr, p.in, d.gutter-d.sep, 0, d.sep, p.st.Separator, cells.Onto(p.line, p.head))
	for i := range d.across {
		c := &d.across[i]
		st := &p.head
		if c.col >= p.selected.From.Col && c.col <= p.selected.To.Col {
			st = &p.headHere
		}
		p.fill(c.x, 0, c.w, &p.head)
		name := ColumnName(c.col)
		p.Text(p.scr, p.in, c.x+max(c.w-len(name), 0)/2, 0, c.w, name, *st)
		p.gap(0, c, &p.head)
		if c.col == p.edge {
			x := c.x + c.w - 1
			if c.sep > 0 {
				x++
			}
			p.Text(p.scr, p.in, x, 0, 1, p.st.Handle, cells.Onto(cells.Style(p.st.HandleStyle), p.head))
		}
	}
	more := cells.Style(p.st.MoreStyle)
	if d.left > d.frozen.Col {
		p.Text(p.scr, p.in, d.gutter-d.sep-1, 0, 1, p.st.MoreLeft, more)
	}
	last := &d.across[len(d.across)-1]
	cut := last.w < p.v.widthOf(last.col)+2*d.pad
	if used := len(p.v.sheet.cols); used > last.col+1 || used > last.col && cut {
		p.Text(p.scr, p.in, d.w-1, 0, 1, p.st.MoreRight, more)
	}
	if p.st.Rule == "" {
		return
	}
	for x := range last.x + last.w + last.sep {
		p.Text(p.scr, p.in, x, 1, 1, p.st.Rule, p.rule)
	}
	p.Text(p.scr, p.in, d.gutter-d.sep, 1, d.sep, p.st.RuleCross, p.rule)
	for i := range d.across {
		if c := &d.across[i]; c.x+c.w+c.sep < d.w {
			p.Text(p.scr, p.in, c.x+c.w, 1, c.sep, p.st.RuleCross, p.rule)
		}
	}
}

// row draws a row of the sheet.
func (p *painter) row(y, row int) {
	d := &p.v.drawn
	st := &p.number
	if row >= p.selected.From.Row && row <= p.selected.To.Row {
		st = &p.numberHere
	}
	p.fill(0, y, d.gutter-d.sep, &p.number)
	n := strconv.Itoa(row + 1)
	p.Text(p.scr, p.in, d.gutter-d.sep-1-len(n), y, len(n), n, *st)
	var none uv.Style
	p.Text(p.scr, p.in, d.gutter-d.sep, y, d.sep, p.st.Separator, p.line)
	striped := row%2 == 1 && p.stripe.Bg != nil
	for i := range d.across {
		c := &d.across[i]
		p.one(y, Ref{c.col, row}, c, striped)
		fill := &none
		if striped {
			fill = &p.stripe
		}
		if c.col < p.selected.To.Col && p.selected.Has(Ref{c.col, row}) {
			fill = &uv.Style{Bg: p.selects.Bg}
		}
		p.gap(y, c, fill)
	}
}

// one draws a cell.
func (p *painter) one(y int, at Ref, c *placed, striped bool) {
	v, d := p.v, &p.v.drawn
	val := v.sheet.Value(at)
	st := p.style(at, val)
	if striped {
		st.Bg = p.stripe.Bg
	}
	if p.selected.From != p.selected.To && p.selected.Has(at) {
		st = cells.Over(st, &p.selects)
	}
	if p.refs != nil {
		for i, u := range v.edit.uses {
			if u.Has(at) {
				st = cells.Over(st, &p.refs[i%len(p.refs)])
				break
			}
		}
	}
	if at == v.at {
		st = cells.Over(st, &p.cursor)
	}
	p.fill(c.x, y, c.w, &st)
	if val.Kind == Empty {
		return
	}
	s, room := v.shown(at, val), c.w-2*d.pad
	w := p.Method.StringWidth(s)
	if w > room && val.Kind == Number {
		s, w = "…", 1 // some of its digits would be another number
	}
	x := c.x + d.pad
	if p.right(at, val) {
		x += max(room-w, 0)
	}
	p.Text(p.scr, p.in, x, y, room, s, st)
}

// style returns the style of what's in a cell.
func (p *painter) style(at Ref, val Value) uv.Style {
	d := &p.v.drawn
	if p.tones != nil {
		if t := int(p.v.tone(at, val)); t != int(style.Neutral) && t < len(p.tones) {
			return p.tones[t]
		}
	}
	switch {
	case val.Kind == Failed:
		return p.failed
	case val.Kind == Number && val.Number < 0:
		return p.negative
	case at.Row < d.frozen.Row || at.Col < d.frozen.Col:
		return p.frozen
	}
	return p.cell
}

// right reports whether a cell is aligned to the right. All but text is, and so is the title of a
// column of numbers in a frozen row.
func (p *painter) right(at Ref, val Value) bool {
	d := &p.v.drawn
	if val.Kind == Text && at.Row < d.frozen.Row {
		if below := p.v.sheet.Value(Ref{at.Col, d.frozen.Row}); below.Kind != Empty {
			val = below
		}
	}
	return val.Kind != Text
}
