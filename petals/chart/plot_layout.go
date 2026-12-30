// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/drawfocus"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// The size of a plot with no limit to its room, as when a [bloom.Scroll]
// measures what's in it.
const (
	unlimited     = 1 << 15
	defaultWidth  = 60
	defaultHeight = 12
)

// The least room for the marks. The titles and the axes make way for them.
const (
	minWidth  = 8
	minHeight = 3
)

// The glyphs of the axes and the grid.
const (
	axisAcross, axisDown  = "─", "│"
	tickAcross, tickDown  = "┬", "┤"
	corner                = "└"
	gridAcross, gridDown  = "┈", "┊"
	gridCross, crosshair  = "┼", "│"
	labelGap, ellipsis    = 2, "…"
	fullBlock             = "█"
	axisRows, axisColumns = 2, 2 // what an axis takes: a line and labels, or a space and a line
)

// drawn is a plot as it was last drawn, and what is used again to draw it.
type drawn struct {
	cells *canvas.Canvas
	area  Area
	plot  image.Rectangle // where the marks are, in cells
	found []hit           // the data at the crosshair
	order []int           // the series from back to front
	out   string

	behind []color.Color // for over
}

// dotAt returns the middle of a cell in dots, and whether it's in the plot.
func (d *drawn) dotAt(cell [2]int) (at [2]float64, ok bool) {
	c := d.area.Canvas
	x, y := cell[0]-d.plot.Min.X, cell[1]-d.plot.Min.Y
	return [2]float64{
		(float64(x)+0.5)*float64(c.across) - 0.5,
		(float64(y)+0.5)*float64(c.down) - 0.5,
	}, image.Pt(cell[0], cell[1]).In(d.plot)
}

// inBox reports whether at is in the cells of h's box.
func (d *drawn) inBox(h *hit, at [2]float64) bool {
	c := d.area.Canvas
	halfW, halfH := float64(c.across)/2, float64(c.down)/2
	return h.box[0]-halfW < at[0] && at[0] < h.box[2]+halfW && h.box[1]-halfH < at[1] && at[1] < h.box[3]+halfH
}

// inSight reports whether h, or a part of its box, is on the canvas.
func (d *drawn) inSight(h *hit) bool {
	return h.box[2] > -0.5 && h.box[0] < float64(d.area.w)-0.5 && h.box[3] > -0.5 && h.box[1] < float64(d.area.h)-0.5
}

// cellOf returns the cell of h, from the top left of the plot with its axes. The
// value of a box can be off the canvas, which gives the nearest cell on it.
func (d *drawn) cellOf(h *hit) image.Point {
	c := d.area.Canvas
	x := min(max(h.at[0], 0), float64(d.area.w-1))
	y := min(max(h.at[1], 0), float64(d.area.h-1))
	return d.plot.Min.Add(image.Pt(int(math.Round(x))/c.across, int(math.Round(y))/c.down))
}

// Layout implements [bloom.Child]. The plot fills the room it's given. In
// little room, it leaves out the titles first, then the legend, and then the
// axes.
//
// Layout keeps what it drew, to draw the next frame faster. It doesn't change
// the plot otherwise. The handlers it makes do, when they run.
func (m *Plot) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	focused := drawfocus.Visible(ctx, m.Focused(), m.focus)
	body := bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return m.body(ctx, st, focused) }))

	var node bloom.FlexNode
	switch show := m.legendary() && ctx.Width() >= 2*minWidth && ctx.Height() >= 2*minHeight; {
	case show && m.legend == LegendTop:
		node = bloom.Column(bloom.Auto(m.legendNode(st)), body)
	case show && m.legend == LegendBottom:
		node = bloom.Column(body, bloom.Auto(m.legendNode(st)))
	case show:
		node = bloom.Row(body.Min(2*minWidth), bloom.Auto(m.legendNode(st)).Collapsible(1)).Gap(st.LegendGap)
	default:
		node = bloom.Column(body)
	}
	node = node.ID(m.id)
	// With the model's focus, the Root moves the focus to this node on a click,
	// and gives it keys while it has the focus. Without, the node would get
	// keys wherever the focus is, so it has them only while it's focused.
	if m.focus != nil || m.focused {
		node = node.Keys(m.handlers()...)
	}
	if m.focus != nil {
		node = node.Focusable()
	}
	return node
}

