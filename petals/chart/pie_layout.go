// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image"
	"math"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/parts"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

const (
	// minPie is the least width of a circle. With less room, it's a strip.
	minPie = 8
	// roomyPie is the width that a circle keeps if its legend can be made narrower.
	roomyPie = 16
	// naturalPie is the width of one with no limit to its room.
	naturalPie = 24
	// around is how many parts a circle has, for the sizes of its slices.
	around = 1440
	// edgeSlack is less than any length that matters. Dots that are right on an edge, but for
	// rounding, are on the same side of it on every machine.
	edgeSlack = 1e-6
)

// ring is where a circle goes. Lengths are in columns, and since a cell is about twice as
// high as wide, a row counts as two. A strip has no radius.
type ring struct {
	cols, rows int
	r, inner   float64 // the radii of its edges
	lift       float64 // how far slices can stick out of it
}

// ringFor returns the largest circle that's at most cols wide.
func ringFor(st *PieStyles, cols int) ring {
	cols -= cols % 2 // so that it's the same on either side
	g := ring{cols: cols, rows: cols / 2}
	g.lift = min(max(st.Lift, 0), float64(cols)/16)
	g.r = float64(cols)/2 - g.lift
	if st.Look == Donut {
		g.inner = g.r * (1 - min(max(st.Thickness, 0.05), 1))
	}
	return g
}

// inHole reports whether the middle of a cell is in the hole.
func (g ring) inHole(x, y int) bool {
	return math.Hypot(float64(x)+0.5-float64(g.cols)/2, 2*float64(y)+1-float64(g.rows)) < g.inner
}

// room returns how many cells fit across the hole, over a number of rows in the middle.
func (g ring) room(rows int) int {
	half := float64(rows + (g.rows+rows)%2) // half as high as rows, which counts twice
	if half >= g.inner {
		return 0
	}
	return int(2 * math.Sqrt(g.inner*g.inner-half*half))
}

// drawnPie is a pie as it was last drawn.
type drawnPie struct {
	canvas  *Canvas
	art     pieArt // what's on the canvas
	focused bool   // the keys show which slice they're on
}

// pieArt draws the circle or the strip, once it's known where that goes.
type pieArt struct {
	to     *drawnPie
	ring   ring
	marker Marker
	gap    float64
	paints []paint // of each slice

	grow, glide style.Transition
	// ends is where each slice ends, of around, or for a strip, in eighths of a cell.
	ends  []int
	lifts []float64
}

// place puts the slices where they are now.
func (p *pieArt) place(m *Pie) {
	now := m.now()
	shown, g := m.glide.all(p.glide, now), &p.ring
	if p.lifts = m.lift.all(p.grow, now); len(p.lifts) != len(shown) {
		p.lifts = make([]float64, len(shown)) // the slices were replaced since
	}
	if g.r == 0 {
		p.ends = parts.Ends(shown, g.cols*eighths, eighths)
		return
	}
	// The smallest slice is still about a column wide away from the middle, or with dots
	// as large as a cell, a row high.
	wide := 1 + max(p.gap, 0)
	if p.marker == Block {
		wide++
	}
	p.ends = parts.Ends(shown, around, max(int(math.Ceil(wide*around/(math.Pi*max(g.r+g.inner, g.r*1.5)))), 1))
}

// under returns the slice that's in a cell now, or -1. Its pattern may have no dot there.
func (m *Pie) under(x, y int) int {
	art := m.drawn.art
	if !image.Pt(x, y).In(image.Rect(0, 0, art.ring.cols, art.ring.rows)) {
		return -1
	}
	art.place(m)
	return art.sliceAt(x, y)
}

// sliceAt returns the slice in a cell, or -1.
func (p *pieArt) sliceAt(x, y int) int {
	if p.ring.r == 0 {
		return slices.IndexFunc(p.ends, func(end int) bool { return end > x*eighths+eighths/2 })
	}
	of, n := p.dots(x, y)
	return p.mostOf(of[:n])
}

