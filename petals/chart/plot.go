// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Axes is a set of the lines that a [Plot] draws. Combine them with |.
type Axes uint8

// Axes.
const (
	// AxisX and AxisY are the axes, with their ticks and labels.
	AxisX Axes = 1 << iota
	AxisY
	// GridX is a line up from each tick of the x-axis, and GridY one across
	// from each tick of the y-axis.
	GridX
	GridY
	// ZeroLine is a line at zero that sets apart what's above it and what's below,
	// if there's both. Two mirrored histories make room for it (see [History.Down]).
	ZeroLine

	// NoAxes leaves all of the room to the marks.
	NoAxes Axes = 0
)

// Has reports whether a includes all of b.
func (a Axes) Has(b Axes) bool { return a&b == b }

// Legend is where the legend of a [Plot] goes.
type Legend uint8

// Places for the legend.
const (
	// LegendTop is a row above the plot, or more if the names don't fit in one.
	LegendTop Legend = iota
	LegendBottom
	// LegendRight is a column beside the plot.
	LegendRight
	// NoLegend shows no legend.
	NoLegend
)

// none is the name of what isn't there.
const none = "none"

var legendNames = [...]string{"top", "bottom", "right", none}

// String returns the place's name, such as "top".
func (l Legend) String() string {
	if int(l) < len(legendNames) {
		return legendNames[l]
	}
	return "legend(" + strconv.Itoa(int(l)) + ")"
}

// Reach is which data a [Plot] finds for the pointer.
type Reach uint8

// Reaches.
const (
	// ReachColumn finds the data nearest to the pointer along the x-axis, of
	// every series, with a line through them. It suits series that share
	// their x values, such as lines over time.
	ReachColumn Reach = iota
	// ReachNear finds the one datum nearest to the pointer, if it's close. It
	// suits scattered points.
	ReachNear
	// ReachNone finds nothing.
	ReachNone
)

var reachNames = [...]string{"column", "near", none}

// String returns the reach's name, such as "column".
func (r Reach) String() string {
	if int(r) < len(reachNames) {
		return reachNames[r]
	}
	return "reach(" + strconv.Itoa(int(r)) + ")"
}

// Plot draws series on a pair of axes, with a legend, and shows the values
// under the pointer. Make one with [NewPlot].
type Plot struct {
	id     bloom.ID
	styles styled.Styles[PlotStyles]
	marker Marker
	keys   key.Keys[PlotKeyMap]

	series         []Series
	x, y           Scale
	xTitle, yTitle string
	axes           Axes
	axesSet        bool // by Axes, rather than the default
	bars           barGroup
	legend         Legend
	reach          Reach
	highlight      bool
	empty          string

	focus   *bloom.Focus
	focused bool

	zoom  Zoom
	views [2]window // of x and y
	cams  [2]lens   // which go to what the views say
	asked *request  // since the plot was last drawn
	drag  *drag     // the one that's going on
	now   func() time.Time
	part  Part // what's under the pointer

	aim   aim
	cross *Crosshair // or nil if it's the plot's own
	notes []Note
	front int // the series that the keys brought to the front, or -1
	over  int // the series whose name is under the pointer, or -1

	tip    func([]Datum) bloom.Child
	onPick func([]Datum) tea.Cmd
	onZoom func(lo, hi float64) tea.Cmd

	onHoverPart, onClickPart func(Part) tea.Cmd

	drawn drawn
}

// aim is where the crosshair is meant to be: at the pointer, or at a value that
// the keys went to. The data found there can change while it stays.
type aim struct {
	by   aimBy
	cell [2]int // the pointer, from the top left of the plot with its axes
	at   hit    // where the keys went
	// quiet is whether the keys chose a series since, so the pointer has no say in it.
	quiet bool
}

type aimBy uint8

const (
	aimNone aimBy = iota
	aimPointer
	aimKeys
	aimShared // it's where that of another plot is
)

