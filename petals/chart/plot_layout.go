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
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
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

const (
	labelGap              = 2
	axisRows, axisColumns = 2, 2 // what an axis takes: a line and labels, or a space and a line

	ellipsis  = "…"
	fullBlock = "█"
)

// drawn is a plot as it was last drawn, and what is used again to draw it.
type drawn struct {
	cells *canvas.Canvas
	area  Area
	plot  image.Rectangle // where the marks are, in cells
	main  int             // the axis that the data go along: 0 for x, 1 for y
	found []hit           // the data at the crosshair
	lit   int             // the series that the pointer is on, or -1
	away  bool            // the focus is elsewhere, so what the keys did doesn't show
	axes  Axes            // the ones that there was room for

	// Of each axis, sight is the part in sight, home the part without zooming, and
	// full all that there is, which is zero without data. While the plot moves, sight is
	// where it goes, and shown what was drawn.
	sight, shown, home, full [2]section

	now     time.Time
	focused bool
	ahead   bool // it's drawn as it is once it's there

	order []int // the series from back to front
	out   string

	behind []color.Color     // for over
	signs  *signs            // of the marker
	noted  []image.Rectangle // the labels of the notes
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
	return d.inSightAlong(0, h) && d.inSightAlong(1, h)
}

// inSightAlong is inSight for only one axis.
func (d *drawn) inSightAlong(axis int, h *hit) bool {
	return h.box[axis+2] > -0.5 && h.box[axis] < float64([2]int{d.area.w, d.area.h}[axis])-0.5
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
// Layout keeps what it drew, to draw the next frame faster, and carries out the
// last [Plot.ZoomTo]. It doesn't change the plot otherwise. The handlers it makes
// do, when they run.
func (m *Plot) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	focused := drawfocus.Visible(ctx, m.Focused(), m.focus)
	m.drawn.away = !drawfocus.Shown(ctx, m.Focused(), m.focus)
	m.drawn.lit = m.pointed()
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
		text := s.key(pen, st.Marker) + " " + name.Render(s.name)
		names = append(names, bloom.Text(text).Truncate().ID(m.id.Sub("series").Sub(i)).On(
			on.Click(func() tea.Cmd { return tea.Batch(m.Focus(), m.toggle(i)) }),
			on.Hover(func(over bool) tea.Cmd { return m.onName(i, over) }),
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
	d := &m.drawn
	if method := ctx.WidthMethod(); method != d.area.method {
		d.area.method = method
		d.cells = canvas.New(w, h, method)
	}
	d.area.scope = ctx.Theme()
	m.draw(st, focused, w, h)
	id := m.id.Sub("body")
	node := bloom.Text(m.drawn.out).NoWrap().ID(id)
	if m.reach < ReachNone || m.onHoverPart != nil || m.highlight {
		node = node.On(on.Hover(m.onHover), on.Mouse(m.onMouse))
	}
	if m.reach < ReachNone || m.onClickPart != nil {
		node = node.On(on.ClickAt(m.onClick))
	}
	if m.zoom != NoZoom {
		node = node.On(on.ScrollAt(m.onWheel), on.Drag(m.onDrag), on.DoubleClick(func() tea.Cmd {
			if _, _, ok := m.Zoomed(); !ok {
				return on.Pass
			}
			return m.reset()
		}))
	}
	tip := m.tipNode(st)
	if tip == nil {
		return node
	}
	return bloom.Overlay(node, bloom.Layer(tip).
		AnchorTo(id, bloom.Right).AnchorIn(m.tipAnchor()).AnchorAlign(bloom.Center).
		Float().Inert())
}

// tipAnchor returns what the box with the values goes beside: the first datum
// at the crosshair, with a cell on either side, or all of the bars there.
func (m *Plot) tipAnchor() image.Rectangle {
	d := &m.drawn
	first := &d.found[0]
	at := d.cellOf(first)
	if first.banded() && d.main == 0 {
		return image.Rect(d.plot.Min.X+first.band[0], at.Y, d.plot.Min.X+first.band[1], at.Y+1)
	}
	for i := range d.found {
		if h := &d.found[i]; h.banded() && d.main == 1 {
			at.X = max(at.X, d.cellOf(h).X)
		}
	}
	return image.Rect(at.X-1, at.Y, at.X+2, at.Y+1)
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
	// The title says where the data are, and the rows what they are there.
	place := func(d Datum) string { return xs.Text(d.X) }
	value := func(d Datum) string { return ys.Text(d.Y) }
	if m.drawn.main == 1 {
		place, value = value, place
	}
	var title string
	rows := make([]tipRow, 0, len(data))
	keyOf := func(i int) string {
		s := &m.series[i]
		return s.key(st.pen(i, s), st.Marker) + " "
	}
	// details adds the other values of a datum.
	details := func(d Datum) {
		if k, ok := m.series[d.Series].mark.(Detailed); ok {
			for _, v := range k.Details(d.Index) {
				rows = append(rows, tipRow{name: v.Name, value: value(Datum{X: v.Value, Y: v.Value})})
			}
		}
	}
	if m.reach == ReachNear && !m.drawn.found[0].banded() {
		if title = data[0].Name; title != "" {
			title = keyOf(data[0].Series) + st.TipTitle.Render(title)
		}
		rows = append(rows,
			tipRow{name: cmp.Or(m.xTitle, "x"), value: xs.Text(data[0].X)},
			tipRow{name: cmp.Or(m.yTitle, "y"), value: ys.Text(data[0].Y)})
		details(data[0])
	} else {
		title = st.TipTitle.Render(place(data[0]))
		for _, d := range data {
			r := tipRow{name: d.Name, value: value(d)}
			if len(m.series) > 1 {
				r.lead = keyOf(d.Series)
			}
			if _, ok := m.series[d.Series].mark.(Detailed); !ok || d.Name != "" { // or the details say it all
				rows = append(rows, r)
			}
			details(d)
		}
	}
	for _, n := range m.notesAt() {
		line := st.noteStyle(n).Line.Inline(true)
		rows = append(rows, tipRow{lead: line.Render(m.drawn.signs.noteDown) + " ", name: n.text})
	}
	return bloom.Box(st.Tip, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Text(tipText(st, title, rows, ctx.Width(), ctx.WidthMethod())).NoWrap()
	}))
}

