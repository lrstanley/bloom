// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"image"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/drawfocus"
)

const (
	// unlimited is the room of a heatmap without a limit to it, as when a [bloom.Scroll]
	// measures what's in it.
	unlimited = 1 << 15
	// readoutWidth is the least room for the readout beside the legend. With less, it's
	// under it.
	readoutWidth = 30
	// leastBody is how many rows of cells are worth having labels around them.
	leastBody = 3

	barWidth  = 10 // of the legend of a continuous scale, if there's room
	leastBar  = 3
	legendGap = 3 // between the legend and the readout
	swatch    = 2 // the width of a color in the legend
)

// dims is where the parts of a heatmap are, and how much of it fits.
type dims struct {
	w, h int
	// cell is the size of a cell, in columns and in units. There are units of them to
	// a row of the terminal.
	cell  image.Point
	units int
	// body is where the cells are, labels how wide those of the rows are, and head
	// whether there are any over the columns.
	body   image.Rectangle
	labels int
	head   bool
	// off is the first column and row in sight, and sight how many are.
	off, sight image.Point
	// foot is how many rows are under the cells. The legend is legend columns wide, and
	// the colors of a continuous scale in it bar.
	foot, legend, bar int
}

// dims works out what fits in avail.
func (m *Model) dims(st *Styles, avail bloom.Size) dims {
	size := m.data.size()
	d := dims{units: 1, cell: image.Pt(2, 1), labels: m.labels, head: m.heads}
	if size.X == 0 || size.Y == 0 || m.fit.empty {
		d.w, d.h = min(m.method.StringWidth(m.empty), avail.W), min(1, avail.H)
		d.off = m.drawn.off // for when there are values again
		return d
	}
	look := st.look()
	if look == Half {
		d.units, d.cell.X = 2, 1
	}
	least := d.cell
	if m.cell != nil {
		d.cell = *m.cell
	}

	// The labels of the rows take at most a third of the width.
	if room := avail.W / 3; d.labels > room {
		if d.labels = room; room < 3 {
			d.labels = 0
		}
	}
	// Beside them is a column for a bracket, and for the arrows if not all rows fit.
	left := d.labels
	if left > 0 || look == Squares || d.lines(size.Y) > avail.H {
		left++
	}
	if d.cell.X == 0 {
		d.cell.X = least.X
		if avail.W < unlimited {
			d.cell.X = max((avail.W-left)/size.X, least.X)
		}
	}
	d.sight.X = size.X
	moreX := left+size.X*d.cell.X > avail.W
	if moreX {
		// There are arrows on both sides.
		left = d.labels + 1
		d.sight.X = max((avail.W-left-1)/d.cell.X, 1)
	}
	right := left + d.sight.X*d.cell.X

	// Under the cells is what doesn't fit beside each other.
	d.legend, d.bar = m.legendWidth(look), barWidth
	if over := d.legend - avail.W; over > 0 && m.fit.kind == continuous {
		over = min(over, barWidth-leastBar)
		d.legend, d.bar = d.legend-over, d.bar-over
	}
	wide := right
	switch readout := !m.unread; {
	case !readout && d.legend > 0:
		d.foot, wide = 1, max(wide, left+d.legend)
	case readout && d.legend == 0:
		d.foot, wide = 1, max(wide, left+readoutWidth)
	case readout:
		d.foot = 1
		if all := left + d.legend + legendGap + readoutWidth; all <= avail.W {
			wide = max(wide, all)
		} else {
			d.foot, wide = 2, max(wide, left+d.legend)
		}
	}
	if moreX {
		wide = max(wide, right+1)
	}
	d.w = min(wide, avail.W)

	m.stack(&d, size.Y, avail.H)
	top := 0
	if d.head {
		top = 1
	}
	lines := d.lines(d.sight.Y)
	d.body = image.Rect(left, top, right, top+lines)
	d.h = min(top+lines+d.foot, avail.H)

	d.off = m.offset(size, d.sight)
	return d
}

// lines returns how many rows of the terminal some rows of cells take, at least.
func (d *dims) lines(rows int) int { return (rows*max(d.cell.Y, 1) + d.units - 1) / d.units }

// stack works out what fits in a height of h. If all rows do once what's around them is
// gone, it goes. Otherwise it's there as long as some rows are too.
func (m *Model) stack(d *dims, rows, h int) {
	head := 0
	if d.head {
		head = 1
	}
	if d.cell.Y == 0 {
		d.cell.Y = 1
		if h < unlimited {
			d.cell.Y = max((h-head-d.foot)*d.units/rows, 1)
		}
	}
	need := d.lines(rows)
	if need > h {
		need = leastBody
	}
	if need+head+d.foot > h && d.foot == 2 {
		d.foot, d.legend = 1, 0
	}
	if need+head+d.foot > h {
		d.foot, d.legend = 0, 0
	}
	if need+head > h {
		d.head, head = false, 0
	}
	d.sight.Y = max(min((h-head-d.foot)*d.units/d.cell.Y, rows), 1)
}