// NewPlot returns a plot of series, with the default styles and keys. Its scales
// are [Linear], and fit the data.
func NewPlot(series ...Series) *Plot {
	m := &Plot{
		id:     bloom.NewID("plot"),
		keys:   key.NewKeys(DefaultPlotKeyMap()),
		series: slices.Clone(series),
		axes:   AxisX | AxisY | GridY,
		empty:  "No data",
		front:  -1,
		over:   -1,
		now:    time.Now,
	}
	m.drawn.lit = -1
	m.drawn.cells = canvas.New(0, 0, ansi.GraphemeWidth)
	m.drawn.area.Canvas = NewCanvas(0, 0, Braille)
	m.styles = styled.New(func(sc style.Scope) PlotStyles { return PlotStylesFor(sc, m.marker) })
	return m
}

// ID returns the plot's ID. It's the ID of the plot's node in the frame, which
// takes focus.
func (m *Plot) ID() bloom.ID { return m.id }

// SetID sets the plot's ID, in place of the one it was made with. Use it to
// give the plot an ID the program knows, for example to focus it with
// [bloom.Focus].
func (m *Plot) SetID(id bloom.ID) *Plot { m.id = id; return m }

// SetSeries replaces the series. One with the name of an earlier one is hidden
// if that was, so the user's choice in the legend stays, and so does the
// crosshair.
//
// A mark that has a pointer to its data can also change the data itself. The
// plot asks it again for every frame.
func (m *Plot) SetSeries(series ...Series) *Plot {
	next := slices.Clone(series)
	for i := range next {
		for _, old := range m.series {
			if old.name != "" && old.name == next[i].name {
				next[i].hidden = old.hidden
				break
			}
		}
	}
	// The series at the front stays there too, and the crosshair on its datum.
	// Series without a name keep their place.
	moved := func(i int) int {
		if i < 0 || i >= len(m.series) {
			return i
		}
		name := m.series[i].name
		if name == "" || i < len(next) && next[i].name == name {
			return i
		}
		return slices.IndexFunc(next, func(s Series) bool { return s.name == name })
	}
	m.front, m.aim.at.series = moved(m.front), moved(m.aim.at.series)
	// The pointer stays on its place in the legend, whichever name is there now.
	if m.over >= len(next) || m.over >= 0 && next[m.over].name == "" {
		m.over = -1
	}
	m.series = next
	return m
}

// X sets the scale of the x-axis, for example [Time]. The default is [Linear].
// It fits the data exactly, unless it has a [Scale.Range] or the bars go across.
func (m *Plot) X(s Scale) *Plot { m.x = s; return m }

// Y sets the scale of the y-axis, for example [Log]. The default is [Linear].
// It fits the data and goes on to the next tick, unless it has a [Scale.Range].
//
// With [Categories], the plot is sideways: its bars go across, the grid is up
// from the x-axis, and the crosshair goes from one row to the next.
func (m *Plot) Y(s Scale) *Plot { m.y = s; return m }

// Titles says what the axes show, such as "requests/s". The y-axis has its
// title above it, and the x-axis below. Empty shows none.
func (m *Plot) Titles(x, y string) *Plot { m.xTitle, m.yTitle = x, y; return m }

// Axes sets which axes and gridlines are drawn. The default is [AxisX] |
// [AxisY] | [GridY], or [GridX] in place of GridY if the y-axis has
// [Categories], which have no gridlines.
func (m *Plot) Axes(a Axes) *Plot { m.axes, m.axesSet = a, true; return m }

// Stacked puts the [Bars] of the series on top of each other, rather than side
// by side. Values below zero go down from it. It suits parts of a whole.
func (m *Plot) Stacked(stacked bool) *Plot { m.bars.stacked = stacked; return m }

// BarSize sets how many cells wide [Bars] are at most, and how many are between
// those side by side. With a width of 0, the default, they fill about two thirds
// of the room.
func (m *Plot) BarSize(width, gap int) *Plot { m.bars.width, m.bars.gap = width, gap; return m }

// Values writes the value of each of the [Bars] at its end, or the sum of
// a stack. If there isn't room for all of them, none show.
func (m *Plot) Values(show bool) *Plot { m.bars.values = show; return m }

