// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"math"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/limit"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// minSpark is the width in cells that a sparkline keeps before its labels are left out,
// if its values need as much.
const minSpark = 4

// sparkDrawn is what's used again to draw a sparkline.
type sparkDrawn struct {
	dots    Canvas
	cells   *canvas.Canvas
	columns []sparkColumn
}

// sparkColumn is what a column of dots shows, or a column of cells for blocks.
type sparkColumn struct {
	any  bool
	at   float64 // how high it is, from 0 to 1
	v    float64 // the value there, or the nearest one if it's between two
	rank sparkRank
}

// sparkRank says which value a column shows. A higher one comes before the others that
// share the column, however high those are.
type sparkRank uint8

const (
	sparkOther sparkRank = iota
	sparkLowest
	sparkHighest
)

// sparkSpan is the scale of a sparkline fitted to its values, and which of them are the
// extremes, or -1 if there are none.
type sparkSpan struct {
	y         Scale
	high, low int
}

// fitSpark fits y to values.
func fitSpark(y Scale, values []float64, lowest bool) sparkSpan {
	e, high, low := y.Extent(), -1, -1
	for i, v := range values {
		if !finite(v) || e.positive && v <= 0 { // which has no place on the scale
			continue
		}
		if high < 0 || v >= values[high] {
			high = i
		}
		if low < 0 || v <= values[low] {
			low = i
		}
	}
	if high >= 0 {
		e.Add(values[high], values[low])
	}
	if !lowest {
		e.Add(0)
	}
	return sparkSpan{y: y.Fit(e), high: high, low: low}
}

// sparkLevel returns how many of n steps the place at of a scale is high. The start of the
// scale has one, so that it isn't a gap. Anything above that has more, if the steps are fine
// enough for that to be nearly true.
func sparkLevel(at float64, n int) int {
	k := 1 + int(math.Round(min(max(at, 0), 1)*float64(n-1)))
	if at > 0 && n >= eighths {
		k = max(k, 2)
	}
	return k
}

// room returns how many values there's room for.
func (s *Sparkline) room() int { return max(s.data.keep, s.data.len()) }

// dots returns the dots it's drawn with.
func (st *SparklineStyles) dots() Marker {
	if !st.Look.cells() {
		return st.Marker
	}
	return Block
}

// natural returns how many cells the values need.
func (s *Sparkline) natural(st *SparklineStyles) int {
	if s.width > 0 {
		return s.width
	}
	n, _ := st.dots().Dots()
	return (s.room() + n - 1) / n
}

// sparkText is a label as it's shown.
type sparkText struct {
	text  string
	style lipgloss.Style
	w     int
	least int // the cells it takes, even if it's shorter
}

func (t *sparkText) width() int { return max(t.w, t.least) }

// texts returns the labels.
func (s *Sparkline) texts(st *SparklineStyles, sp *sparkSpan, method ansi.Method) []sparkText {
	ys := s.data.ys
	if s.labels == 0 || len(ys) == 0 {
		return nil
	}
	write := func(v float64, glyph string, own lipgloss.Style) sparkText {
		pen, mark := st.level(s.limits, v)
		if !finite(v) {
			mark = ""
		} else if s.limits != (limit.Limits{}) && style.HasColor(pen.Color) {
			own = own.Foreground(pen.Color)
		}
		if glyph != "" {
			glyph += " "
		}
		text := glyph + sp.y.Text(v) + mark
		return sparkText{text: text, style: own, w: method.StringWidth(text)}
	}
	out := make([]sparkText, 0, len(sparkLabels))
	if s.labels&SparkLast != 0 {
		t := write(ys[len(ys)-1], "", st.Value)
		if sp.high >= 0 {
			// The width of the sparkline shouldn't change as often as that of its value does.
			t.least = max(method.StringWidth(sp.y.Text(ys[sp.high])), method.StringWidth(sp.y.Text(ys[sp.low])))
			if s.limits != (limit.Limits{}) {
				t.least += max(method.StringWidth(st.WarnMark), method.StringWidth(st.DangerMark))
			}
		}
		out = append(out, t)
	}
	if s.labels&SparkHigh != 0 && sp.high >= 0 {
		out = append(out, write(ys[sp.high], st.HighGlyph, st.High))
	}
	if s.labels&SparkLow != 0 && sp.low >= 0 {
		out = append(out, write(ys[sp.low], st.LowGlyph, st.Low))
	}
	return out
}

