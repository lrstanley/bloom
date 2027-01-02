// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image"
	"image/color"
	"math"
	"math/bits"
	"reflect"
	"slices"

	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Canvas is a grid of dots smaller than cells, to draw shapes on. Each
// [Marker] has its own number of dots to a cell.
//
// Places are in dots, from 0,0 at the top left. They can be fractions, which
// are rounded to the nearest dot, and anything off the canvas is left out. A
// place that isn't a number draws nothing.
//
// A [Plot] gives its marks a canvas. To draw one by itself, for example for a
// gauge, place it with [bloom.View]:
//
//	c := chart.NewCanvas(20, 5, chart.Braille)
//	w, h := c.Size()
//	c.Line(0, float64(h-1), float64(w-1), 0, chart.Pen{Color: red})
//	return bloom.View(c)
//
// [bloom.View]: https://pkg.go.dev/bloomfx.dev/bloom#View
type Canvas struct {
	marker       Marker
	cols, rows   int // in cells
	across, down int // dots in a cell

	// dots has the ink of each dot, cell by cell, and top the last ink drawn
	// in each cell. An ink is an index in inks plus one, or 0 for no dot. It
	// has behind added if [Canvas.Fill] drew it.
	dots, top []uint16
	inks      []color.Color
	known     map[color.Color]uint16 // the ink of each color
	lines     []bool                 // whether each ink drew more than fills

	// points has the shape in each cell, if there is one.
	points []point

	// arms has the sides that the line in each cell goes on to, with its dash, for [Box].
	arms []uint8

	// stems are the thin and thick lines in each cell, for candles and the like.
	stems []stem

	// tints has what's behind all else in each cell.
	tints []tint

	// owners has the series that last drew in each cell, plus one, or 0 for none.
	// A fill only counts once it's claimed. series is the one that draws now.
	owners []uint16
	series uint16

	bars barLayer
}

// The sides of a cell that a line of [Box] goes on to. Above them in a byte is its dash.
const (
	armUp uint8 = 1 << iota
	armRight
	armDown
	armLeft
	armed     // there's a line, or a single dot
	dashShift = 5
	allArms   = armUp | armRight | armDown | armLeft
)

// stem is what a line that's thin or thick fills of a cell, in halves: the upper and the
// lower one, or the left and the right one if it goes across. Without a stem, its ink is 0.
type stem struct {
	ink    uint16
	halves [2]stemSize
	across bool
	level  uint8 // of a line across: 1 if it's high in the cell, 2 in the middle, 3 low
	cut    bool  // it's cut out of a bar of the same color
}

type stemSize uint8

const (
	noStem stemSize = iota
	thinStem
	thickStem
	wideStem // as wide as the cell
)

// point is the shape in a cell. Without one, its ink is 0.
type point struct {
	ink   uint16
	shape Shape
}

// behind marks the ink of dots that are behind the others.
const behind = 1 << 15

// maxCells is the most cells a canvas has on a side, which is more than any
// screen.
const maxCells = 1 << 12

// NewCanvas returns an empty canvas of cols×rows cells.
func NewCanvas(cols, rows int, m Marker) *Canvas {
	c := &Canvas{}
	c.Reset(cols, rows, m)
	return c
}

// Reset clears the canvas, and changes its size and marker. It keeps the
// canvas's memory, so one that's drawn for every frame can be used again.
func (c *Canvas) Reset(cols, rows int, m Marker) {
	c.marker, c.cols, c.rows = m, min(max(cols, 0), maxCells), min(max(rows, 0), maxCells)
	c.across, c.down = m.Dots()
	n := c.cols * c.rows
	c.top = slices.Grow(c.top[:0], n)[:n]
	c.points = slices.Grow(c.points[:0], n)[:n]
	c.owners = slices.Grow(c.owners[:0], n)[:n]
	c.dots = slices.Grow(c.dots[:0], n*c.across*c.down)[:n*c.across*c.down]
	clear(c.top)
	clear(c.points)
	clear(c.owners)
	c.series = 0
	// Few charts have these, so they're empty until they're used.
	c.arms, c.stems, c.tints = c.arms[:0], c.stems[:0], c.tints[:0]
	clear(c.dots)
	clear(c.inks)
	clear(c.known)
	c.inks, c.lines = c.inks[:0], c.lines[:0]
	c.bars.reset()
}