// same reports whether p looks like o.
func (p *pieArt) same(o *pieArt) bool {
	return p.ring == o.ring && p.marker == o.marker && p.gap == o.gap &&
		slices.Equal(p.ends, o.ends) && slices.Equal(p.lifts, o.lifts) &&
		slices.EqualFunc(p.paints, o.paints, func(a, b paint) bool { return a.key() == b.key() })
}

// Draw implements [uv.Drawable].
func (p *pieArt) Draw(scr uv.Screen, area image.Rectangle) {
	c := p.to.canvas
	if p.same(&p.to.art) { // which is most frames, as something else changed
		c.Draw(scr, area)
		return
	}
	p.to.art = *p
	if p.ring.r > 0 {
		c.Reset(p.ring.cols, p.ring.rows, p.marker)
		p.circle(c)
	} else {
		c.Reset(p.ring.cols, p.ring.rows, Block)
		c.bars.sideways = true
		from := 0
		for i, end := range p.ends {
			c.bar(0, c.rows, from, end, p.paints[i])
			from = end
		}
	}
	c.Draw(scr, area)
}

// circle draws the slices around the middle of c.
func (p *pieArt) circle(c *Canvas) {
	if p.marker == Block {
		// Its patterns are shades, as a cell is too large to be a dot of one.
		c.bars.sideways = true
		for cell := range c.cols * c.rows {
			x, y := cell%c.cols, cell/c.cols
			if i := p.sliceAt(x, y); i >= 0 {
				c.bar(y, 1, x*eighths, (x+1)*eighths, p.paints[i])
			}
		}
		return
	}
	inks := make([]uint16, len(p.paints))
	for i := range inks {
		inks[i] = c.ink(p.paints[i].color)
	}
	for cell := range c.cols * c.rows {
		x0, y0 := cell%c.cols*c.across, cell/c.cols*c.down
		of, n := p.dots(cell%c.cols, cell/c.cols)
		// A cell of braille has the color of the last dot drawn in it, so the slice with
		// the most room comes last, whatever its pattern.
		top := p.mostOf(of[:n])
		for _, last := range [...]bool{false, true} {
			for j, i := range of[:n] {
				if i >= 0 && (i == top) == last && textured(p.paints[i].dash, x0+j%c.across, y0+j/c.across) {
					c.set(x0+j%c.across, y0+j/c.across, inks[i])
				}
			}
		}
	}
}

// dots returns the slice of each of the n dots of a cell, or -1.
func (p *pieArt) dots(x, y int) (of [8]int, n int) {
	across, down := p.marker.Dots()
	for j := range across * down {
		of[j] = p.sliceOf(
			float64(x)+(float64(j%across)+0.5)/float64(across),
			float64(y)+(float64(j/across)+0.5)/float64(down),
		)
	}
	return of, across * down
}

// size returns how large slice i is, of around.
func (p *pieArt) size(i int) int {
	if i == 0 {
		return p.ends[0]
	}
	return p.ends[i] - p.ends[i-1]
}

// mostOf returns the slice that most of the dots are of, or of two with as many, the
// smaller one. It's -1 if they're all of none.
func (p *pieArt) mostOf(of []int) int {
	best, most := -1, 0
	for j, i := range of {
		if i < 0 || slices.Contains(of[:j], i) {
			continue
		}
		n := 0
		for _, o := range of {
			if o == i {
				n++
			}
		}
		if n > most || n == most && p.size(i) < p.size(best) {
			best, most = i, n
		}
	}
	return best
}

