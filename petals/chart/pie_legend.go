// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/fit"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// minName is how much of the names a legend beside a pie shows at least.
	minName = 6
	// rowGap is how many cells are between the columns of a legend.
	rowGap = 2
)

// pieTable is a legend with a line for each slice.
type pieTable struct {
	rows []pieEntry
	// How wide the columns are. The value has none if there's no room for it.
	name, value, share int
}

// pieEntry is a slice as the legend shows it.
type pieEntry struct {
	of                 int
	name, value, share string
}

// table returns the legend at its natural width.
func (m *Pie) table() pieTable {
	t := pieTable{rows: make([]pieEntry, 0, len(m.slices))}
	for i := range m.slices {
		s := m.share(i)
		if s.Label == "" {
			continue
		}
		e := pieEntry{of: i, name: s.Label, value: m.format(s.value()), share: s.Percent()}
		t.rows = append(t.rows, e)
		t.name = max(t.name, m.method.StringWidth(e.name))
		t.value = max(t.value, m.method.StringWidth(e.value))
		t.share = max(t.share, m.method.StringWidth(e.share))
	}
	return t
}

// width returns how wide the table is, with a cell on either side.
func (t *pieTable) width() int {
	w := 1 + 2 + t.name + rowGap + t.share + 1
	if t.value > 0 {
		w += rowGap + t.value
	}
	return w
}

// narrow returns the table at most w wide, if it can be. The names are cut first, and
// then the values go.
func (t *pieTable) narrow(w int) pieTable {
	n := *t
	cut := func() {
		if over := n.width() - w; over > 0 {
			n.name = max(n.name-over, min(n.name, minName))
		}
	}
	cut()
	if n.width() > w {
		n.name, n.value = t.name, 0
		cut()
	}
	return n
}

// first returns the names that n rows have room for. If that's not all of them, the last
// row says so.
func (t *pieTable) first(n int) []pieEntry {
	if len(t.rows) <= n {
		return t.rows
	}
	return t.rows[:max(n-1, 0)]
}

// arrange lays out the pie and its legend in w×h cells.
func (m *Pie) arrange(st *PieStyles, w, h int) bloom.FlexNode {
	most := w
	if m.width > 0 {
		most = min(w, m.width)
	}
	place := m.legend
	if !m.legendSet {
		if place = LegendRight; st.Look == Strip {
			place = LegendBottom
		}
	}
	if st.Look != Strip && min(most, 2*h) < minPie {
		small := *st
		small.Look = Strip
		st = &small
		if place == LegendRight {
			place = LegendBottom
		}
	}
	t := m.table()
	if len(t.rows) == 0 {
		place = NoLegend
	}
	pens := m.pens(st)
	switch place {
	case LegendRight:
		return m.withTable(st, pens, t, w, h, most)
	case LegendTop, LegendBottom:
		named := t.rows
		all, sizes := m.wrapped(st, pens, &t, w)
		n, rows := flow(sizes, st.LegendGap, w, unlimited)
		g := ringFor(st, min(most, 2*(h-rows)))
		if st.Look == Strip {
			if rows > h-1 {
				n, _ = flow(sizes, st.LegendGap, w, h-1)
				named, rows = t.rows[:n], h-1
			}
			g = ring{cols: most, rows: 1}
		}
		if g.cols < minPie && st.Look != Strip || rows <= 0 {
			break
		}
		above, below := bloom.Fixed(g.rows, m.pie(st, pens, g, named)), bloom.Fixed(rows, bloom.Wrap(all[:n]...).Gap(st.LegendGap, 0))
		if place == LegendTop {
			above, below = below, above
		}
		return bloom.Column(above, below)
	case NoLegend:
	}
	g := ring{cols: most, rows: 1}
	if st.Look != Strip {
		g = ringFor(st, min(most, 2*h))
	}
	return bloom.Column(bloom.Fixed(g.rows, m.pie(st, pens, g, nil)))
}

// withTable is arrange for a legend with a line for each slice, beside the pie or below
// it. most is how wide the pie can be.
func (m *Pie) withTable(st *PieStyles, pens []Pen, full pieTable, w, h, most int) bloom.FlexNode {
	if st.Look == Strip {
		t := full.narrow(w)
		return bloom.Column(
			bloom.Fixed(1, m.pie(st, pens, ring{cols: most, rows: 1}, t.first(h-1))),
			bloom.Auto(m.lines(st, pens, &t, h-1)),
		)
	}
	t, largest := full, min(most, 2*h)
	cols := min(largest, w-st.LegendGap-t.width())
	if cols < min(largest, roomyPie) {
		// The names make way for the circle, up to a point.
		cols = min(largest, roomyPie)
		t = full.narrow(w - st.LegendGap - cols)
	}
	if left := w - st.LegendGap - cols; t.width() <= left {
		g, rows := ringFor(st, cols), min(len(t.rows), h)
		high := max(g.rows, rows)
		middle := func(rows int, c bloom.Child) bloom.Child {
			return bloom.Column(bloom.Fixed((high-rows)/2, nil), bloom.Fixed(rows, c))
		}
		return bloom.Row(
			bloom.Fixed(g.cols, middle(g.rows, m.pie(st, pens, g, t.first(rows)))),
			bloom.Fixed(t.width(), middle(rows, m.lines(st, pens, &t, rows))),
		).Gap(st.LegendGap)
	}
	t = full.narrow(w)
	rows := min(len(t.rows), h-minPie/2)
	if t.width() > w || rows <= 0 {
		rows = 0
	}
	g := ringFor(st, min(most, 2*(h-rows)))
	return bloom.Column(bloom.Fixed(g.rows, m.pie(st, pens, g, t.first(rows))), bloom.Fixed(rows, m.lines(st, pens, &t, rows)))
}

