// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image"
	"image/color"
	"math"
	"slices"

	"bloomfx.dev/bloom"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Bars is a [Mark] with a bar for each value, from zero to the value. Make one
// with [NewBars]:
//
//	chart.NewPlot(
//		chart.NewSeries("requests", chart.NewBars(420, 610, 910)),
//		chart.NewSeries("errors", chart.NewBars(80, 160, 310)),
//	).X(chart.Categories("Mon", "Tue", "Wed"))
//
// A plot puts the bars of its series side by side, or on top of each other with
// [Plot.Stacked]. When a series is hidden, the others take its room. The bars go
// across if the plot's y-axis has [Categories], and up otherwise.
//
// Bars end at an eighth of a cell, whatever the plot's [Marker], except for
// [Block] and [ASCII], which only have whole cells. They're behind lines and points.
//
// A mark of yours can have bars inside. They don't share their room with other
// series then, and have no values at their ends.
type Bars struct {
	values, at []float64
	color      func(i int, v float64) color.Color
}

// NewBars returns bars for values, at 0, 1, 2 and so on. Those are the places of
// [Categories]. A value that isn't a number has no bar.
func NewBars(values ...float64) *Bars { return &Bars{values: values} }

// SetValues replaces the values.
func (b *Bars) SetValues(values ...float64) *Bars { b.values = values; return b }

// At sets where the bars are, for example at times from [Unix], in order. Each
// is as wide as the two nearest to each other allow.
func (b *Bars) At(at ...float64) *Bars { b.at = at; return b }

// Color sets fn to return the color of each bar, for example one of a [Ramp],
// in place of the color of the series. i is the index of its value, v.
func (b *Bars) Color(fn func(i int, v float64) color.Color) *Bars { b.color = fn; return b }

// Key implements [Keyed].
func (b *Bars) Key(pen Pen) string {
	if pen.Dash == Solid {
		return Square.Glyph()
	}
	return usual.textures[int(pen.Dash)%numDashes]
}

// Extent implements [Mark].
func (b *Bars) Extent(x, y *Extent) {
	g := barGroup{sideways: y.categories && !x.categories}
	g.add(0, b)
	g.arrange()
	g.extent(x, y)
}

// Draw implements [Mark].
func (b *Bars) Draw(a *Area) {
	g := a.bars
	if g == nil || g.lane(a.series) < 0 { // it's inside of another mark
		g = &barGroup{sideways: sideways(&a.XScale, &a.YScale)}
		g.add(a.series, b)
		g.arrange()
	}
	g.draw(a, b)
}

// barGroup is all of the bars in a plot, which share the room.
type barGroup struct {
	sideways, stacked bool
	width, gap        int
	values            bool
	label             lipgloss.Style

	series []int     // the series that have bars, and aren't hidden
	pieces [][]piece // the bars of each
	step   float64   // from one place to the next
	stacks map[float64]stack

	written []written // the values so far
	crowded bool      // one is too wide, or two touch

	lo, hi float64 // the places in sight
}

// written is the value of a bar, and the cells it takes.
type written struct {
	text  string
	cells image.Rectangle
}

// piece is a bar, from one value to another. If its value isn't a number,
// neither is to.
type piece struct{ at, from, to float64 }

// stack is what's at one place: how far it goes up and down, and the last
// series with a bar there.
type stack struct {
	up, down float64
	last     int
}

// reset empties g, and keeps its memory.
func (g *barGroup) reset() {
	g.series, g.pieces, g.written = g.series[:0], g.pieces[:0], g.written[:0]
	g.crowded = false
	clear(g.stacks)
}

func (g *barGroup) add(series int, b *Bars) {
	n := len(g.pieces)
	g.pieces = slices.Grow(g.pieces, 1)[:n+1] // which can have memory from before
	ps := g.pieces[n][:0]
	for i, v := range b.values {
		at := float64(i)
		if b.at != nil {
			if i >= len(b.at) {
				break
			}
			at = b.at[i]
		}
		if !finite(v) || !finite(at) {
			v = math.NaN()
		}
		ps = append(ps, piece{at: at, to: v})
	}
	g.series, g.pieces[n] = append(g.series, series), ps
}

// arrange puts the bars on top of each other if they're stacked, and finds the
// distance between them.
func (g *barGroup) arrange() {
	g.step = math.Inf(1)
	if g.stacked && g.stacks == nil {
		g.stacks = map[float64]stack{}
	}
	for lane, ps := range g.pieces {
		for i := range ps {
			p := &ps[i]
			if i > 0 {
				if d := math.Abs(p.at - ps[i-1].at); d > 0 { // which NaN isn't
					g.step = min(g.step, d)
				}
			}
			if !g.stacked || math.IsNaN(p.to) {
				continue
			}
			s := g.stacks[p.at]
			end := &s.up
			if p.to < 0 {
				end = &s.down
			}
			p.from, p.to = *end, *end+p.to
			*end, s.last = p.to, lane
			g.stacks[p.at] = s
		}
	}
	if !finite(g.step) {
		g.step = 1
	}
}