// Marker returns how the canvas draws its dots.
func (c *Canvas) Marker() Marker { return c.marker }

// Size returns the size of the canvas in dots.
func (c *Canvas) Size() (w, h int) { return c.cols * c.across, c.rows * c.down }

// Cells returns the size of the canvas in cells.
func (c *Canvas) Cells() (cols, rows int) { return c.cols, c.rows }

// ink returns the ink for col.
func (c *Canvas) ink(col color.Color) uint16 {
	switch {
	case !style.HasColor(col):
		col = nil
	case !reflect.TypeOf(col).Comparable():
		col = color.RGBA64Model.Convert(col)
	}
	last := len(c.inks)
	if last > 0 && c.inks[last-1] == col { // which is the likeliest
		return uint16(last) //nolint:gosec // limited below
	}
	if ink, ok := c.known[col]; ok {
		return ink
	}
	if last < behind-1 {
		if c.known == nil {
			c.known = map[color.Color]uint16{}
		}
		last++
		c.inks, c.lines = append(c.inks, col), append(c.lines, false)
		c.known[col] = uint16(last) //nolint:gosec // limited above
	}
	return uint16(last) //nolint:gosec // limited above
}

// set draws the dot at x, y, which must be on the canvas.
func (c *Canvas) set(x, y int, ink uint16) {
	cell := y/c.down*c.cols + x/c.across
	if ink&behind == 0 {
		c.lines[ink-1] = true
		c.owners[cell] = c.series
	}
	if p := &c.points[cell]; p.ink != 0 && p.ink != ink && ink&behind == 0 {
		*p = point{}
	}
	if len(c.arms) > 0 && ink&behind == 0 {
		c.arms[cell] = 0
	}
	dot := &c.dots[cell*c.across*c.down+y%c.down*c.across+x%c.across]
	if ink&behind == 0 || *dot == 0 || *dot&behind != 0 {
		*dot = ink
	}
	if top := &c.top[cell]; ink&behind == 0 || *top == 0 || *top&behind != 0 {
		*top = ink
	}
}

// Dot draws the dot at x, y in col.
func (c *Canvas) Dot(x, y float64, col color.Color) {
	c.Rect(x, y, x, y, col)
	if c.marker == Box {
		if i, ok := c.cellAt(x, y); ok {
			c.arm(i, c.ink(col), armed)
		}
	}
}

// cellAt returns the cell of a place in dots. It reports false if it's off the canvas.
func (c *Canvas) cellAt(x, y float64) (i int, ok bool) {
	w, h := c.Size()
	col, _, ok := span(x, x, w)
	row, _, ok2 := span(y, y, h)
	return row/c.down*c.cols + col/c.across, ok && ok2
}

// room returns s with one for each of the canvas's cells. They're empty if they're new.
func room[T any](c *Canvas, s []T) []T {
	n := c.cols * c.rows
	if len(s) == n {
		return s
	}
	s = slices.Grow(s[:0], n)[:n]
	clear(s)
	return s
}

// arm adds sides to the line in cell i, or starts another one there in place of that of
// another series or color.
func (c *Canvas) arm(i int, ink uint16, arms uint8) {
	c.arms = room(c, c.arms)
	was := c.arms[i]
	if c.top[i] != ink || c.owners[i] != c.series {
		was = 0
	}
	c.set(i%c.cols, i/c.cols, ink) // a cell is a dot, and this clears its arms
	c.arms[i] = was | arms
}

