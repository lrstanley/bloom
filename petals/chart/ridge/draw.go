// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"image"
	"image/color"
	"math"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/cells"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// painter draws the ridges, as they are in scene.
type painter struct {
	dims
	cells.Brush

	m     *Model
	st    *Styles
	look  Look
	scene scene

	from, to float64 // what's highlighted, along the axis
	fades    float64 // how much the colors fade to the back
	point    *shown  // the ridge that's pointed at, or nil
	at       float64 // where it's pointed at, along the axis
}

// buffers are what a frame needs, kept for the next one.
type buffers struct {
	inks

	ridges []shown
	// owner has what each dot shows: the line of a ridge, as its index in scene plus one, or
	// what's under the line, as the same below zero.
	owner []int16
	// hidden has the row in each column of dots from which on what's behind is hidden.
	hidden, crest []int
	labels        []drawnLabel
}

// drawnLabel is a label in the last frame: its row, and the ridge that it's of.
type drawnLabel struct{ row, seq int }

// eighths are the glyphs for the lower part of a cell.
var eighths = [...]string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

// dots returns how many dots a cell has across and down.
func dots(look Look, mk chart.Marker) (across, down int) {
	if look == Solid {
		return 1, len(eighths) - 1
	}
	return mk.Dots()
}

// Measure implements [bloom.Measurer].
func (p *painter) Measure(bloom.Size) bloom.Size { return bloom.Size{W: p.w, H: p.h} }

// Draw implements [uv.Drawable].
func (p *painter) Draw(scr uv.Screen, area uv.Rectangle) {
	if p.body.Empty() {
		s := p.m.empty
		x := max((p.w-p.Method.StringWidth(s))/2, 0)
		p.Text(scr, area, x, (p.h-1)/2, p.w-x, s, cells.Style(p.st.Empty))
		return
	}
	p.m.buf.load(p.st)
	p.trace()
	body := uv.Rectangle{Min: area.Min.Add(p.body.Min), Max: area.Min.Add(p.body.Max)}.Intersect(area)
	for y := range p.body.Dy() {
		for x := range p.body.Dx() {
			p.compose(scr, body, x, y)
		}
	}
	p.drawLabels(scr, area)
	if p.axis {
		p.drawAxis(scr, area)
	}
	if p.point != nil {
		at := p.spot()
		p.Put(scr, area, at.X, at.Y, pointGlyph, 1, cells.Style(p.st.Point))
	}
}

const pointGlyph = "●"

// trace works out what each dot shows, from the front to the back.
func (p *painter) trace() {
	b := &p.m.buf
	w, h := p.scene.w, p.scene.h
	b.owner = resized(b.owner, w*h)
	clear(b.owner)
	b.crest, b.hidden = resized(b.crest, w), resized(b.hidden, w)
	for x := range b.hidden {
		b.hidden[x] = h
	}
	// The one pointed at is in front of all others, but doesn't hide what's under it.
	for i := range p.scene.ridges {
		if s := &p.scene.ridges[i]; s == p.point {
			p.traceRidge(s, int16(i+1), false)
		}
	}
	for i := range p.scene.ridges {
		if s := &p.scene.ridges[i]; s != p.point {
			p.traceRidge(s, int16(i+1), true)
		}
	}
}

func resized[T any](s []T, n int) []T { return slices.Grow(s[:0], n)[:n] }

func (p *painter) traceRidge(s *shown, id int16, hides bool) {
	b := &p.m.buf
	w, h := p.scene.w, p.scene.h
	for x := s.left; x < s.right; x++ {
		b.crest[x] = p.scene.crest(s, x)
	}
	for x := s.left; x < s.right; x++ {
		y := b.crest[x]
		// The line goes half of the way to those beside it, and they the other half.
		top, bottom := y, y
		if p.look != Solid {
			for _, side := range [...]int{x - 1, x + 1} {
				if side < s.left || side >= s.right {
					continue
				}
				if to := b.crest[side]; to < y {
					top = min(top, (y+to+1)/2)
				} else if to > y {
					bottom = max(bottom, (y+to-1)/2)
				}
			}
		}
		end := h
		if hides {
			end = b.hidden[x]
			b.hidden[x] = min(end, top)
		}
		floor := min(s.base+1, end)
		if p.look == Solid && hides {
			floor = end
		}
		for row := top; row < max(floor, min(bottom+1, end)); row++ {
			at := &b.owner[row*w+x]
			switch {
			case *at != 0:
			case row <= bottom:
				*at = id
			default:
				*at = -id
			}
		}
	}
}