// Notes sets what's pointed out in the plot: limits, parts of an axis, and things that
// happened:
//
//	m.latency.Notes(
//		chart.RuleY(0.2).Label("SLO 200ms").Tone(style.Warning),
//		chart.SpanX(from, to).Label("outage").Tone(style.Danger),
//		chart.RuleX(at).Label("v2.3"),
//	)
//
// The scales don't make room for them, as [Scale.Include] does.
func (m *Plot) Notes(notes ...Note) *Plot { m.notes = notes; return m }

// Legend sets where the legend goes. It shows once there are two series with
// names. The default is [LegendTop].
func (m *Plot) Legend(l Legend) *Plot { m.legend = l; return m }

// Reach sets which data the pointer and the keys find. The default is
// [ReachColumn].
func (m *Plot) Reach(r Reach) *Plot { m.reach = r; m.aim = aim{}; return m }

// Highlight makes a series stand out while the pointer is on what it draws, such as
// its line or a bar: the others fade, as they do for its name in the legend. In
// a mirrored plot, the pointer can be anywhere on that side of zero.
func (m *Plot) Highlight(on bool) *Plot { m.highlight = on; return m }

// Zoom sets which axes the user can zoom into: with the wheel, around the pointer,
// or with keys. A drag moves the plot, and so does the wheel sideways or with
// shift. Once it's let go, the plot coasts to a stop. A double click goes back to the
// start. The default is [NoZoom].
//
// The wheel is left to the nodes around the plot while there's nothing to zoom
// out of. If the scale has a [Scale.Last], the user can also go back to older
// data (see [Plot.Live]).
func (m *Plot) Zoom(z Zoom) *Plot {
	if z != m.zoom {
		m.zoom, m.drag = z, nil
	}
	return m
}

// EmptyText sets what the plot says when there's no data. The default is "No
// data".
func (m *Plot) EmptyText(s string) *Plot { m.empty = s; return m }

// Marker sets how the marks are drawn. The default is [Braille].
func (m *Plot) Marker(k Marker) *Plot { m.marker = k; m.styles.Reset(); return m }

// Styles sets how the plot looks, whatever the theme. It replaces the styles
// of its [Plot.Marker].
func (m *Plot) Styles(st PlotStyles) *Plot { m.styles.Set(st); return m }

// StylesFunc sets fn to return the plot's styles, in place of those of its
// [Plot.Marker]. The scope passed to fn is for the theme and the layer the plot
// is drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the plot is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *Plot) StylesFunc(fn func(sc style.Scope) PlotStyles) *Plot { m.styles.Func(fn); return m }

// KeyMap sets the keys the plot handles while it has focus.
func (m *Plot) KeyMap(km PlotKeyMap) *Plot { m.keys.Set(km); return m }

// Rebind makes the plot look up the keys of its [PlotKeyMap] by ID in lk, for
// example in the user's keymap.
func (m *Plot) Rebind(lk key.Lookup) *Plot { m.keys.Use(lk); return m }

// Tip sets fn to return what the box beside the crosshair shows, for the data
// it's on. If fn returns nil, there's no box. By default, it has the x value,
// and the name and the y value of each series.
func (m *Plot) Tip(fn func([]Datum) bloom.Child) *Plot { m.tip = fn; return m }

// OnPick sets fn to run when the user clicks on data, or presses enter with the
// crosshair on it. Without it, a click is left to the nodes around the plot.
func (m *Plot) OnPick(fn func([]Datum) tea.Cmd) *Plot { m.onPick = fn; return m }

// OnZoom sets fn to run when the user zooms or pans, with the part of the axis
// that the data go along that's now in sight. It can load more of the data, or
// zoom another plot along with this one with [Plot.ZoomWith]. New data that move the
// plot on don't run it. If the plot moves there, or coasts after a drag, fn runs once, as
// it starts, with where it goes.
func (m *Plot) OnZoom(fn func(lo, hi float64) tea.Cmd) *Plot { m.onZoom = fn; return m }

// OnHover sets fn to run when another part of the plot comes under the pointer: an
// axis, a series or a name in the legend. Along a line or an axis, that's each
// value. It's [NoPart] if there's none.
func (m *Plot) OnHover(fn func(Part) tea.Cmd) *Plot { m.onHoverPart = fn; return m }