// rowOf returns how the name of slice i looks now.
func (m *Pie) rowOf(st *PieStyles, i int) *PieRow {
	switch {
	case i == m.selected:
		return &st.LegendSelected
	case i == m.lift.lit:
		return &st.LegendPointed
	case m.selected >= 0:
		return &st.LegendFaded
	}
	return &st.Legend
}

// name makes the node of slice i in the legend something to point at.
func (m *Pie) name(i int, node bloom.BoxNode) bloom.Child {
	return node.ID(m.id.Sub("slice").Sub(i)).On(
		on.Click(func() tea.Cmd { return m.click(i) }),
		on.Hover(func(over bool) tea.Cmd { return m.onName(i, over) }),
		on.Mouse(func(e on.Event) tea.Cmd { return m.onNameMouse(i, e) }),
	)
}

// lines lays out the table in n rows. If there are more slices, the last row says so.
func (m *Pie) lines(st *PieStyles, pens []Pen, t *pieTable, n int) bloom.Child {
	shown := t.first(n)
	rows := make([]bloom.Child, 0, n)
	for _, e := range shown {
		look := m.rowOf(st, e.of)
		cells := []bloom.Child{
			bloom.Fixed(2, bloom.Text(st.key(pens[e.of])).NoWrap()),
			bloom.Fixed(t.name, bloom.Text(e.name).Style(look.Name).Truncate()),
		}
		if t.value > 0 {
			cells = append(cells, bloom.Fixed(rowGap+t.value, bloom.Text(pad(e.value, rowGap+t.value, m.method)).Style(look.Value).NoWrap()))
		}
		cells = append(cells, bloom.Fixed(rowGap+t.share, bloom.Text(pad(e.share, rowGap+t.share, m.method)).Style(look.Share).NoWrap()))
		rows = append(rows, bloom.Fixed(1, m.name(e.of, bloom.Box(look.Fill.Padding(0, 1), bloom.Row(cells...)))))
	}
	if more := len(t.rows) - len(shown); more > 0 && n > 0 {
		rows = append(rows, bloom.Fixed(1, bloom.Text("   +"+strconv.Itoa(more)+" more").Style(st.LegendMore).Truncate()))
	}
	return bloom.Column(rows...)
}

// pad puts spaces before s, so that it's w cells wide.
func pad(s string, w int, method ansi.Method) string {
	return strings.Repeat(" ", max(w-method.StringWidth(s), 0)) + s
}

// flow returns how many boxes a [bloom.Wrap] has room for in w×h cells, and how many rows
// they take.
func flow(sizes []bloom.Size, gap, w, h int) (n, rows int) {
	above, x := 0, 0
	for i, s := range sizes {
		if i > 0 && x+gap+s.W > w {
			above, x = rows, 0
		} else if i > 0 {
			x += gap
		}
		x += s.W
		if max(rows, above+s.H) > h {
			return i, rows
		}
		rows = max(rows, above+s.H)
	}
	return len(sizes), rows
}

// wrapped returns the names for a legend whose lines have several of them, in w cells, and
// their sizes.
func (m *Pie) wrapped(st *PieStyles, pens []Pen, t *pieTable, w int) (names []bloom.Child, sizes []bloom.Size) {
	names, sizes = make([]bloom.Child, 0, len(t.rows)), make([]bloom.Size, 0, len(t.rows))
	for _, e := range t.rows {
		look := m.rowOf(st, e.of)
		text := st.key(pens[e.of]) + " " + look.Name.Render(e.name) + " " + look.Value.Render(e.value) + " " + look.Share.Render(e.share)
		short := fit.Clip(text, w, ellipsis, m.method)
		node := bloom.Text(short).NoWrap()
		if m.method.StringWidth(text) > w {
			node = node.Tooltip(ansi.Strip(text))
		}
		names = append(names, m.name(e.of, bloom.Box(look.Fill, node)))
		cols, rows := canvas.Measure(short, m.method)
		sizes = append(sizes, bloom.Size{W: cols + look.Fill.GetHorizontalFrameSize(), H: rows + look.Fill.GetVerticalFrameSize()})
	}
	return names, sizes
}