// box draws a line with the characters of [Box]: across to each next column, and then up
// or down to where the line is there.
func (c *Canvas) box(x0, y0, x1, y1 float64, pen Pen) {
	ink := c.ink(pen.Color)
	dash := uint8(int(pen.Dash)%numDashes)<<dashShift | armed //nolint:gosec // there are few
	if x0 > x1 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	round := func(v float64, n int) int { return min(max(int(math.Round(v)), 0), n-1) }
	first, last := round(x0, c.cols), round(x1, c.cols)
	x, y := first, round(y0, c.rows)
	c.arm(y*c.cols+x, ink, dash)
	for x <= last {
		to := round(y1, c.rows)
		if x < last {
			to = round(y0+(y1-y0)*(float64(x)-x0)/(x1-x0), c.rows)
		}
		if x == first && first != last {
			to = y
		}
		for y != to {
			step, out, in := 1, armDown, armUp
			if to < y {
				step, out, in = -1, armUp, armDown
			}
			c.arm(y*c.cols+x, ink, dash|out)
			y += step
			c.arm(y*c.cols+x, ink, dash|in)
		}
		if x == last {
			return
		}
		c.arm(y*c.cols+x, ink, dash|armRight)
		x++
		c.arm(y*c.cols+x, ink, dash|armLeft)
	}
}

// boxed returns the glyph of arms in cell i.
func (c *Canvas) boxed(i int, arms uint8) string {
	s, dash := c.marker.signs(), int(arms>>dashShift)
	x, y := i%c.cols, i/c.cols
	switch arms & allArms {
	case armLeft, armRight, armLeft | armRight:
		if Dash(dash) == DashDot && x%2 == 1 {
			dash = int(Dotted)
		}
		return s.boxAcross[dash]
	case armUp | armDown:
		if Dash(dash) == DashDot && y%2 == 1 {
			dash = int(Dotted)
		}
		return s.boxDown[dash]
	}
	return s.box[arms&allArms]
}

// stem draws a thin or a thick line in one color from one half of a cell to another, in a
// column of cells, or in a row if it goes across. Where there are both, the thick one is
// over the thin one.
func (c *Canvas) stem(lane, from, to int, across bool, size stemSize, col color.Color) {
	lanes, long := c.cols, c.rows*2
	if across {
		lanes, long = c.rows, c.cols*2
	}
	from, to = max(min(from, to), 0), min(max(from, to), long-1)
	if lane < 0 || lane >= lanes || from > to {
		return
	}
	c.stems = room(c, c.stems)
	ink := c.ink(col)
	for at := from; at <= to; at++ {
		i := at/2*c.cols + lane
		if across {
			i = lane*c.cols + at/2
		}
		s := &c.stems[i]
		if s.ink != ink || s.across != across {
			*s = stem{ink: ink, across: across}
		}
		s.halves[at%2] = max(s.halves[at%2], size)
		c.points[i] = point{}
		c.owners[i] = c.series
	}
}

// glyph returns the glyph of s.
func (s *stem) glyph(set *signs) string {
	a, b := s.halves[0], s.halves[1]
	switch {
	case s.level > 0:
		return set.levels[s.level-1]
	case a == wideStem && b == wideStem:
		return set.full
	case a == wideStem:
		return set.wideUpper
	case b == wideStem:
		return set.wideLower
	case s.across:
		return set.stemsAcross[a][b]
	}
	return set.stemsUp[a][b]
}

// tint is what's behind all else in a cell. Without it, its ink is 0.
type tint struct {
	ink   uint16
	shade shading
}

// shading is how a tint shows.
type shading uint8

const (
	// tinted is the background of the cell. The others are glyphs, for where the color would
	// be too strong for that, or there's none. They only show if there's nothing else.
	tinted shading = iota
	lightShade
	darkShade
)

// shadingOf returns how the fill of a pen shows as a tint.
func shadingOf(pen Pen) shading {
	if blend.Apart(pen.Fill, pen.Color) {
		return tinted
	}
	return lightShade
}

