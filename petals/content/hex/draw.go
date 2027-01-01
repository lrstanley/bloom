// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"image"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/cells"
	uv "github.com/charmbracelet/ultraviolet"
)

// digits are the glyphs of the digits, and of those that are characters, all of ASCII.
const digits = "0123456789abcdef"

var ascii = func() string {
	var b [128]byte
	for i := range b {
		b[i] = byte(i)
	}
	return string(b[:])
}()

// kind is the kind of a byte.
type kind uint8

const (
	zero kind = iota
	printable
	space
	control
	high
	kinds
)

func kindOf(b byte) kind {
	switch {
	case b == 0:
		return zero
	case b == ' ' || b >= '\t' && b <= '\r':
		return space
	case b < ' ' || b == 0x7f:
		return control
	case b > 0x7f:
		return high
	}
	return printable
}

// span is what a byte is part of. The space between two bytes of the same span is filled too.
type span struct {
	look lookOf
	of   int // which range or match
}

// lookOf is what a span is drawn in. From [inRange] on, it's the tone of a range.
type lookOf uint8

const (
	nothing lookOf = iota
	selected
	matched
	matchedCurrent
	inRange
)

// painter draws the rows in sight.
type painter struct {
	plan

	v       *View
	rows    int
	top     int
	ruler   int // how many rows it takes
	focused bool
	dot     string
	rule    string

	kinds                         [kinds]uv.Style
	spans                         []uv.Style // by lookOf
	cursor, other, blurred        uv.Style
	number, numberHere, line, dim uv.Style

	from, to int // what's selected
	ranges   []int

	scr  uv.Screen
	at   image.Point
	cell uv.Cell // one for all, because it escapes
}

func (v *View) painter(st *Styles, focused bool) *painter {
	d := &v.drawn
	p := &painter{
		plan: d.plan, v: v, focused: focused, dot: st.Dot, rule: st.Rule,
		rows: max(min(d.rows, v.total(d.cols)-d.top/d.cols), 0), top: d.top - d.top%d.cols,
		kinds: [kinds]uv.Style{
			zero: cells.Style(st.Zero), printable: cells.Style(st.Printable), space: cells.Style(st.Space),
			control: cells.Style(st.Control), high: cells.Style(st.High),
		},
		cursor: cells.Style(st.Cursor), other: cells.Style(st.CursorOther), blurred: cells.Style(st.CursorBlurred),
		number: cells.Style(st.Offset), numberHere: cells.Style(st.OffsetCurrent),
		line: cells.Style(st.RuleStyle), dim: cells.Style(st.DotStyle),
	}
	if v.ruler {
		p.ruler = 1
	}
	p.spans = make([]uv.Style, int(inRange)+len(st.Ranges))
	p.spans[selected], p.spans[matched], p.spans[matchedCurrent] = cells.Style(st.Selection), cells.Style(st.Match), cells.Style(st.MatchCurrent)
	for i := range st.Ranges {
		p.spans[int(inRange)+i] = cells.Style(st.Ranges[i])
	}
	p.from, p.to, _ = v.Selection()
	for i := range v.ranges {
		if r := &v.ranges[i]; r.From < p.top+p.rows*p.cols && r.To > p.top {
			p.ranges = append(p.ranges, i)
		}
	}
	return p
}

// Measure implements [bloom.Measurer].
func (p *painter) Measure(bloom.Size) bloom.Size { return bloom.Size{W: p.w, H: p.rows + p.ruler} }

// Draw implements [uv.Drawable].
func (p *painter) Draw(scr uv.Screen, area uv.Rectangle) {
	p.scr, p.at = scr, area.Min
	if p.ruler > 0 {
		p.numbers()
	}
	match := p.v.search.near(p.top) // the next one
	for row := range min(p.rows, area.Dy()-p.ruler) {
		match = p.row(row+p.ruler, p.top+row*p.cols, match)
	}
}