// tally counts the dots in a cell of each ridge. There are no more than 8.
type tally [8]struct {
	id int16
	n  int
}

func (t *tally) add(id int16) {
	for i := range t {
		if t[i].n == 0 || t[i].id == id {
			t[i].id = id
			t[i].n++
			return
		}
	}
}

// most returns the one with the most dots.
func (t *tally) most() int16 {
	best := t[0]
	for _, c := range t[1:] {
		if c.n > best.n {
			best = c
		}
	}
	return best.id
}

// compose draws a cell of the ridges.
func (p *painter) compose(scr uv.Screen, in uv.Rectangle, x, y int) {
	b := &p.m.buf
	var (
		lines, bodies tally
		set           uint8
		nLine, rows   int // dots of lines, and the rows that they're in, added up
		nBody         int
	)
	only := p.alone(x, y)
	for dy := range p.down {
		for dx := range p.across {
			switch id := b.owner[(y*p.down+dy)*p.scene.w+x*p.across+dx]; {
			case id > 0 && only != 0 && id != only:
			case id > 0:
				set |= 1 << (dy*p.across + dx)
				nLine, rows = nLine+1, rows+y*p.down+dy
				lines.add(id)
			case id < 0:
				nBody++
				bodies.add(-id)
			}
		}
	}
	if nLine+nBody == 0 {
		return
	}
	if p.look == Solid {
		p.composeSolid(scr, in, x, y)
		return
	}
	middle := (float64(x) + 0.5) * float64(p.across)
	var st uv.Style
	if nBody > 0 && p.look == Filled {
		// The color fills all of the cell, so there's less of it if what's filled doesn't.
		s, empty := &p.scene.ridges[bodies.most()-1], p.across*p.down-nLine-nBody
		covered := float64(nBody) / float64(nBody+empty)
		st.Bg = p.bodyColor(s, middle, (float64(y)+0.5)*float64(p.down), covered*covered)
	}
	if nLine == 0 {
		if s := &p.scene.ridges[bodies.most()-1]; st.Bg == nil && p.shaded(s, middle, nBody) {
			st.Fg = p.plainColor(s, s.along(middle), 1)
			p.Put(scr, in, x, y, shade, 1, st)
		} else if st.Bg != nil {
			p.Put(scr, in, x, y, " ", 1, st)
		}
		return
	}
	s := &p.scene.ridges[lines.most()-1]
	st.Fg = p.lineColor(s, s.along(middle), p.high(s, float64(rows)/float64(nLine)))
	st.Attrs |= p.attrs(s)
	p.Put(scr, in, x, y, p.glyph(set), 1, st)
}

// glyph returns the character for a set of dots of a line.
func (p *painter) glyph(set uint8) string {
	if p.st.Marker == chart.Octant {
		// A single dot in a corner is drawn with the one under it or over it, which would be a
		// spur on a flat line. With the one beside it, the line is only a little longer.
		const top, bottom = 0b00000011, 0b11000000
		switch set {
		case set & top:
			set = top
		case set & bottom:
			set = bottom
		}
	}
	return p.st.Marker.Glyph(set)
}

// alone returns the line that has a cell for itself, or 0 if they all show. A cell has one
// color for its lines, so others in it would look like a part of the one pointed at.
func (p *painter) alone(x, y int) int16 {
	if p.point == nil {
		return 0
	}
	for dy := range p.down {
		for dx := range p.across {
			id := p.m.buf.owner[(y*p.down+dy)*p.scene.w+x*p.across+dx]
			if id > 0 && &p.scene.ridges[id-1] == p.point {
				return id
			}
		}
	}
	return 0
}

// shade fills what's highlighted where colors can't be mixed.
const shade = "░"