// tint puts the fill of pen behind what's in a cell.
func (c *Canvas) tint(i int, pen Pen, shade shading) {
	c.tints = room(c, c.tints)
	c.tints[i] = tint{ink: c.ink(pen.Fill), shade: shade}
}

// tinted returns cell i with its tint. was is what the screen has there, which can be seen
// through it.
func (c *Canvas) tinted(i int, glyph string, st uv.Style, was *uv.Cell) (string, uv.Style) {
	t := &c.tints[i]
	if t.ink == 0 {
		return glyph, st
	}
	back := c.color(t.ink)
	switch {
	case glyph == "" && t.shade == tinted:
		if glyph = " "; was != nil && was.Width == 1 {
			glyph, st = was.Content, was.Style
		}
	case glyph == "":
		set := c.marker.signs()
		if glyph = set.shade; t.shade == darkShade {
			glyph = set.textures[Dashed]
		}
		return glyph, uv.Style{Fg: back}
	case t.shade != tinted:
		return glyph, st
	}
	if st.Bg == nil && !blend.Same(st.Fg, back) { // or the glyph would be gone
		st.Bg = back
	}
	return glyph, st
}

// Point draws the shape of pen in its color, in the whole cell that x, y is in.
// It's how to show single values that aren't joined by a line, since the shape
// tells series apart without colors too.
//
// A cell shows only the last shape drawn in it. The shape is over the dots
// there, except for those drawn later in another color, unless by
// [Canvas.Fill].
func (c *Canvas) Point(x, y float64, pen Pen) {
	if cell, ok := c.cellAt(x, y); ok {
		c.points[cell] = point{ink: c.ink(pen.Color), shape: pen.Shape}
		c.owners[cell] = c.series
	}
}

// claim makes a cell with a fill that of the series that draws now, as if it were
// more than a fill. What's in front of the fill stays with its own series.
func (c *Canvas) claim(cell int) {
	if c.top[cell]&behind != 0 && c.points[cell].ink == 0 {
		c.owners[cell] = c.series
	}
}

// pointed reports whether there's a shape in a cell, which must be on the canvas.
func (c *Canvas) pointed(cell image.Point) bool { return c.points[cell.Y*c.cols+cell.X].ink != 0 }

// ownerAt returns the series that's drawn at a cell, or right beside it, since
// lines are thin. It's -1 if there's none.
func (c *Canvas) ownerAt(x, y int) int {
	for _, by := range [...]image.Point{{}, {Y: -1}, {Y: 1}, {X: -1}, {X: 1}} {
		if p := by.Add(image.Pt(x, y)); p.In(image.Rect(0, 0, c.cols, c.rows)) {
			if o := c.owners[p.Y*c.cols+p.X]; o != 0 {
				return int(o) - 1
			}
		}
	}
	return -1
}

// At reports whether there's a dot at x, y, and its color.
func (c *Canvas) At(x, y int) (col color.Color, ok bool) {
	if w, h := c.Size(); x < 0 || y < 0 || x >= w || y >= h {
		return nil, false
	}
	ink := c.dots[(y/c.down*c.cols+x/c.across)*c.across*c.down+y%c.down*c.across+x%c.across]
	if ink == 0 {
		return nil, false
	}
	return c.color(ink), true
}

func (c *Canvas) color(ink uint16) color.Color { return c.inks[ink&^behind-1] }

// Rect fills the dots from x0, y0 to x1, y1 in col, with both of those in it.
func (c *Canvas) Rect(x0, y0, x1, y1 float64, col color.Color) {
	c.rect(x0, y0, x1, y1, c.ink(col))
}