// OnClick sets fn to run when the user clicks on an axis, a series or a name in
// the legend. A name still hides its series or shows it, before fn runs, also with
// the key for that. To find data wherever the click is, use [Plot.OnPick]. A plot
// can have both.
func (m *Plot) OnClick(fn func(Part) tea.Cmd) *Plot { m.onClickPart = fn; return m }

// FocusFrom makes the plot take its focus from f, the model's focus. The plot
// is then focused while f has its ID, and with [bloom.WithFocus], tab and
// a click can focus it.
//
// Without FocusFrom, the plot keeps its own focus, which [Plot.Focus],
// [Plot.Blur] and a click change. If a node around the plot can take the
// model's focus, the plot is then drawn focused only while the nearest such
// node has that focus (see [bloom.Context.Focus]).
func (m *Plot) FocusFrom(f *bloom.Focus) *Plot { m.focus = f; return m }

// Focus focuses the plot.
func (m *Plot) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the plot.
func (m *Plot) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the plot has focus.
func (m *Plot) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// Shown reports whether series i is drawn, rather than hidden.
func (m *Plot) Shown(i int) bool { return i >= 0 && i < len(m.series) && !m.series[i].hidden }

// Show draws series i, or hides it, as a click on its name in the legend does.
// The other series keep their colors.
func (m *Plot) Show(i int, show bool) *Plot {
	if i >= 0 && i < len(m.series) {
		m.series[i].hidden = !show
	}
	return m
}

// Pointed returns the data at the crosshair as the plot was last drawn, by
// series, for example to show them elsewhere. It returns none while there is no
// crosshair.
func (m *Plot) Pointed() []Datum { return m.data(m.drawn.found) }

// data returns the data of hits.
func (m *Plot) data(hits []hit) []Datum {
	out := make([]Datum, 0, len(hits))
	for _, h := range hits {
		if h.series < len(m.series) {
			y := h.y
			if h.down {
				y = -y
			}
			out = append(out, Datum{Series: h.series, Name: m.series[h.series].name, Index: h.index, X: h.x, Y: y})
		}
	}
	return out
}

// sideways reports whether the data go down the y-axis, rather than along the
// x-axis.
func (m *Plot) sideways() bool { return sideways(&m.x, &m.y) }

func sideways(x, y *Scale) bool { return y.kind == categoryScale && x.kind != categoryScale }

// legendary reports whether the plot has a legend.
func (m *Plot) legendary() bool {
	if m.legend >= NoLegend {
		return false
	}
	named := 0
	for i := range m.series {
		if m.series[i].name != "" {
			named++
		}
	}
	return named > 1
}

// chosen returns the series that's marked in the legend, by the pointer or else
// by the keys, or -1 if none is. It can be hidden. What the keys chose only counts
// while the plot has the focus.
func (m *Plot) chosen() int {
	switch {
	case m.over >= 0:
		return m.over
	case m.Shown(m.drawn.lit):
		return m.drawn.lit
	case m.drawn.away:
		return -1
	}
	return m.front
}

// pointed returns the series to highlight because the pointer is on it, in the plot
// as it was last drawn, or -1.
func (m *Plot) pointed() int {
	d := &m.drawn
	if !m.highlight || m.aim.by != aimPointer || m.aim.quiet {
		return -1
	}
	at, ok := d.dotAt(m.aim.cell)
	if !ok {
		return -1
	}
	if i := d.area.Canvas.ownerAt(m.aim.cell[0]-d.plot.Min.X, m.aim.cell[1]-d.plot.Min.Y); i >= 0 {
		return i
	}
	if m.reach == ReachNear {
		// Close to a point is as good as on it.
		if d.found = m.find(d.found); len(d.found) > 0 {
			return d.found[0].series
		}
		return -1
	}
	if !d.area.YScale.mirror.halves() {
		return -1
	}
	found, below := -1, at[1] > d.area.Base()
	for i := range d.area.hits {
		if h := &d.area.hits[i]; h.dotted && h.down == below && h.series != found {
			if found >= 0 {
				return -1 // it could be either
			}
			found = h.series
		}
	}
	return found
}

// raised returns the series at the front, or -1 if none is.
func (m *Plot) raised() int {
	i := m.chosen()
	if !m.Shown(i) {
		return -1
	}
	return i
}