// shaded reports whether a cell under the line of a ridge shows that it's highlighted.
func (p *painter) shaded(s *shown, x float64, n int) bool {
	at := s.along(x)
	return !p.m.buf.mixed && n == p.across*p.down && at >= p.from && at <= p.to
}

// attrs returns what sets a ridge apart where colors can't be mixed.
func (p *painter) attrs(s *shown) uint8 {
	switch {
	case p.m.buf.mixed:
		return 0
	case s.lift > 0.5, p.scene.dim < 0.5 && s.place < 0.5:
		return uv.AttrBold
	case p.scene.dim > 0.5, s.depth > 0.5 && ramp(p.st.Depth, p.near(s)) == nil:
		return uv.AttrFaint
	}
	return 0
}

// high returns how high a row of dots is on a ridge, from 0 to 1.
func (p *painter) high(s *shown, row float64) float64 {
	if s.tall <= 0 {
		return 0
	}
	return min(max((float64(s.base)-row)/(s.tall/max(s.grown, 0.01)), 0), 1)
}

// composeSolid draws a cell of [Solid], which has the ends of at most a few ridges.
func (p *painter) composeSolid(scr uv.Screen, in uv.Rectangle, x, y int) {
	at := func(row int) int16 {
		id := p.m.buf.owner[(y*p.down+row)*p.scene.w+x]
		return max(id, -id)
	}
	// Two colors fit: that of what's at the bottom, and that of what's over it.
	below := at(p.down - 1)
	n := 1
	for n < p.down && at(p.down-1-n) == below {
		n++
	}
	above := below
	if n < p.down {
		above = at(0)
	}
	paint := func(id int16, from, to int) color.Color {
		if id == 0 {
			return nil
		}
		s := &p.scene.ridges[id-1]
		return p.bodyColor(s, float64(x)+0.5, float64(y*p.down)+float64(from+to)/2, 1)
	}
	var st uv.Style
	glyph := " "
	switch fg, bg := paint(below, p.down-n, p.down), paint(above, 0, p.down-n); {
	case n == p.down:
		st.Bg = fg
	case fg == nil: // the ridge ends within the cell
		glyph, st.Fg, st.Attrs = eighths[n], bg, uv.AttrReverse
	default:
		glyph, st.Fg, st.Bg = eighths[n], fg, bg
	}
	p.Put(scr, in, x, y, glyph, 1, st)
}

// spot returns the cell of the place that's pointed at.
func (p *painter) spot() image.Point {
	s := p.point
	w := s.right - s.left
	x := min(s.left+int(p.at*float64(w)), s.right-1)
	return image.Pt(x/p.across, p.scene.crest(s, x)/p.down).Add(p.body.Min)
}

// drawLabels draws the labels of the ridges at their left ends.
func (p *painter) drawLabels(scr uv.Screen, area uv.Rectangle) {
	b := &p.m.buf
	b.labels = b.labels[:0]
	if p.labels == 0 {
		return
	}
	draw := func(s *shown, st uv.Style) {
		row := s.base / p.down
		b.labels = append(b.labels, drawnLabel{row, s.e.seq})
		// Its column depends on its row alone, so that it doesn't move between two rows.
		left := p.scene.leftOf(min((row+1)*p.down, p.scene.h) - 1)
		end := p.body.Min.X + left/p.across - 1
		w := min(s.e.width, p.labels-1)
		p.Text(scr, area, end-w, row+p.body.Min.Y, w, s.e.label, st)
	}
	taken := -1
	if p.point != nil {
		taken = p.point.base / p.down
		draw(p.point, cells.Style(p.st.LabelPointed))
	}
	plain := cells.Style(p.st.Label)
	row, last := -1, p.scene.last()
	for i := range p.scene.ridges {
		s := &p.scene.ridges[i]
		there := p.labeled(s)
		// One that's coming in waits at the front until the next has made room. One that's going
		// waits at the back, where the others catch up with it.
		if there == 0 || s.place > last || s.place < 0 && !p.roomBehind(i) {
			continue
		}
		if s.base/p.down == row {
			continue // they pass each other
		}
		row = s.base / p.down
		if row == taken || s.e.label == "" {
			continue
		}
		st := plain
		if b.mixed && st.Fg != nil {
			v := there * s.there * (1 - fadeBack*s.depth*p.fades) * (1 - fadeOther*p.scene.dim)
			st.Fg = b.color(b.page.to(channels(st.Fg), v))
		}
		draw(s, st)
	}
}