// labeled returns how many cells the values and their labels need.
func (s *Sparkline) labeled(st *SparklineStyles, method ansi.Method) int {
	sp, w := fitSpark(s.y, s.data.ys, s.lowest), s.natural(st)
	texts := s.texts(st, &sp, method)
	for i := range texts {
		w += max(st.Gap, 0) + texts[i].width()
	}
	return w
}

// Layout implements [bloom.Child]. The labels are at the end of the last row.
func (s *Sparkline) Layout(ctx bloom.Context) bloom.Child {
	st := s.styles.Ref(ctx)
	sp := fitSpark(s.y, s.data.ys, s.lowest)
	trace := &sparkTrace{s: s, st: st, sp: sp}
	texts := s.texts(st, &sp, ctx.WidthMethod())

	least, slot := min(s.natural(st), minSpark), bloom.Fill(trace)
	if s.width > 0 {
		least, slot = s.width, bloom.Fixed(s.width, trace)
	}
	left := ctx.Width() - least
	parts := append(make([]bloom.Child, 0, 1+len(texts)), slot)
	tip := ""
	for i := range texts {
		t := &texts[i]
		w := t.width()
		if left -= st.Gap + w; left < 0 {
			rest := make([]string, 0, len(texts))
			for j := i; j < len(texts); j++ {
				rest = append(rest, texts[j].text)
			}
			tip = strings.Join(rest, "  ")
			break
		}
		pad := strings.Repeat(" ", w-t.w)
		label := bloom.Text(pad + t.style.Render(t.text)).NoWrap()
		parts = append(parts, bloom.Fixed(w, label).Align(bloom.End))
	}
	row := bloom.Row(parts...).Gap(st.Gap)
	if tip != "" {
		row = row.Tooltip(tip)
	}
	return bloom.Column(bloom.Fixed(min(s.height, ctx.Height()), row))
}

// sparkTrace is a sparkline without its labels.
type sparkTrace struct {
	s  *Sparkline
	st *SparklineStyles
	sp sparkSpan
}

// Measure implements [bloom.Measurer].
func (t *sparkTrace) Measure(bloom.Size) bloom.Size {
	return bloom.Size{W: t.s.natural(t.st), H: t.s.height}
}

// Layout implements [bloom.Child].
func (t *sparkTrace) Layout(ctx bloom.Context) bloom.Child {
	w, h := min(ctx.Width(), maxCells), min(ctx.Height(), t.s.height)
	if w <= 0 || h <= 0 || t.sp.high < 0 {
		return nil
	}
	return bloom.Text(t.draw(w, h)).NoWrap()
}

// draw returns the sparkline in w×h cells.
func (t *sparkTrace) draw(w, h int) string {
	d := &t.s.drawn
	d.dots.Reset(w, h, t.st.dots())
	t.arrange(w * d.dots.across)
	if t.st.Look.cells() && t.st.Marker == ASCII {
		d.dots.marker = ASCII // for its glyphs, as there are no dots
	}
	switch t.st.Look {
	case SparkBlocks:
		t.blocks(h)
	case SparkHorizon:
		t.horizon(h)
	case SparkLine, SparkArea:
		t.trace(h)
	case SparkWins:
	}
	if d.cells == nil {
		d.cells = canvas.New(w, h, ansi.GraphemeWidth) // its glyphs are one cell wide to any method
	}
	d.cells.Resize(w, h)
	d.dots.Draw(d.cells, d.cells.Bounds())
	if t.st.Look == SparkWins {
		t.wins(h)
	}
	return d.cells.Render()
}