// Fill is [Canvas.Rect] for what's behind the rest, such as the area under
// a line. It leaves the dots that are there already, unless Fill drew them too.
//
// Most cells can only show one color. One with dots of both a line and a fill
// then has only those of the line, which stays sharp. A fill in the color of
// a line, as where colors can't be mixed, is shaded so that the line shows.
func (c *Canvas) Fill(x0, y0, x1, y1 float64, col color.Color) {
	c.rect(x0, y0, x1, y1, c.ink(col)|behind)
}

func (c *Canvas) rect(x0, y0, x1, y1 float64, ink uint16) {
	w, h := c.Size()
	left, right, ok := span(x0, x1, w)
	top, bottom, ok2 := span(y0, y1, h)
	if !ok || !ok2 {
		return
	}
	for y := top; y <= bottom; y++ {
		for x := left; x <= right; x++ {
			c.set(x, y, ink)
		}
	}
}

// span returns the first and the last of n dots between a and b. It reports
// false if there are none.
func span(a, b float64, n int) (first, last int, ok bool) {
	if a > b {
		a, b = b, a
	}
	a, b = math.Round(a), math.Round(b)
	// Written so that NaN fails too.
	if !(a <= float64(n-1) && b >= 0) { //nolint:staticcheck // see above
		return 0, 0, false
	}
	return int(max(a, 0)), int(min(b, float64(n-1))), true
}

// Line draws a line from x0, y0 to x1, y1, in the color and the dash of pen.
func (c *Canvas) Line(x0, y0, x1, y1 float64, pen Pen) {
	w, h := c.Size()
	x0, y0, x1, y1, ok := clip(x0, y0, x1, y1, float64(w), float64(h))
	if !ok {
		return
	}
	if c.marker == Box {
		c.box(x0, y0, x1, y1, pen)
		return
	}
	ink := c.ink(pen.Color)
	dx, dy := x1-x0, y1-y0
	steep := math.Abs(dy) > math.Abs(dx)
	n := int(math.Ceil(max(math.Abs(dx), math.Abs(dy))))
	for i := range n + 1 {
		t := 0.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		x := min(max(int(math.Round(x0+t*dx)), 0), w-1)
		y := min(max(int(math.Round(y0+t*dy)), 0), h-1)
		along := x
		if steep {
			along = y
		}
		if pen.Dash.on(along) {
			c.set(x, y, ink)
		}
	}
}

// clip cuts a line to what's on a canvas of w×h dots. It reports false if
// none of it is, or if an end isn't a finite number.
func clip(x0, y0, x1, y1, w, h float64) (cx0, cy0, cx1, cy1 float64, ok bool) {
	dx, dy := x1-x0, y1-y0
	if w <= 0 || h <= 0 || math.IsNaN(dx-dx) || math.IsNaN(dy-dy) { // Inf-Inf is NaN too
		return 0, 0, 0, 0, false
	}
	// A dot covers half a dot on every side of its place.
	from, to := 0.0, 1.0
	for _, e := range [4][2]float64{{-dx, x0 + 0.5}, {dx, w - 0.5 - x0}, {-dy, y0 + 0.5}, {dy, h - 0.5 - y0}} {
		switch p, q := e[0], e[1]; {
		case p == 0 && q < 0:
			return 0, 0, 0, 0, false
		case p < 0:
			from = max(from, q/p)
		case p > 0:
			to = min(to, q/p)
		}
	}
	if from > to {
		return 0, 0, 0, 0, false
	}
	return x0 + from*dx, y0 + from*dy, x0 + to*dx, y0 + to*dy, true
}

// look returns the glyph of cell i and its style, or "" if it's empty.
func (c *Canvas) look(i int) (glyph string, st uv.Style) {
	glyph, fg, bg := c.cell(i)
	if glyph == "" {
		return c.bars.cell(i, c.marker.signs())
	}
	// A bar goes on behind the dots.
	if back := c.bars.behind(i); bg == nil && blend.Apart(fg, back) {
		bg = back
	}
	st = uv.Style{Fg: fg, Bg: bg}
	if len(c.stems) > 0 && c.stems[i].cut {
		st.Attrs = uv.AttrReverse
	}
	return glyph, st
}