// extent adds what the bars cover, and along them only what the bars in sight do.
func (g *barGroup) extent(x, y *Extent) {
	if g.sideways {
		x, y = y, x
	}
	g.lo, g.hi = x.Within()
	for _, ps := range g.pieces {
		for _, p := range ps {
			if !math.IsNaN(p.to) {
				x.Add(p.at-g.step/2, p.at+g.step/2)
			}
			if g.shows(p) {
				y.Add(0, p.to)
			}
		}
	}
}

// shows reports whether p is a bar in sight.
func (g *barGroup) shows(p piece) bool {
	return !math.IsNaN(p.to) && p.at+g.step/2 > g.lo && p.at-g.step/2 < g.hi
}

// farthest returns the highest and the lowest end of a bar in sight, or 0.
func (g *barGroup) farthest() [2]float64 {
	var lo, hi float64
	for _, ps := range g.pieces {
		for _, p := range ps {
			if g.shows(p) {
				lo, hi = min(lo, p.to), max(hi, p.to)
			}
		}
	}
	return [2]float64{hi, lo}
}

// lane returns the place of a series in the group, or -1.
func (g *barGroup) lane(series int) int {
	for lane, s := range g.series {
		if s == series {
			return lane
		}
	}
	return -1
}

// total returns the value that's written at the end of p, in a lane, and
// where that end is. It reports false if it's written elsewhere.
func (g *barGroup) total(lane int, p piece) (v, end float64, ok bool) {
	if !g.stacked {
		return p.to, p.to, true
	}
	s := g.stacks[p.at]
	if end = s.up; end == 0 {
		end = s.down
	}
	return s.up + s.down, end, s.last == lane
}

// cellSlack makes up for what float64s lose, so that bars whose sides are at
// half a cell are all rounded alike.
const cellSlack = 1e-6

func roundCell(v float64) int { return int(math.Floor(v + 0.5 + cellSlack)) }

// slot is how the bars at one place share its cells.
type slot struct {
	cells      float64 // the room at one place
	n          int     // bars side by side
	width, gap int     // in cells
}

func (g *barGroup) slot(cells float64) slot {
	s := slot{cells: cells, n: max(len(g.series), 1), gap: max(g.gap, 0)}
	if g.stacked {
		s.n = 1
	}
	between := max(0.3*cells, 1) // from one place to the next
	s.width = max(int(math.Floor((cells-between-float64(s.gap*(s.n-1)))/float64(s.n)+cellSlack)), 1)
	if g.width > 0 {
		s.width = min(s.width, g.width)
	}
	if float64(s.size()) > cells {
		s.gap = 0
	}
	return s
}

// size returns how many cells the bars at one place take.
func (s slot) size() int { return s.n*s.width + (s.n-1)*s.gap }

// start returns the first cell of a lane at the place whose middle is mid.
func (s slot) start(mid float64, lane int) int {
	if float64(s.size()) > max(s.cells, 1) {
		// They don't fit, so they cover each other rather than those of the
		// places beside them.
		return int(math.Floor(mid - s.cells/2 + float64(lane)*s.cells/float64(s.n) + cellSlack))
	}
	return roundCell(mid-float64(s.size())/2) + lane*(s.width+s.gap)
}

// ruler turns values into cells for the bars of an area.
type ruler struct {
	places, ends *Scale // of where the bars are, and of their values
	lanes, long  int    // the cells across the bars, and along them
	sideways     bool
}

func (g *barGroup) ruler(a *Area) ruler {
	cols, rows := a.Canvas.Cells()
	if g.sideways {
		return ruler{places: &a.YScale, ends: &a.XScale, lanes: rows, long: cols, sideways: true}
	}
	return ruler{places: &a.XScale, ends: &a.YScale, lanes: cols, long: rows}
}

// mid returns where a value is in the cells across the bars.
func (r *ruler) mid(v float64) float64 {
	at := r.places.At(v)
	if r.sideways {
		at = 1 - at
	}
	return at * float64(r.lanes)
}

// end returns where a value is along the bars, in eighths, to the nearest of so many.
func (r *ruler) end(v float64, whole int) int {
	at := r.ends.At(v)
	if math.IsNaN(at) {
		return 0
	}
	return int(math.Round(min(max(at, 0), 1)*float64(r.long*eighths/whole))) * whole
}

// cells returns how many cells a step from one place to the next has.
func (r *ruler) cells(step float64) float64 {
	cells := math.Abs(r.mid(step) - r.mid(0))
	if !finite(cells) { // the places are on a log scale
		return 1
	}
	return cells
}