// offset returns the first column and row in sight.
func (m *Model) offset(size, sight image.Point) image.Point {
	one := func(off, cur, size, sight int) int {
		if m.follow {
			off = max(min(off, cur), cur-sight+1)
		}
		return max(min(off, size-sight), 0)
	}
	return image.Pt(one(m.drawn.off.X, m.cur.X, size.X, sight.X), one(m.drawn.off.Y, m.cur.Y, size.Y, sight.Y))
}

// rect returns where a cell is, in cells of the terminal.
func (d *dims) rect(c image.Point) image.Rectangle {
	c = c.Sub(d.off)
	x, y := c.X*d.cell.X, c.Y*d.cell.Y
	return image.Rect(x, y/d.units, x+d.cell.X, (y+d.cell.Y+d.units-1)/d.units).Add(d.body.Min)
}

// arrow is a mark for cells out of sight, and by the way to them.
type arrow struct {
	at    image.Point
	glyph string
	by    image.Point
}

// arrows returns those for the cells out of sight.
func (d *dims) arrows(size image.Point) []arrow {
	var out []arrow
	b, middle := d.body, (d.body.Min.Y+d.body.Max.Y-1)/2
	add := func(show bool, x, y int, glyph string, by image.Point) {
		if show {
			out = append(out, arrow{image.Pt(x, y), glyph, by})
		}
	}
	add(d.off.X > 0, b.Min.X-1, middle, "‹", image.Pt(-1, 0))
	add(d.off.X+d.sight.X < size.X, b.Max.X, middle, "›", image.Pt(1, 0))
	add(d.off.Y > 0, b.Min.X-1, b.Min.Y, "↑", image.Pt(0, -1))
	add(d.off.Y+d.sight.Y < size.Y, b.Min.X-1, b.Max.Y-1, "↓", image.Pt(0, 1))
	return out
}

// ends returns the text at the ends of the legend.
func (m *Model) ends() (low, high string) {
	switch s := &m.fit; {
	case m.named:
		return m.low, m.high
	case s.kind == quantiles || s.kind == fixed:
		return "Less", "More"
	default:
		return m.write(s.lo), m.write(s.hi)
	}
}

func (m *Model) legendWidth(look Look) int {
	if m.unkeyed {
		return 0
	}
	w := barWidth
	if m.fit.kind != continuous {
		w = m.fit.n * swatch
		if look == Squares {
			w-- // the last has a gap of its own
		}
	}
	low, high := m.ends()
	for _, s := range []string{low, high} {
		if s != "" {
			w += m.method.StringWidth(s) + 1
		}
	}
	return w
}

// write returns a value as text on one line.
func (m *Model) write(v float64) string { return clean(m.format(v)) }

// Measure implements [bloom.Measurer]. The size fits all of the cells, if there's room for
// them.
func (m *Model) Measure(avail bloom.Size) bloom.Size {
	st := m.styles.Get()
	d := m.dims(&st, avail)
	return bloom.Size{W: d.w, H: d.h}
}

// Layout implements [bloom.Child]. If not all of the cells fit, those around the cursor
// show, with arrows where there are more. If there's little height, the readout and the
// legend go first, and then the labels of the columns.
//
// Layout remembers where the cells are, for the handlers it makes. It doesn't change the
// heatmap otherwise. The handlers do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	if ctx.Width() <= 0 || ctx.Height() <= 0 {
		return nil
	}
	if method := ctx.WidthMethod(); method != m.method {
		m.method = method
		m.measure()
	}
	st := m.styles.Ref(ctx)
	d := m.dims(st, ctx.Size())
	m.drawn = d
	p := &painter{
		m: m, st: st, dims: d, look: st.look(), mixes: st.mixes(), method: m.method,
		focused: drawfocus.Shown(ctx, m.Focused(), m.focus),
	}
	p.over, p.hovered = m.over()
	p.pointed, p.pointing = m.pointed(p.focused)

	node := bloom.Drawable(p).ID(m.id).On(
		on.Hover(m.onHover), on.Mouse(m.onMouse), on.ClickAt(m.onClick), on.ScrollAt(m.onWheel),
	)
	// With the model's focus, the Root moves the focus to this node on a click, and
	// gives it keys while it has the focus. Without, the node would get keys wherever
	// the focus is, so it has them only while it's focused.
	if m.focus != nil || m.focused {
		node = node.Keys(m.handlers()...)
	}
	if m.focus != nil {
		node = node.Focusable()
	}
	placed := bloom.Column(bloom.Fixed(d.h, bloom.Row(bloom.Fixed(d.w, node))))
	if m.tip == nil || !p.pointing || !d.shows(p.pointed) {
		return placed
	}
	tip := m.tip(m.data.cell(p.pointed))
	if tip == nil {
		return placed
	}
	return bloom.Overlay(placed, bloom.Layer(bloom.Box(st.Tip, tip)).
		AnchorTo(m.id, bloom.Right).AnchorIn(d.rect(p.pointed)).AnchorAlign(bloom.Center).
		Float().Inert())
}

// shows reports whether a cell is in sight.
func (d *dims) shows(c image.Point) bool {
	return c.In(image.Rectangle{Min: d.off, Max: d.off.Add(d.sight)})
}