// cell returns the glyph of cell i and its colors, without the bars in it, or
// "" if there's nothing else.
func (c *Canvas) cell(i int) (glyph string, fg, bg color.Color) {
	glyph, fg, bg = c.dotted(i)
	p := c.points[i]
	if len(c.stems) > 0 && c.stems[i].ink != 0 && p.ink == 0 {
		s := &c.stems[i]
		if glyph == c.marker.signs().full && blend.Apart(c.color(s.ink), fg) {
			bg = fg
		}
		return s.glyph(c.marker.signs()), c.color(s.ink), bg
	}
	if p.ink == 0 {
		return glyph, fg, bg
	}
	// What fills the cell goes on behind the shape.
	shape := c.color(p.ink)
	if glyph == c.marker.signs().full {
		bg = fg
	}
	if !blend.Apart(shape, bg) {
		bg = nil
	}
	return c.marker.signs().shapes[int(p.shape)%numShapes], shape, bg
}

// dotted is cell without the shape in it.
func (c *Canvas) dotted(i int) (glyph string, fg, bg color.Color) {
	top := c.top[i]
	if top == 0 {
		return "", nil, nil
	}
	if len(c.arms) > 0 && c.arms[i]&armed != 0 {
		return c.boxed(i, c.arms[i]), c.color(top), nil
	}
	n := c.across * c.down
	dots := c.dots[i*n : (i+1)*n]
	fg = c.color(top)
	set, mine, front := 0, 0, 0
	var other uint16
	for j, ink := range dots {
		if ink == 0 {
			continue
		}
		set |= 1 << j
		if ink&behind == 0 {
			front |= 1 << j
		}
		if ink == top {
			mine |= 1 << j
		} else {
			other = ink
		}
	}
	// A cell that's full can show a second color as its background. Any other
	// one would fill in the dots that aren't there.
	if c.marker.solid() && other != 0 && set == 1<<n-1 {
		if back := c.color(other); blend.Apart(fg, back) {
			return c.marker.glyphs()[mine], fg, back
		}
	}
	switch {
	case front != 0:
		set = front
	case c.marker == ASCII && c.owners[i] == 0 && bits.OnesCount(uint(set)) >= n/2:
		return c.marker.signs().shade, fg, nil // under a line, which should stand out
	case c.marker.solid() && set == 1<<n-1 && c.lines[top&^behind-1]:
		return c.marker.signs().shade, fg, nil
	}
	return c.marker.glyphs()[set], fg, nil
}

// Draw implements [uv.Drawable]. It draws the cells with something in them, and
// leaves the others as they are.
func (c *Canvas) Draw(scr uv.Screen, area image.Rectangle) {
	cell := uv.Cell{Width: 1}
	bars := len(c.bars.parts) > 0
	for y := range min(c.rows, area.Dy()) {
		for x := range min(c.cols, area.Dx()) {
			var glyph string
			var st uv.Style
			if i := y*c.cols + x; bars {
				glyph, st = c.look(i)
			} else { // which is a good deal faster
				glyph, st.Fg, st.Bg = c.cell(i)
			}
			if len(c.tints) > 0 {
				glyph, st = c.tinted(y*c.cols+x, glyph, st, scr.CellAt(area.Min.X+x, area.Min.Y+y))
			}
			if glyph == "" {
				continue
			}
			cell.Content, cell.Style = glyph, st
			scr.SetCell(area.Min.X+x, area.Min.Y+y, &cell)
		}
	}
}

// View returns the canvas as a styled string, for [bloom.View].
//
// [bloom.View]: https://pkg.go.dev/bloomfx.dev/bloom#View
func (c *Canvas) View() string {
	cells := canvas.New(c.cols, c.rows, ansi.GraphemeWidth) // its glyphs are one cell wide to any method
	c.Draw(cells, cells.Bounds())
	return cells.Render()
}