// arrange puts the values in n columns.
//
// The place of a value is counted from the first one ever, and then moved so that the
// last is at the right. When a new one comes in, the others therefore move by whole
// columns, all at once, and the shape doesn't flicker.
func (t *sparkTrace) arrange(n int) {
	s := t.s
	cols := slices.Grow(s.drawn.columns[:0], n)[:n]
	clear(cols)
	s.drawn.columns = cols
	ys, gone, room := s.data.ys, s.data.gone, s.room()
	// A line with more columns than values goes from one to the next. Blocks are wider.
	joined := !t.st.Look.cells() && room > 1 && room < n
	place := func(i int) (from, to int) {
		if joined {
			at := (gone + i) * (n - 1) / (room - 1)
			return at, at
		}
		from = (gone + i) * n / room
		return from, max(from, (gone+i+1)*n/room-1)
	}
	_, end := place(len(ys) - 1)
	before := end - (n - 1)
	signed := t.st.Look.signed()
	marks := s.extremes && !signed && s.limits == (limit.Limits{}) && ys[t.sp.high] > ys[t.sp.low]

	on, px, pat, pv := false, 0, 0.0, 0.0 // the value before
	for i, v := range ys {
		at := t.sp.y.at(v)
		if !finite(at) {
			on = false
			continue
		}
		at = min(max(at, 0), 1)
		from, to := place(i)
		// If several share a column, the oldest can be just before the first one, which they
		// then share too.
		from, to = max(from-before, 0), max(to-before, 0)
		rank := sparkOther
		switch {
		case marks && i == t.sp.high:
			rank = sparkHighest
		case marks && i == t.sp.low:
			rank = sparkLowest
		}
		for c := from; c <= to; c++ {
			o := &cols[c]
			higher := v >= o.v
			if signed {
				higher = math.Abs(v) >= math.Abs(o.v)
			}
			if !o.any || rank > o.rank || rank == o.rank && higher {
				*o = sparkColumn{any: true, at: at, v: v, rank: rank}
			}
		}
		for c := px + 1; on && joined && c < from; c++ {
			k := float64(c-px) / float64(from-px)
			near := pv
			if k >= 0.5 {
				near = v
			}
			cols[c] = sparkColumn{any: true, at: pat + (at-pat)*k, v: near}
		}
		on, px, pat, pv = true, from, at, v
	}
}

// colors returns the color of a cell with columns cols, and that of what's under its top.
func (t *sparkTrace) colors(cols []sparkColumn) (top, under color.Color) {
	most, rank := &cols[0], sparkOther
	for i := range cols {
		c := &cols[i]
		if c.any && (!most.any || c.v > most.v) {
			most = c
		}
		rank = max(rank, c.rank)
	}
	pen, _ := t.st.level(t.s.limits, most.v)
	switch rank {
	case sparkHighest:
		return t.st.High.GetForeground(), pen.Fill
	case sparkLowest:
		return t.st.Low.GetForeground(), pen.Fill
	case sparkOther:
	}
	return pen.Color, pen.Fill
}

// blocks draws the columns as bars of eighths.
func (t *sparkTrace) blocks(h int) {
	d := &t.s.drawn
	for x := range d.columns {
		if c := d.columns[x : x+1]; c[0].any {
			col, _ := t.colors(c)
			d.dots.bar(x, 1, 0, sparkLevel(c[0].at, h*eighths), paint{color: col})
		}
	}
}