// tipRow is a row of the box at the crosshair: what goes before the name, the
// name, and the value.
type tipRow struct{ lead, name, value string }

// tipText lines up rows under title. If they are wider than w, the names are
// cut, so that the values can still be read.
func tipText(st *PlotStyles, title string, rows []tipRow, w int, method ansi.Method) string {
	names, values, leads, more := 0, 0, 0, st.Marker.signs().ellipsis
	for _, r := range rows {
		names = max(names, method.StringWidth(r.name))
		values = max(values, method.StringWidth(r.value))
		leads = max(leads, method.StringWidth(r.lead))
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
		lines = append(lines, fit.Clip(title, w, more, method))
	}
	for _, r := range rows {
		name := fit.Clip(r.name, names, more, method)
		pad := names - method.StringWidth(name) + gap + values - method.StringWidth(r.value)
		if leads == 0 {
			r.lead = ""
		}
		line := r.lead + strings.Repeat(" ", leads-method.StringWidth(r.lead)) + st.TipName.Render(name) + strings.Repeat(" ", pad) + st.TipValue.Render(r.value)
		if leads+names+gap+values > w {
			line = fit.Clip(line, w, more, method)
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
	a.hits, a.labels, a.styles = a.hits[:0], a.labels[:0], st
	d.signs = st.Marker.signs()
	d.now, d.focused = m.now(), focused
	d.main, m.bars.sideways = 0, m.sideways()
	if m.bars.sideways {
		d.main = 1
	}
	m.bars.reset()
	m.bars.label, a.bars = st.Value, &m.bars
	for i := range m.series {
		if m.series[i].hidden {
			continue
		}
		switch b := m.series[i].mark.(type) {
		case *Bars:
			m.bars.add(i, b)
		case *Boxes:
			m.bars.add(i, b.bars())
		}
	}
	m.bars.arrange()
	m.fit()
	f := m.arrange(st, w, h)
	d.axes, a.full = f.axes, d.full[0]

	a.Canvas.Reset(d.plot.Dx(), d.plot.Dy(), st.Marker)
	a.w, a.h = a.Canvas.Size()
	if a.zero = -1; m.axes.Has(ZeroLine) {
		a.zero = d.zeroCell()
	}
	m.drawMarks(st)
	d.found = m.find(d.found)

	d.cells.Resize(w, h)
	m.drawGrid(st, &f)
	m.drawLines(st)
	a.Canvas.Draw(d.cells, d.plot)
	m.drawBand(st)
	m.drawNotes(st)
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

// extents returns what the marks cover on each axis, given what's in sight of the
// one that the data go along.
func (m *Plot) extents(sight section) [2]Extent {
	es := [2]Extent{m.x.Extent(), m.y.Extent()}
	es[m.drawn.main].within(sight.lo, sight.hi)
	for i := range m.series {
		s := &m.series[i]
		if s.hidden || s.mark == nil {
			continue
		}
		if _, ok := s.mark.(*Bars); !ok { // which are all in m.bars
			s.mark.Extent(&es[0], &es[1])
		}
	}
	m.bars.extent(&es[0], &es[1])
	return es
}

// fit fits the scales to the data, or to the part that's in sight.
func (m *Plot) fit() {
	d := &m.drawn
	main, along := d.main, m.scale(d.main)
	everything := section{math.Inf(-1), math.Inf(1)}
	part := along.fixed || along.last > 0 || m.viewOf(main).on || m.moving(main) || m.asked != nil

	in := everything
	if part {
		in = section{in.hi, in.lo} // only how far the data go
	}
	es := m.extents(in)
	home := along.Fit(es[main])
	all := *along
	all.last = 0
	all = all.Fit(es[main])
	m.show(main, &home, section{min(all.lo, home.lo), max(all.hi, home.hi)})
	if part {
		if in = d.shown[main]; m.zoom == ZoomBoth {
			// The other axis has a zoom of its own, so it stays as it is, with room for
			// all that this one can go to.
			if in = d.home[main]; m.viewOf(main).on || m.moving(main) {
				in = d.full[main]
			}
		}
		if es = m.extents(in); !es[1-main].any {
			es = m.extents(everything)
		}
	}
	other := m.scale(1 - main).Fit(es[1-main])
	if d.area.XScale, d.area.YScale = home, other; main == 1 {
		d.area.XScale, d.area.YScale = other, home
	}
	d.area.YScale.flip = m.y.kind == categoryScale // so that the first is at the top
}

// show narrows s, the scale of an axis without zooming, to what the user zoomed
// into. full is all that there is of it.
func (m *Plot) show(axis int, s *Scale, full section) {
	d := &m.drawn
	d.home[axis] = section{s.lo, s.hi}
	d.full[axis], d.sight[axis], d.shown[axis] = full, d.home[axis], d.home[axis]
	if s.empty {
		d.full[axis] = section{}
		return
	}
	var asked *request
	if axis == d.main {
		if asked = m.asked; asked != nil {
			m.look(axis, asked.section)
			m.asked = nil
		}
	}
	v := m.viewOf(axis)
	if v.on {
		d.sight[axis] = v.within(m.whole(axis))
	}
	m.follow(axis, asked)
	if moving := m.moving(axis); v.on || moving {
		if d.shown[axis] = d.sight[axis]; moving {
			d.shown[axis] = m.seen(axis, m.cams[axis].At(d.now))
		}
		*s = s.Range(d.shown[axis].lo, d.shown[axis].hi)
	}
}

// settle gives the scale of an axis its ends, once it's known that there's room for
// about n labels on so many cells, each with so many dots.
func (m *Plot) settle(axis int, s *Scale, n, cells, dots int) {
	fixed := m.scale(axis).fixed
	if axis != m.drawn.main {
		if !fixed {
			*s = m.valueScale(*s, n, cells).halve(cells, dots, m.axes.Has(ZeroLine) && cells >= minHeight)
		}
		m.show(axis, s, section{s.lo, s.hi})
	}
	if !fixed && !m.viewOf(axis).on && !m.moving(axis) {
		*s = s.even(cells)
	}
}

// arrange decides what there's room for, and sets where the marks go and how
// far the y-axis reaches.
func (m *Plot) arrange(st *PlotStyles, w, h int) frame {
	d := &m.drawn
	method := d.area.method
	f := frame{axes: m.axes}
	if !m.axesSet && d.main == 1 {
		f.axes = f.axes&^GridY | GridX
	}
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

	// A label every three rows or so, or one for each category.
	n := max((rows+2)/3, 2)
	xs, ys := &d.area.XScale, &d.area.YScale
	if m.y.kind == categoryScale {
		n = max(rows, 1)
	}
	across, down := st.Marker.Dots()
	if ys.mirror.halves() {
		n = max(n, min(rows, 3)) | 1 // as many on both sides of zero
		if m.y.split {               // each has less room to share, so its ends should be closer
			n = max(n, min(n+2, rows/2|1))
		}
	}
	m.settle(1, ys, n, rows, down)
	f.ys = ys.Ticks(n)
	if f.axes.Has(AxisY) {
		if ys.kind == categoryScale {
			// Long names make way for the bars. The box at the crosshair has all
			// of a name.
			for i := range f.ys {
				f.ys[i].Label = fit.Clip(f.ys[i].Label, max(w/3, 1), d.signs.ellipsis, method)
			}
		}
		left = widest(f.ys, method) + axisColumns
		if w-left < minWidth || rows < 2 {
			f.axes &^= AxisY
			left = 0
		}
	}
	d.plot = image.Rect(left, top, w, top+rows)
	most := d.plot.Dx() / 4 // labels
	if d.main == 1 {
		most = max(d.plot.Dx()/10, 2)
	}
	m.settle(0, xs, most, d.plot.Dx(), across)
	if f.axes&(AxisX|GridX) != 0 {
		f.xs = fitTicks(*xs, most, func(ts []Tick) bool {
			end := -labelGap
			for _, t := range ts {
				x := xs.labelStart(t, d.plot, across, w, method)
				if x < end+labelGap {
					return false
				}
				end = x + method.StringWidth(t.Label)
			}
			return true
		})
	}
	return f
}

// zeroCell returns the cell that zero is in on the axis of the values, or -1 if there's
// nothing on one of its sides or too little room.
func (d *drawn) zeroCell() int {
	s, n, dots := &d.area.YScale, d.plot.Dy(), d.area.Canvas.down
	if d.main == 1 {
		s, n, dots = &d.area.XScale, d.plot.Dx(), d.area.Canvas.across
	}
	if lo, hi := s.Domain(); s.empty || n < minHeight || lo >= 0 || hi <= 0 || s.kind != linearScale && s.kind != durationScale {
		return -1
	}
	at := s.At(0)
	if d.main == 0 {
		at = 1 - at
	}
	return s.tickCell(at, n, dots)
}

// valueScale returns s with its ends at one of n ticks. If the plot writes the
// values of its bars, there's room for them past the longest, on an axis so many
// cells long.
func (m *Plot) valueScale(s Scale, n, cells int) Scale {
	nice := s.Nice(n)
	if !m.bars.values {
		return nice
	}
	// Room at one end makes the bars shorter, and so the room at the other. A few
	// rounds settle that.
	for range 4 {
		for _, v := range m.bars.farthest() {
			need := 1
			if m.bars.sideways {
				need = m.drawn.area.method.StringWidth(nice.Text(v)) + 1
			}
			if v != 0 {
				nice = nice.room(v, need, cells)
			}
		}
	}
	return nice
}

func widest(ts []Tick, method ansi.Method) int {
	w := 0
	for _, t := range ts {
		w = max(w, method.StringWidth(t.Label))
	}
	return w
}

// tickCell returns the cell of a place along an axis that's n cells long, with
// so many dots to a cell.
func (s Scale) tickCell(at float64, n, dots int) int {
	cell := int(math.Round(at*float64(n*dots-1))) / dots
	if s.kind == categoryScale { // in the middle of its bars, which are whole cells
		cell = int(math.Floor(at*float64(n) + cellSlack))
	}
	return min(max(cell, 0), n-1)
}

// labelStart returns where the label of a tick on the x-axis starts. It's
// centered, but moved in from the sides of w cells.
func (s Scale) labelStart(t Tick, plot image.Rectangle, dots, w int, method ansi.Method) int {
	tw := method.StringWidth(t.Label)
	at := s.At(t.Value)
	x := s.tickCell(at, plot.Dx(), dots) - (tw-1)/2
	if s.kind == categoryScale { // over the middle of its bars, which can be between cells
		x = roundCell(at*float64(plot.Dx()) - float64(tw)/2)
	}
	return max(min(plot.Min.X+x, w-tw), 0)
}

// tickRow returns the row of a tick on the y-axis, in rows from the top.
func (d *drawn) tickRow(t Tick) int {
	ys := &d.area.YScale
	return ys.tickCell(1-ys.At(t.Value), d.plot.Dy(), d.area.Canvas.down)
}

// tickCol returns the column of a tick on the x-axis, from the left of the plot.
func (d *drawn) tickCol(t Tick) int {
	xs := &d.area.XScale
	return xs.tickCell(xs.At(t.Value), d.plot.Dx(), d.area.Canvas.across)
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
		if d.area.faded = raised >= 0 && i != raised; d.area.faded {
			pen.Color, pen.Fill = st.Faded.Color, st.Faded.Fill
		}
		d.area.Pen, d.area.series = pen, i
		d.area.Canvas.series = uint16(i + 1) //nolint:gosec // there are far fewer
		s.mark.Draw(&d.area)
	}
	m.bars.show(&d.area)
}

// put writes text at x, y in st, cut off at the edge of the plot.
func (d *drawn) put(x, y int, text string, st lipgloss.Style) {
	area := image.Rect(x, y, x+d.area.method.StringWidth(text), y+1).Intersect(d.cells.Bounds())
	uv.NewStyledString(st.Render(text)).Draw(d.cells, area) // which clears the area first
}

// over is put for text over the marks. It keeps their color behind it, where
// they fill the cell.
func (d *drawn) over(x, y int, text string, st lipgloss.Style) {
	for i := range d.area.method.StringWidth(text) {
		var back color.Color
		if c := d.cells.CellAt(x+i, y); c != nil {
			if back = c.Style.Bg; c.Content == d.signs.full {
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

// drawGrid draws the grid, which is behind the marks.
func (m *Plot) drawGrid(st *PlotStyles, f *frame) {
	d := &m.drawn
	p := d.plot
	line := newPainter(d.cells, st.Grid)
	if f.axes.Has(GridY) && d.area.YScale.kind != categoryScale {
		for _, t := range f.ys {
			y := p.Min.Y + d.tickRow(t)
			if y == p.Max.Y-1 && f.axes.Has(AxisX) {
				continue // the axis is right below it
			}
			for x := p.Min.X; x < p.Max.X; x += d.signs.gridEvery {
				line.put(x, y, d.signs.gridAcross)
			}
		}
	}
	if f.axes.Has(GridX) && d.area.XScale.kind != categoryScale {
		for _, t := range f.xs {
			x := p.Min.X + d.tickCol(t)
			if x == p.Min.X && f.axes.Has(AxisY) {
				continue
			}
			for y := p.Min.Y; y < p.Max.Y; y++ {
				glyph := d.signs.gridDown
				if d.cells.CellAt(x, y).Content == d.signs.gridAcross {
					glyph = d.signs.gridCross
				}
				line.put(x, y, glyph)
			}
		}
	}
}

// drawLines draws the line at zero, and that of the crosshair. They're over the grid,
// but behind the marks.
func (m *Plot) drawLines(st *PlotStyles) {
	d := &m.drawn
	p := d.plot
	if zero := d.area.zero; zero >= 0 {
		line := newPainter(d.cells, st.Axis) // also with focus, whose color can be that of a series
		if d.main == 1 {
			for y := p.Min.Y; y < p.Max.Y; y++ {
				line.put(p.Min.X+zero, y, d.signs.axisDown)
			}
		} else {
			for x := p.Min.X; x < p.Max.X; x++ {
				line.put(x, p.Min.Y+zero, d.signs.axisAcross)
			}
		}
	}
	if m.reach == ReachColumn && len(d.found) > 0 && d.bar() == nil {
		cross := newPainter(d.cells, st.Cross)
		at := d.cellOf(&d.found[0])
		if d.main == 1 {
			for x := p.Min.X; x < p.Max.X; x++ {
				cross.put(x, at.Y, d.crossing(x-p.Min.X == d.area.zero, d.signs.axisAcross))
			}
			return
		}
		x := at.X
		for y := p.Min.Y; y < p.Max.Y; y++ {
			cross.put(x, y, d.crossing(y-p.Min.Y == d.area.zero, d.signs.crosshair))
		}
	}
}

// crossing returns the glyph of a line, or that of two that cross.
func (d *drawn) crossing(cross bool, glyph string) string {
	if cross {
		return d.signs.crossed
	}
	return glyph
}

// bar returns the first of the bars at the crosshair, or nil if there are none.
func (d *drawn) bar() *hit {
	for i := range d.found {
		if d.found[i].banded() {
			return &d.found[i]
		}
	}
	return nil
}

// drawBand fills the place of the bars at the crosshair, behind them.
func (m *Plot) drawBand(st *PlotStyles) {
	d := &m.drawn
	h, back := d.bar(), st.Band.GetBackground()
	if h == nil || !style.HasColor(back) {
		return
	}
	band := image.Rect(h.band[0], 0, h.band[1], d.plot.Dy())
	if d.main == 1 {
		band = image.Rect(0, h.band[0], d.plot.Dx(), h.band[1])
	}
	d.fill(band.Add(d.plot.Min).Intersect(d.plot), back)
}

// fill gives cells that have no background one.
func (d *drawn) fill(cells image.Rectangle, back color.Color) {
	for y := cells.Min.Y; y < cells.Max.Y; y++ {
		for x := cells.Min.X; x < cells.Max.X; x++ {
			if c := d.cells.CellAt(x, y); c != nil && c.Style.Bg == nil {
				filled := *c
				filled.Style.Bg = back
				d.cells.SetCell(x, y, &filled)
			}
		}
	}
}

// labelStyle returns the style of a tick's label, on the axis that the data go
// along or on the other one.
func (d *drawn) labelStyle(st *PlotStyles, t Tick, main bool) lipgloss.Style {
	if h := d.bar(); main && h != nil && t.Value == h.place(d.main) {
		return st.LabelPointed
	}
	return st.Label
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
			if h.boxed && !h.dotted {
				continue
			}
			at := d.cellOf(h)
			pen := st.pen(h.series, &m.series[h.series])
			glyph, look := st.Point, lipgloss.NewStyle().Foreground(pen.Color)
			if c.pointed(at.Sub(p.Min)) {
				// It has a shape already, which says which series it is.
				glyph, look = d.signs.shapes[int(pen.Shape)%numShapes], look.Reverse(true)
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
		text := fit.Clip(l.text, p.Dx(), d.signs.ellipsis, d.area.method)
		w := d.area.method.StringWidth(text)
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
		text := fit.Clip(m.empty, p.Dx(), d.signs.ellipsis, d.area.method)
		d.put(p.Min.X+(p.Dx()-d.area.method.StringWidth(text))/2, p.Min.Y+(p.Dy()-1)/2, text, st.Empty)
	}
}

// drawAxes draws the axes with their ticks, labels and titles.
func (m *Plot) drawAxes(st *PlotStyles, axis lipgloss.Style, f *frame, w, h int) {
	d := &m.drawn
	p := d.plot
	line := newPainter(d.cells, axis)
	if f.axes.Has(AxisY) {
		x := p.Min.X - 1
		for y := p.Min.Y; y < p.Max.Y; y++ {
			line.put(x, y, d.signs.axisDown)
		}
		for _, t := range f.ys {
			y := p.Min.Y + d.tickRow(t)
			line.put(x, y, d.crossing(d.main == 0 && y-p.Min.Y == d.area.zero, d.signs.tickDown))
			d.put(x-1-d.area.method.StringWidth(t.Label), y, t.Label, d.labelStyle(st, t, d.main == 1))
		}
	}
	if f.axes.Has(AxisX) {
		y := p.Max.Y
		if f.axes.Has(AxisY) {
			line.put(p.Min.X-1, y, d.signs.corner)
		}
		for x := p.Min.X; x < p.Max.X; x++ {
			line.put(x, y, d.signs.axisAcross)
		}
		for _, t := range f.xs {
			line.put(p.Min.X+d.tickCol(t), y, d.crossing(d.main == 1 && d.tickCol(t) == d.area.zero, d.signs.tickAcross))
			d.put(d.area.XScale.labelStart(t, p, d.area.Canvas.across, w, d.area.method), y+1, t.Label, d.labelStyle(st, t, d.main == 0))
		}
	}
	if f.yTitle {
		d.put(0, 0, fit.Clip(m.yTitle, w, d.signs.ellipsis, d.area.method), st.Title)
	}
	if f.xTitle {
		text := fit.Clip(m.xTitle, p.Dx(), d.signs.ellipsis, d.area.method)
		d.put(p.Min.X+(p.Dx()-d.area.method.StringWidth(text))/2, h-1, text, st.Title)
	}
}