// sliceOf returns the slice that has the dot at x, y, in cells, or -1.
func (p *pieArt) sliceOf(x, y float64) int {
	g := &p.ring
	right, up := x-float64(g.cols)/2, float64(g.rows)-2*y
	r := math.Sqrt(right*right + up*up)
	if r < g.inner-edgeSlack || r > g.r+g.lift+edgeSlack {
		return -1
	}
	at := math.Atan2(right, up) / (2 * math.Pi) // clockwise from the top
	if at < 0 {
		at++
	}
	at = at*around + edgeSlack
	i, from := 0, 0
	for ; i < len(p.ends) && at >= float64(p.ends[i]); i++ {
		from = p.ends[i]
	}
	if i == len(p.ends) || r > g.r+g.lift*p.lifts[i]+edgeSlack {
		return -1
	}
	if p.gap > 0 && p.ends[i]-from < around {
		// How far it is from the nearer side of the slice.
		side := min(at-float64(from), float64(p.ends[i])-at, around/4)
		if r*math.Sin(side*2*math.Pi/around) < p.gap/2-edgeSlack {
			return -1
		}
	}
	return i
}

// textured reports whether a slice with a pattern has the dot at x, y.
func textured(d Dash, x, y int) bool {
	switch d {
	case Dashed:
		return (x+y)%2 == 0
	case Dotted:
		return x%2 == 0 && y%2 == 0
	case DashDot:
		return (x+y)%4 != 0
	case Solid:
	}
	return true
}

// key returns the glyph of a slice in the legend, in its color.
func (st *PieStyles) key(pen Pen) string {
	glyph := Circle.Glyph()
	switch {
	case st.Look == Strip:
		glyph = new(Bars).Key(pen)
	case pen.Dash != Solid:
		across, down := st.Marker.Dots()
		set := 0
		for j := range across * down {
			if textured(pen.Dash, j%across, j/across) {
				set |= 1 << j
			}
		}
		if across*down == 1 { // one dot can't show it
			glyph = usual.textures[int(pen.Dash)%numDashes]
		} else {
			glyph = st.Marker.glyphs()[set]
		}
	}
	return lipgloss.NewStyle().Foreground(pen.Color).Render(st.Marker.keyOf(glyph))
}

// pens returns the pen of each slice as it's drawn now.
func (m *Pie) pens(st *PieStyles) []Pen {
	out := make([]Pen, len(m.slices))
	for i := range out {
		pen := st.pen(i, &m.slices[i])
		if m.selected >= 0 && !m.lift.stands(i) {
			if blend.Apart(pen.Fill, pen.Color) {
				pen.Color = pen.Fill
			} else if style.HasColor(st.Faded.Color) {
				pen.Color = st.Faded.Color
			}
		}
		out[i] = pen
	}
	return out
}

// stands reports whether slice i is pointed at or selected.
func (l *lifts) stands(i int) bool { return i == l.lit || i == l.selected }

// Layout implements [bloom.Child]. In little room, the legend goes below the pie, then
// shows fewer names, and then goes away. A circle with too little room is a strip.
//
// Layout keeps what it drew, to find what's under the pointer. It doesn't change the pie
// otherwise. The handlers it makes do, when they run.
func (m *Pie) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	m.drawn.focused = drawfocus.Visible(ctx, m.Focused(), m.focus)
	m.raise(st.Grow, false)
	m.method = ctx.WidthMethod()

	var node bloom.FlexNode
	if m.total > 0 {
		w, h := ctx.Width(), ctx.Height()
		if w >= unlimited {
			w = defaultWidth
		}
		if h >= unlimited {
			h = naturalPie/2 + len(m.slices)
		}
		if w <= 0 || h <= 0 {
			return nil
		}
		node = m.arrange(st, w, h)
	} else {
		node = bloom.Column(bloom.Text(m.empty).Style(st.Empty).Truncate())
	}
	node = node.ID(m.id)
	// With the model's focus, the Root moves the focus to this node on a click, and
	// gives it keys while it has the focus. Without, the node would get keys wherever
	// the focus is, so it has them only while it's focused.
	if m.focus != nil || m.focused {
		node = node.Keys(m.handlers()...)
	}
	if m.focus != nil {
		node = node.Focusable()
	}
	return node
}