// horizon draws the columns as bars that are folded over at each of the bands.
func (t *sparkTrace) horizon(h int) {
	d, n := &t.s.drawn, h*eighths
	zero := t.sp.y.at(0)
	if !finite(zero) {
		zero = 0
	}
	zero = min(max(zero, 0), 1)
	most := max(zero, 1-zero)
	for x := range d.columns {
		c := &d.columns[x]
		far := min(math.Abs(c.at-zero)/most, 1)
		if !c.any || far == 0 {
			continue
		}
		bands := t.st.Bands
		if c.at < zero {
			bands = t.st.BelowBands
		}
		if len(bands) == 0 {
			continue
		}
		band := min(int(far*float64(len(bands))), len(bands)-1)
		long := int(math.Round((far*float64(len(bands)) - float64(band)) * float64(n)))
		fill := func(from, to, band int) {
			if c.at < zero { // they hang from the top
				from, to = n-to, n-from
			}
			d.dots.bar(x, 1, from, to, paint{color: bands[band]})
		}
		if band > 0 {
			fill(0, n, band-1)
		} else {
			long = max(long, 1) // however small it is, it isn't zero
		}
		fill(0, long, band)
	}
}

// wins draws on which side of zero the columns are, right on the cells.
func (t *sparkTrace) wins(h int) {
	d := &t.s.drawn
	up, down, draw, full := "▀", "▄", "─", fullBlock
	if t.st.Marker == ASCII {
		up, down, draw, full = "+", "-", ".", "#"
	}
	cell := uv.Cell{Width: 1}
	for x := range d.columns {
		c := &d.columns[x]
		if !c.any {
			continue
		}
		// The rows that are all its own, and the glyph of the one that both sides share.
		first, last, half := 0, h/2, up
		cell.Style.Fg = t.st.Pen.Color
		switch {
		case c.v < 0:
			first, last, half = h-h/2, h, down
			cell.Style.Fg = t.st.Below.Color
		case c.v == 0:
			last, half = 0, draw
			cell.Style.Fg = t.st.Pen.Fill
		}
		cell.Content = full
		for y := first; y < last; y++ {
			d.cells.SetCell(x, y, &cell)
		}
		if h%2 == 1 || c.v == 0 {
			cell.Content = half
			d.cells.SetCell(x, (h-1)/2, &cell)
		}
	}
}

// boxes draws the columns as a line of [Box], each part in the color of where it goes to.
func (t *sparkTrace) boxes(h int) {
	c, cols := &t.s.drawn.dots, t.s.drawn.columns
	row := func(x int) float64 { return float64(h - sparkLevel(cols[x].at, h)) }
	for x := range cols {
		if !cols[x].any {
			continue
		}
		col, _ := t.colors(cols[x : x+1])
		from := x
		if x > 0 && cols[x-1].any {
			from = x - 1
		}
		c.Line(float64(from), row(from), float64(x), row(x), Pen{Color: col})
	}
}

// trace draws the columns as a line, and fills what's under it for an area.
func (t *sparkTrace) trace(h int) {
	if t.st.Look == SparkLine && t.st.Marker == Box {
		t.boxes(h)
		return
	}
	c, cols := &t.s.drawn.dots, t.s.drawn.columns
	dots := h * c.down
	row := func(x int) int { return dots - sparkLevel(cols[x].at, dots) }
	for first := 0; first < len(cols); first += c.across {
		cell := cols[first : first+c.across]
		top, under := t.colors(cell)
		ink, fill := c.ink(top), c.ink(under)
		highest := dots
		for x := first; x < first+c.across; x++ {
			if cols[x].any {
				highest = min(highest, row(x))
			}
		}
		for x := first; x < first+c.across; x++ {
			if !cols[x].any {
				continue
			}
			at := row(x)
			from, to := at, at
			if t.st.Look == SparkArea {
				to = dots - 1
			} else {
				// Each side goes halfway to the next.
				for _, by := range [...]int{x - 1, x + 1} {
					if by < 0 || by >= len(cols) || !cols[by].any {
						continue
					}
					o := row(by)
					switch {
					case o > at+1:
						to = max(to, at+(o-at)/2)
					case o < at-1:
						from = min(from, at-(at-o-1)/2)
					}
				}
			}
			for y := from; y <= to; y++ {
				if t.st.Look == SparkArea && y/c.down > highest/c.down {
					c.set(x, y, fill)
				} else {
					c.set(x, y, ink)
				}
			}
		}
	}
}