// legendNode lays out the names of the series.
func (m *Plot) legendNode(st *PlotStyles) bloom.Child {
	var names []bloom.Child
	for i := range m.series {
		s := &m.series[i]
		if s.name == "" {
			continue
		}
		pen, name := st.pen(i, s), st.Legend
		switch {
		case s.hidden:
			pen.Color, name = st.LegendHidden.GetForeground(), st.LegendHidden
			if i == m.chosen() {
				name = name.Underline(true)
			}
		case i == m.raised():
			name = st.LegendFront
		}
		text := s.key(pen) + " " + name.Render(s.name)
		names = append(names, bloom.Text(text).Truncate().ID(m.id.Sub("series").Sub(i)).On(
			on.Click(func() tea.Cmd { return m.Show(i, !m.Shown(i)).Focus() }),
			on.Hover(func(over bool) tea.Cmd {
				if over {
					m.over = i
				} else if m.over == i {
					m.over = -1
				}
				return nil
			}),
		))
	}
	if m.legend == LegendRight {
		return bloom.Column(names...)
	}
	return bloom.Wrap(names...).Gap(st.LegendGap, 0)
}

// body draws the plot with its axes, and lays the box with the values over it.
func (m *Plot) body(ctx bloom.Context, st *PlotStyles, focused bool) bloom.Child {
	w, h := ctx.Width(), ctx.Height()
	if w >= unlimited {
		w = defaultWidth
	}
	if h >= unlimited {
		h = defaultHeight
	}
	if w <= 0 || h <= 0 {
		return nil
	}
	m.draw(st, focused, w, h)
	id := m.id.Sub("body")
	node := bloom.Text(m.drawn.out).NoWrap().ID(id)
	if m.reach >= ReachNone {
		return node
	}
	node = node.On(on.Hover(m.onHover), on.Mouse(m.onMouse), on.ClickAt(m.onClick))
	tip := m.tipNode(st)
	if tip == nil {
		return node
	}
	// Beside the point, with a cell between them.
	at := m.drawn.cellOf(&m.drawn.found[0])
	return bloom.Overlay(node, bloom.Layer(tip).
		AnchorTo(id, bloom.Right).AnchorIn(image.Rect(at.X-1, at.Y, at.X+2, at.Y+1)).AnchorAlign(bloom.Center).
		Float().Inert())
}

// tipNode returns the box with the values at the crosshair, or nil for none.
func (m *Plot) tipNode(st *PlotStyles) bloom.Child {
	data := m.Pointed()
	if len(data) == 0 {
		return nil
	}
	if m.tip != nil {
		if c := m.tip(data); c != nil {
			return bloom.Box(st.Tip, c)
		}
		return nil
	}
	xs, ys := &m.drawn.area.XScale, &m.drawn.area.YScale
	var title string
	rows := make([]tipRow, 0, len(data))
	keyOf := func(i int) string {
		s := &m.series[i]
		return s.key(st.pen(i, s)) + " "
	}
	if m.reach == ReachNear {
		if title = data[0].Name; title != "" {
			title = keyOf(data[0].Series) + st.TipTitle.Render(title)
		}
		rows = append(rows,
			tipRow{name: cmp.Or(m.xTitle, "x"), value: xs.Text(data[0].X)},
			tipRow{name: cmp.Or(m.yTitle, "y"), value: ys.Text(data[0].Y)})
	} else {
		title = st.TipTitle.Render(xs.Text(data[0].X))
		for _, d := range data {
			r := tipRow{name: d.Name, value: ys.Text(d.Y)}
			if len(m.series) > 1 {
				r.lead = keyOf(d.Series)
			}
			rows = append(rows, r)
		}
	}
	return bloom.Box(st.Tip, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Text(tipText(st, title, rows, ctx.Width())).NoWrap()
	}))
}

// tipRow is a row of the box at the crosshair: what goes before the name, the
// name, and the value.
type tipRow struct{ lead, name, value string }