func (p *painter) put(x, y int, glyph string, st *uv.Style) {
	p.cell = uv.Cell{Content: glyph, Width: 1, Style: *st}
	p.scr.SetCell(p.at.X+x, p.at.Y+y, &p.cell)
}

// write writes n in hexadecimal with a count of digits.
func (p *painter) write(x, y int, n uint64, count int, st *uv.Style) {
	for i := count - 1; i >= 0; i-- {
		d := n & 0xf
		p.put(x+i, y, digits[d:d+1], st)
		n >>= 4
	}
}

// numbers draws the ruler.
func (p *painter) numbers() {
	for i := range p.cols {
		st := &p.number
		if i == p.v.at%p.cols {
			st = &p.numberHere
		}
		n := uint64(i) //nolint:gosec // it's not negative
		p.write(p.digits+p.pos(i), 0, n, 2, st)
		if p.text >= 0 {
			p.write(p.text+i, 0, n, 1, st)
		}
	}
}

// row draws the bytes from off on. The matches before index match end before them. It returns
// the same for the next row.
func (p *painter) row(y, off, match int) int {
	v := p.v
	if p.offset > 0 {
		st := &p.number
		if off == v.at-v.at%p.cols {
			st = &p.numberHere
		}
		p.write(0, y, v.base+uint64(off), p.offset, st) //nolint:gosec // it's not negative
	}
	if p.text >= 0 {
		p.put(p.text-2, y, p.rule, &p.line)
	}
	var last span
	for i, b := range v.data[off:min(off+p.cols, len(v.data))] {
		var s span
		s, match = p.span(off+i, match)
		digit, text := p.kinds[kindOf(b)], p.kinds[kindOf(b)]
		glyph := p.dot
		if kindOf(b) == printable || b == ' ' {
			glyph = ascii[b : b+1]
		} else {
			text = onto(text, &p.dim)
		}
		if s.look != nothing {
			fill := &p.spans[s.look]
			digit, text = onto(digit, fill), onto(text, fill)
			if s == last {
				for x := p.pos(i-1) + p.each; i > 0 && x < p.pos(i); x++ {
					p.put(p.digits+x, y, " ", fill)
				}
			}
		}
		if last = s; off+i == v.at {
			digit, text = p.marked(digit, Digits), p.marked(text, Text)
		}
		x := p.digits + p.pos(i)
		if p.each == 2 {
			p.write(x, y, uint64(b), 2, &digit)
		} else {
			for bit := range 8 {
				p.put(x+bit, y, digits[b>>(7-bit)&1:][:1], &digit)
			}
		}
		if p.text >= 0 {
			p.put(p.text+i, y, glyph, &text)
		}
	}
	return match
}

// marked returns the style of the byte with the cursor in a pane.
func (p *painter) marked(st uv.Style, pane Pane) uv.Style {
	switch {
	case !p.focused:
		return onto(st, &p.blurred)
	case pane == p.v.Pane():
		return p.cursor
	}
	return onto(st, &p.other)
}

// onto returns st on a fill, whose colors win.
func onto(st uv.Style, fill *uv.Style) uv.Style {
	out := *fill
	if out.Fg == nil {
		out.Fg = st.Fg
		out.Attrs |= st.Attrs
	}
	return out
}

// span returns what a byte is part of.
func (p *painter) span(off, match int) (s span, next int) {
	found := &p.v.search
	for match < len(found.found) && found.found[match]+len(found.pattern) <= off {
		match++
	}
	switch {
	case off >= p.from && off < p.to:
		return span{look: selected}, match
	case match < len(found.found) && found.found[match] <= off:
		if match == found.at {
			return span{matchedCurrent, match}, match
		}
		return span{matched, match}, match
	}
	for _, i := range slices.Backward(p.ranges) {
		if r := &p.v.ranges[i]; r.has(off) {
			if look := int(inRange) + int(r.Tone); look < len(p.spans) {
				return span{lookOf(look), i}, match //nolint:gosec // there are few tones
			}
		}
	}
	return span{}, match
}