// draw draws the bars of b, which is a.series.
func (g *barGroup) draw(a *Area, b *Bars) {
	c, lane := a.Canvas, g.lane(a.series)
	c.bars.sideways = g.sideways
	r := g.ruler(a)
	ends, lanes := r.ends, r.lanes
	whole := 1 // the least that a bar can grow by, in eighths
	if c.marker == Block || c.marker == ASCII {
		whole = eighths
	}
	mid, end := r.mid, func(v float64) int { return r.end(v, whole) }
	s := g.slot(r.cells(g.step))

	for i, p := range g.pieces[lane] {
		at := mid(p.at)
		if math.IsNaN(p.to) || !finite(at) {
			continue
		}
		from, to := end(p.from), end(p.to)
		if tip := ends.At(p.to); from == to && p.from != p.to && tip >= 0 && tip <= 1 && !g.stacked {
			// However small a value is, it isn't nothing.
			if to += whole; p.to < p.from {
				to -= 2 * whole
			}
		}
		if s := g.stacks[p.at]; p.from == 0 && from != to && from/eighths == to/eighths &&
			from%eighths != 0 && to%eighths != 0 && (s.up == 0 || s.down == 0) {
			// No glyph is empty at both ends, so the bar starts at the side of
			// the cell that zero is on, unless a stack goes the other way there.
			if from -= from % eighths; p.to < p.from {
				from += eighths
			}
		}
		fill := paint{color: a.Pen.Color, dash: a.Pen.Dash}
		if b.color != nil && !a.faded {
			fill.color = b.color(i, b.values[i])
		}
		first := s.start(at, lane%s.n) // a stack has only one
		c.bar(first, s.width, from, to, fill)
		g.hit(a, i, b.values[i], p.at, at, s, first, from, to)
		if first+s.width <= 0 || first >= lanes {
			continue // out of sight, and so is its value
		}
		if v, tip, ok := g.total(lane, p); ok && g.values {
			if g.stacked {
				to = end(tip)
			}
			g.write(a, ends.Text(v), tip < 0, s, first, to)
		}
	}
}

// hit makes a bar something to point at. mid is the middle of its place, and
// first its first cell across. from and to are where it starts and ends, in
// eighths.
func (g *barGroup) hit(a *Area, index int, v, place, mid float64, s slot, first, from, to int) {
	perCol, perRow := float64(a.Canvas.across), float64(a.Canvas.down)
	h := hit{series: a.series, index: index, boxed: true}
	// As far past the bars on one side as on the other.
	past := max(int(s.cells+cellSlack)-s.size(), 0) / 2
	h.band[0] = s.start(mid, 0) - past
	h.band[1] = max(s.start(mid, s.n-1)+s.width, h.band[0]+1) + past
	lo, hi := float64(first), float64(first+s.width)
	if g.sideways {
		h.x, h.y = v, place
		along := func(e int) float64 { return min(max(float64(e)/eighths*perCol-0.5, 0), float64(a.w-1)) }
		h.at = [2]float64{along(to), mid*perRow - 0.5}
		h.box = [4]float64{along(min(from, to)), lo * perRow, along(max(from, to)), hi*perRow - 1}
	} else {
		h.x, h.y = place, v
		along := func(e int) float64 {
			return min(max(float64(a.h)-float64(e)/eighths*perRow-0.5, 0), float64(a.h-1))
		}
		h.at = [2]float64{mid*perCol - 0.5, along(to)}
		h.box = [4]float64{lo * perCol, along(max(from, to)), hi*perCol - 1, along(min(from, to))}
	}
	a.hits = append(a.hits, h)
}

// write puts the value of a bar past its end, which is in eighths. It only shows
// with [barGroup.show].
func (g *barGroup) write(a *Area, text string, down bool, s slot, first, end int) {
	if g.crowded {
		return
	}
	w := ansi.StringWidth(text)
	room := s.width + s.gap
	if s.n == 1 {
		room = max(s.width, int(s.cells+cellSlack)-1)
	}
	if !g.sideways && w > room {
		g.crowded = true
		return
	}
	_, rows := a.Canvas.Cells()
	var x, y int
	if g.sideways {
		y = first + (s.width-1)/2
		if x = (end+eighths-1)/eighths + 1; down {
			x = max(end/eighths-1-w, 0)
		}
	} else {
		x = first + int(math.Floor(float64(s.width-w)/2))
		if y = rows - (end+eighths-1)/eighths - 1; down {
			y = rows - end/eighths
		}
		y = min(max(y, 0), rows-1)
	}
	x = max(x, 0)
	for i := range g.written {
		if image.Rect(x-1, y, x+w+1, y+1).Overlaps(g.written[i].cells) {
			g.crowded = true
			return
		}
	}
	g.written = append(g.written, written{text: text, cells: image.Rect(x, y, x+w, y+1)})
}

// show labels the bars with their values, once all are drawn. If there
// isn't room for all of them, it shows none, because the others would look like
// all there are.
func (g *barGroup) show(a *Area) {
	if g.crowded {
		return
	}
	for i := range g.written {
		at := g.written[i].cells.Min
		a.Label(float64(at.X*a.Canvas.across), float64(at.Y*a.Canvas.down), bloom.Start, g.written[i].text, g.label)
	}
}