// tipText lines up rows under title. If they are wider than w, the names are
// cut, so that the values can still be read.
func tipText(st *PlotStyles, title string, rows []tipRow, w int) string {
	names, values, leads := 0, 0, 0
	for _, r := range rows {
		names = max(names, ansi.StringWidth(r.name))
		values = max(values, ansi.StringWidth(r.value))
		leads = max(leads, ansi.StringWidth(r.lead))
	}
	if leads+values > w {
		leads = 0
	}
	gap := labelGap
	if names = min(names, w-leads-gap-values); names <= 0 {
		names, gap = 0, 0
	}
	lines := make([]string, 0, len(rows)+1)
	if title != "" {
		lines = append(lines, ansi.Truncate(title, w, ellipsis))
	}
	for _, r := range rows {
		name := ansi.Truncate(r.name, names, ellipsis)
		pad := names - ansi.StringWidth(name) + gap + values - ansi.StringWidth(r.value)
		if leads == 0 {
			r.lead = ""
		}
		line := r.lead + strings.Repeat(" ", leads-ansi.StringWidth(r.lead)) + st.TipName.Render(name) + strings.Repeat(" ", pad) + st.TipValue.Render(r.value)
		if leads+names+gap+values > w {
			line = ansi.Truncate(line, w, ellipsis)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// frame is where the parts of a plot are.
type frame struct {
	axes           Axes
	xTitle, yTitle bool
	xs, ys         []Tick
}

// draw draws the plot in w×h cells.
func (m *Plot) draw(st *PlotStyles, focused bool, w, h int) {
	d := &m.drawn
	a := &d.area
	a.hits, a.labels = a.hits[:0], a.labels[:0]
	xe, ye := m.x.Extent(), m.y.Extent()
	for i := range m.series {
		if s := &m.series[i]; !s.hidden && s.mark != nil {
			s.mark.Extent(&xe, &ye)
		}
	}
	a.XScale, a.YScale = m.x.Fit(xe), m.y.Fit(ye)
	f := m.arrange(st, w, h)

	a.Canvas.Reset(d.plot.Dx(), d.plot.Dy(), st.Marker)
	a.w, a.h = a.Canvas.Size()
	m.drawMarks(st)
	d.found = m.find(d.found)

	d.cells.Resize(w, h)
	m.drawGrid(st, &f)
	a.Canvas.Draw(d.cells, d.plot)
	m.drawLabels(st)
	axis := st.Axis
	if focused {
		axis = st.AxisFocused
	}
	m.drawAxes(st, axis, &f, w, h)
	// Keeping the last string makes an unchanged plot cheaper to compare.
	if out := d.cells.Render(); out != d.out {
		d.out = out
	}
}

// arrange decides what there's room for, and sets where the marks go and how
// far the y-axis reaches.
func (m *Plot) arrange(st *PlotStyles, w, h int) frame {
	d := &m.drawn
	f := frame{axes: m.axes}
	top, bottom, left := 0, 0, 0
	if f.axes.Has(AxisX) && h < minHeight+axisRows {
		f.axes &^= AxisX
	}
	if f.axes.Has(AxisX) {
		bottom = axisRows
	}
	if f.yTitle = m.yTitle != "" && h-top-bottom > minHeight+1; f.yTitle {
		top = 1
	}
	if f.xTitle = m.xTitle != "" && h-top-bottom > minHeight+2; f.xTitle {
		bottom++
	}
	rows := h - top - bottom

	// A label every three rows or so.
	n := max((rows+2)/3, 2)
	ys := &d.area.YScale
	if !m.y.fixed {
		*ys = ys.Nice(n)
	}
	f.ys = ys.Ticks(n)
	if f.axes.Has(AxisY) {
		left = widest(f.ys) + axisColumns
		if w-left < minWidth || rows < 2 {
			f.axes &^= AxisY
			left = 0
		}
	}
	d.plot = image.Rect(left, top, w, top+rows)
	if f.axes&(AxisX|GridX) != 0 {
		xs := &d.area.XScale
		across, _ := st.Marker.Dots()
		f.xs = fitTicks(*xs, d.plot.Dx(), func(ts []Tick) bool {
			end := -labelGap
			for _, t := range ts {
				x := labelStart(d.plot.Min.X+tickCell(xs.At(t.Value), d.plot.Dx(), across), t.Label, w)
				if x < end+labelGap {
					return false
				}
				end = x + ansi.StringWidth(t.Label)
			}
			return true
		})
	}
	return f
}

func widest(ts []Tick) int {
	w := 0
	for _, t := range ts {
		w = max(w, ansi.StringWidth(t.Label))
	}
	return w
}

// tickCell returns the cell of a place along an axis that's n cells long, with
// so many dots to a cell.
func tickCell(at float64, n, dots int) int {
	return min(max(int(math.Round(at*float64(n*dots-1)))/dots, 0), n-1)
}

// labelStart returns where a label centered on cell x starts, moved in from the
// sides of w cells.
func labelStart(x int, text string, w int) int {
	tw := ansi.StringWidth(text)
	return max(min(x-(tw-1)/2, w-tw), 0)
}

// drawMarks draws the series, with the one at the front last.
func (m *Plot) drawMarks(st *PlotStyles) {
	d := &m.drawn
	raised := m.raised()
	d.order = d.order[:0]
	for i := range m.series {
		if i != raised {
			d.order = append(d.order, i)
		}
	}
	if raised >= 0 {
		d.order = append(d.order, raised)
	}
	for _, i := range d.order {
		s := &m.series[i]
		if s.hidden || s.mark == nil {
			continue
		}
		pen := st.pen(i, s)
		if raised >= 0 && i != raised {
			pen.Color, pen.Fill = st.Faded.Color, st.Faded.Fill
		}
		d.area.Pen, d.area.series = pen, i
		s.mark.Draw(&d.area)
	}
}

// put writes text at x, y in st, cut off at the edge of the plot.
func (d *drawn) put(x, y int, text string, st lipgloss.Style) {
	area := image.Rect(x, y, x+ansi.StringWidth(text), y+1).Intersect(d.cells.Bounds())
	uv.NewStyledString(st.Render(text)).Draw(d.cells, area) // which clears the area first
}

// over is put for text over the marks. It keeps their color behind it, where
// they fill the cell.
func (d *drawn) over(x, y int, text string, st lipgloss.Style) {
	for i := range ansi.StringWidth(text) {
		var back color.Color
		if c := d.cells.CellAt(x+i, y); c != nil {
			if back = c.Style.Bg; c.Content == fullBlock {
				back = c.Style.Fg
			}
		}
		d.behind = append(d.behind, back)
	}
	d.put(x, y, text, st)
	for i, back := range d.behind {
		if c := d.cells.CellAt(x+i, y); back != nil && c != nil && c.Style.Bg == nil && blend.Apart(c.Style.Fg, back) {
			c.Style.Bg = back
			d.cells.SetCell(x+i, y, c)
		}
	}
	d.behind = d.behind[:0]
}

// drawGrid draws what's behind the marks: the grid, and the line of the
// crosshair.
func (m *Plot) drawGrid(st *PlotStyles, f *frame) {
	d := &m.drawn
	c := d.area.Canvas
	p := d.plot
	line := newPainter(d.cells, st.Grid)
	if f.axes.Has(GridY) {
		for _, t := range f.ys {
			y := p.Min.Y + tickCell(1-d.area.YScale.At(t.Value), p.Dy(), c.down)
			if y == p.Max.Y-1 && f.axes.Has(AxisX) {
				continue // the axis is right below it
			}
			for x := p.Min.X; x < p.Max.X; x++ {
				line.put(x, y, gridAcross)
			}
		}
	}
	if f.axes.Has(GridX) {
		for _, t := range f.xs {
			x := p.Min.X + tickCell(d.area.XScale.At(t.Value), p.Dx(), c.across)
			if x == p.Min.X && f.axes.Has(AxisY) {
				continue
			}
			for y := p.Min.Y; y < p.Max.Y; y++ {
				glyph := gridDown
				if d.cells.CellAt(x, y).Content == gridAcross {
					glyph = gridCross
				}
				line.put(x, y, glyph)
			}
		}
	}
	if m.reach == ReachColumn && len(d.found) > 0 {
		cross := newPainter(d.cells, st.Cross)
		x := d.cellOf(&d.found[0]).X
		for y := p.Min.Y; y < p.Max.Y; y++ {
			cross.put(x, y, crosshair)
		}
	}
}

// painter puts glyphs in cells in one style.
type painter struct {
	to   *canvas.Canvas
	cell uv.Cell
}

func newPainter(to *canvas.Canvas, st lipgloss.Style) *painter {
	p := &painter{to: to, cell: uv.Cell{Width: 1}}
	// A canvas of one cell turns the Lip Gloss style into the cell's.
	if c := canvas.Parse(st.Inline(true).Render("x"), ansi.GraphemeWidth).CellAt(0, 0); c != nil {
		p.cell.Style = c.Style
	}
	return p
}

func (p *painter) put(x, y int, glyph string) {
	p.cell.Content = glyph
	p.to.SetCell(x, y, &p.cell)
}

// drawLabels draws what's over the marks: the points at the crosshair, and the
// marks' labels. Without data, it says so.
func (m *Plot) drawLabels(st *PlotStyles) {
	d := &m.drawn
	c := d.area.Canvas
	p := d.plot
	if st.Point != "" {
		for i := range d.found {
			h := &d.found[i]
			if h.boxed {
				continue
			}
			at := d.cellOf(h)
			pen := st.pen(h.series, &m.series[h.series])
			glyph, look := st.Point, lipgloss.NewStyle().Foreground(pen.Color)
			if c.pointed(at.Sub(p.Min)) {
				// It has a shape already, which says which series it is.
				glyph, look = pen.Shape.Glyph(), look.Reverse(true)
			}
			d.over(at.X, at.Y, glyph, look)
		}
	}
	for i := range d.area.labels {
		l := &d.area.labels[i]
		if !finite(l.x) || !finite(l.y) {
			continue
		}
		y := int(math.Floor(math.Round(l.y) / float64(c.down)))
		x := int(math.Floor(math.Round(l.x) / float64(c.across)))
		if y < 0 || y >= p.Dy() || x < 0 || x >= p.Dx() {
			continue
		}
		text := ansi.Truncate(l.text, p.Dx(), ellipsis)
		w := ansi.StringWidth(text)
		switch l.align {
		case bloom.Center:
			x -= (w - 1) / 2
		case bloom.End:
			x -= w - 1
		case bloom.Start, bloom.Stretch:
		}
		d.over(p.Min.X+max(min(x, p.Dx()-w), 0), p.Min.Y+y, text, l.style)
	}
	if len(d.area.hits) == 0 && d.area.XScale.empty && d.area.YScale.empty {
		text := ansi.Truncate(m.empty, p.Dx(), ellipsis)
		d.put(p.Min.X+(p.Dx()-ansi.StringWidth(text))/2, p.Min.Y+(p.Dy()-1)/2, text, st.Empty)
	}
}

// drawAxes draws the axes with their ticks, labels and titles.
func (m *Plot) drawAxes(st *PlotStyles, axis lipgloss.Style, f *frame, w, h int) {
	d := &m.drawn
	c := d.area.Canvas
	p := d.plot
	line := newPainter(d.cells, axis)
	if f.axes.Has(AxisY) {
		x := p.Min.X - 1
		for y := p.Min.Y; y < p.Max.Y; y++ {
			line.put(x, y, axisDown)
		}
		for _, t := range f.ys {
			y := p.Min.Y + tickCell(1-d.area.YScale.At(t.Value), p.Dy(), c.down)
			line.put(x, y, tickDown)
			d.put(x-1-ansi.StringWidth(t.Label), y, t.Label, st.Label)
		}
	}
	if f.axes.Has(AxisX) {
		y := p.Max.Y
		if f.axes.Has(AxisY) {
			line.put(p.Min.X-1, y, corner)
		}
		for x := p.Min.X; x < p.Max.X; x++ {
			line.put(x, y, axisAcross)
		}
		for _, t := range f.xs {
			x := p.Min.X + tickCell(d.area.XScale.At(t.Value), p.Dx(), c.across)
			line.put(x, y, tickAcross)
			d.put(labelStart(x, t.Label, w), y+1, t.Label, st.Label)
		}
	}
	if f.yTitle {
		d.put(0, 0, ansi.Truncate(m.yTitle, w, ellipsis), st.Title)
	}
	if f.xTitle {
		text := ansi.Truncate(m.xTitle, p.Dx(), ellipsis)
		d.put(p.Min.X+(p.Dx()-ansi.StringWidth(text))/2, h-1, text, st.Title)
	}
}