// pie returns the circle or the strip at g, with a box for the slice that's pointed at if
// that shows nowhere else. The legend has the slices in named.
func (m *Pie) pie(st *PieStyles, pens []Pen, g ring, named []pieEntry) bloom.Child {
	art := &pieArt{
		to: &m.drawn, ring: g, marker: st.Marker, gap: st.Gap,
		paints: make([]paint, len(pens)), grow: st.Grow, glide: st.Glide,
	}
	for i, p := range pens {
		art.paints[i] = paint{color: p.Color, dash: p.Dash}
	}
	art.place(m)
	id := m.id.Sub("pie")
	var node bloom.Child = bloom.Drawable(art).ID(id).On(on.Hover(m.onHover), on.Mouse(m.onMouse), on.ClickAt(m.onClick))

	lit := m.lift.lit
	if g.inner > 0 {
		if middle, ok := m.middle(st, g, len(named) > 0); ok {
			return bloom.Row(bloom.Fixed(g.cols, bloom.Overlay(node, middle.Inert())))
		}
	}
	if lit < 0 || slices.ContainsFunc(named, func(e pieEntry) bool { return e.of == lit }) {
		return bloom.Row(bloom.Fixed(g.cols, node))
	}
	s := m.share(lit)
	text := st.TipValue.Render(m.format(s.value()) + " · " + s.Percent())
	if s.Label != "" {
		text = st.TipName.Render(s.Label) + "  " + text
	}
	box := bloom.Layer(bloom.Box(st.Tip, bloom.Text(text).NoWrap())).AnchorAlign(bloom.Center).Float().Inert()
	side, at := art.anchor(lit)
	return bloom.Row(bloom.Fixed(g.cols, bloom.Overlay(node, box.AnchorTo(id, side).AnchorIn(at))))
}

// anchor returns the cells of slice i that a box about it goes beside, and on which side.
func (p *pieArt) anchor(i int) (side bloom.Direction, at image.Rectangle) {
	from, end := 0, p.ends[i]
	if i > 0 {
		from = p.ends[i-1]
	}
	g := &p.ring
	if g.r == 0 {
		return bloom.Bottom, image.Rect(from/eighths, 0, max((end+eighths-1)/eighths, from/eighths+1), 1)
	}
	sin, cos := math.Sincos(float64(from+end) / around * math.Pi)
	x := min(max(int(float64(g.cols)/2+g.r*sin), 0), g.cols-1)
	y := min(max(int((float64(g.rows)-g.r*cos)/2), 0), g.rows-1)
	if side = bloom.Right; sin < 0 {
		side = bloom.Left
	}
	return side, image.Rect(x, y, x+1, y+1)
}

// middle returns what's in the hole of g: the slice that's pointed at or selected, or the
// total. It reports false if nothing fits. Without a legend, it also has the percent of
// a slice.
func (m *Pie) middle(st *PieStyles, g ring, legend bool) (middle bloom.LayerNode, ok bool) {
	i := m.lift.lit
	if i < 0 {
		i = m.selected
	}
	s := m.share(i)
	if m.center != nil {
		// The largest box in it that's about as wide as high.
		rows := max(int(g.inner/math.Sqrt2), 1)
		c, w := m.center(s), g.room(rows)
		return bloom.Layer(c).Max(w, rows), c != nil && w > 0
	}
	value, share := m.format(s.value()), s.Percent()
	// Several lines keep a cell away from the ring. One alone needn't, as the ring is
	// straight there.
	room := func(rows int) int { return g.room(rows) - 2*min(rows-1, 1) }
	fits := func(text string, rows int) bool { return text != "" && m.method.StringWidth(text) <= room(rows) }
	label := func(rows int) bloom.Child {
		return bloom.Text(fit.Clip(s.Label, room(rows), ellipsis, m.method)).Style(st.CenterLabel).NoWrap()
	}
	labeled := func(rows int) bool { return fits(s.Label, rows) || s.Label != "" && room(rows) >= minName }
	bold := func(text string) bloom.Child { return bloom.Text(text).Style(st.CenterValue).NoWrap() }
	var lines []bloom.Child
	switch {
	case s.Index >= 0 && !legend && labeled(3) && fits(value, 3):
		lines = []bloom.Child{label(3), bold(value), bloom.Text(share).Style(st.CenterLabel).NoWrap()}
	case labeled(2) && fits(value, 2):
		lines = []bloom.Child{label(2), bold(value)}
	case fits(value, 1):
		lines = []bloom.Child{bold(value)}
	case s.Index >= 0 && fits(share, 1):
		lines = []bloom.Child{bold(share)}
	default:
		return middle, false
	}
	return bloom.Layer(bloom.Column(lines...).Align(bloom.Center)), true
}