// roomBehind reports whether the next ridge behind one that has a label leaves room for that
// of the one.
func (p *painter) roomBehind(i int) bool {
	for j := i + 1; j < len(p.scene.ridges); j++ {
		if s := &p.scene.ridges[j]; s.place <= p.scene.last() && p.labeled(s) > 0 {
			return float64(p.scene.ridges[i].base-s.base) >= p.labelGap()
		}
	}
	return true
}

// labelGap returns how many dots two labels are apart at least. If the ridges move, there's a
// row between them. Otherwise some gaps would have one and others none, and those with one
// would seem to run through the labels.
func (p *painter) labelGap() float64 {
	if p.m.keep > 0 {
		return float64(2 * p.down)
	}
	return float64(p.down)
}

// labeled returns how much of its label a ridge has, from 0 to 1. Where they're too close
// together, every second one has none, and further back three of four, and so on. As the
// ridges move back they only get closer, so that each label goes once and doesn't come back.
func (p *painter) labeled(s *shown) float64 {
	i := p.m.newest - s.e.seq // so that the one at the front of a still chart has one
	if i == 0 {
		return 1 // no other has one for longer
	}
	// The next one that has a label for as long or longer is this many behind it.
	next := i & -i
	place := max(s.place, 0)
	base, _, _ := p.scene.at(place)
	behind, _, _ := p.scene.at(place + float64(next))
	room := (base-behind-p.labelGap())/float64(p.down) + 1e-9
	switch {
	case room < 0:
		return 0
	case p.scene.tilt == 0 || p.m.keep == 0:
		return 1 // it stays as far from the others as it is
	}
	return blend.Smoothstep(0.15 + room/(0.5*p.scene.tilt))
}

// drawAxis draws the values of the axis. Where there isn't room for all, the one pointed at
// goes first, and then the ends of what's highlighted.
func (p *painter) drawAxis(scr uv.Screen, area uv.Rectangle) {
	var buf [4]image.Point
	taken := buf[:0]
	put := func(text string, at float64, st uv.Style, slack int) {
		w := p.Method.StringWidth(text)
		x := p.body.Min.X + int(at*float64(p.body.Dx()-1)+0.5) - (w-1)/2
		x = max(min(x, p.w-w), 0)
		for _, t := range taken {
			if x < t.Y+slack && t.X < x+w+slack {
				return
			}
		}
		taken = append(taken, image.Pt(x, x+w))
		p.Text(scr, area, x, p.body.Max.Y, w, text, st)
	}
	m := p.m
	if p.point != nil {
		put(m.fit.Text(m.fit.Value(p.at)), p.at, cells.Style(p.st.TickPointed), 1)
	}
	if h := m.highlight; h.on {
		st := cells.Style(p.st.Tick)
		st.Fg = m.buf.toneColor(h.tone)
		for _, v := range [...]float64{h.from, h.to} {
			if at := m.fit.At(v); at > 0 && at < 1 {
				put(m.fit.Text(v), at, st, 1)
			}
		}
	}
	tick := cells.Style(p.st.Tick)
	const least = 9 // columns for a label
	for n := max(p.body.Dx()/least, 2); n > 0; n-- {
		ticks := m.fit.Ticks(n)
		end, fits := math.MinInt, true
		for _, t := range ticks {
			w := ansi.StringWidth(t.Label)
			x := int(m.fit.At(t.Value)*float64(p.body.Dx()-1)) - (w-1)/2
			if t.Label != "" && x <= end {
				fits = false
			}
			end = max(end, x+w+1)
		}
		if !fits && n > 1 {
			continue
		}
		for _, t := range ticks {
			if t.Label != "" {
				put(t.Label, m.fit.At(t.Value), tick, 2)
			}
		}
		return
	}
}
