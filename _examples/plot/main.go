// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command plot is a tour of the chart petal's plot, which gives a chart its
// scales, axes, legend and crosshair. The chart only says what its marks are:
// lines, points or bars.
//
// The plot at the top has the requests to three services in the last hour, and
// moves on as new ones come in. The wheel zooms into it, and a drag goes back to
// older ones, which then stay in sight. Notes say what the limit is, and when there were new
// versions. Drag to the end, or double click, to follow
// the new ones again. Below are the requests of each region as bars, which are
// side by side, stacked, or stacked and across. Beside them are the size and
// duration of requests as points, both on logarithmic scales. Each kind of point
// has a shape. The wheel and drags work on both axes there.
//
// Point at a plot to see the values there. On a line, a bar or a point, the other
// series fade. Click a name in a legend to hide its series, or point at it to bring
// that to the front. The keys do the same in the plot that has focus, which tab moves
// on. What they did there is out of sight until it has the focus again. A click on a line, an axis or a point
// says what's there.
//
// v changes the marker: braille, octants, sextants, quadrants, half blocks, or
// whole cells, the characters of borders, or ASCII. Not every terminal draws octants and sextants. y changes the
// scale of the requests between linear and logarithmic. b arranges the bars in
// another way. g goes through the grids. p stops new requests from coming in.
//
// Keys: tab goes to the next plot, left and right move the crosshair, up and
// down go through the legend, where space hides a series, esc clears both, + and -
// zoom, shift with left and right pans, 0 resets the zoom, v changes the marker, y the scale, b the bars, g the grid, p pauses, and q or
// ctrl+c quits.
package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Marker, Scale, Bars, Grid, Pause, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Marker: key.New("app.marker", "marker", "v"),
		Scale:  key.New("app.scale", "scale", "y"),
		Bars:   key.New("app.bars", "bars", "b"),
		Grid:   key.New("app.grid", "grid", "g"),
		Pause:  key.New("app.pause", "pause", "p"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

const (
	// every is how often new requests come in, and span how much time each of
	// them stands for.
	every = 200 * time.Millisecond
	span  = 30 * time.Second
	// shown is how much of the time is in sight, and kept how many values of
	// a service there are to go back to.
	shown = time.Hour
	kept  = 600
	// releases is how many values there are from one version of the services to the next.
	releases = 90
)

// start is when the first requests came in.
var start = time.Date(2026, time.March, 9, 13, 10, 0, 0, time.UTC)

// services are what the requests go to, with how many each gets at most.
var services = []struct {
	name string
	size float64
}{{"api", 900}, {"web", 420}, {"jobs", 60}}

// grids are the grids that g goes through.
var grids = []chart.Axes{chart.GridY, chart.GridX | chart.GridY, chart.NoAxes}

// arrangements are the ways to arrange bars that b goes through.
var arrangements = []string{"side by side", "stacked", "across"}

// tickMsg brings in new requests.
type tickMsg struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys
	bar   *help.Bar

	requests, regions, sizes *chart.Plot
	lines                    []*chart.Line
	n                        int // values so far

	marker chart.Marker
	bars   int
	grid   int
	log    bool
	paused bool
	picked string
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), picked: "click a point"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))
	m.bar = help.NewBar(m.ui)

	var series []chart.Series
	for i, s := range services {
		l := chart.NewLine().Keep(kept).Area(i == 0)
		m.lines = append(m.lines, l)
		series = append(series, chart.NewSeries(s.name, l))
	}
	for range kept {
		m.advance()
	}
	m.requests = chart.NewPlot(series...).
		X(chart.Time().In(time.UTC).Last(shown.Seconds())).Titles("", "requests/s").
		Zoom(chart.ZoomAlong).OnClick(m.clicked)
	m.note()

	m.regions = chart.NewPlot(
		chart.NewSeries("cached", chart.NewBars(812, 655, 298, 124, 76)),
		chart.NewSeries("not cached", chart.NewBars(240, 310, 122, 90, 41)),
	).Values(true).OnPick(m.pickRegion)
	m.arrange()

	// The same points in every run.
	rnd := rand.New(rand.NewPCG(7, 11)) //nolint:gosec // not for security
	hit, miss := chart.NewPoints(), chart.NewPoints()
	for range 60 {
		size := math.Pow(10, 2.5+3*rnd.Float64())
		hit.Push(size, 0.002*math.Pow(size/300, 0.3)*(1+rnd.Float64()))
		size = math.Pow(10, 2.5+3*rnd.Float64())
		miss.Push(size, 0.04*math.Pow(size/300, 0.4)*(1+2*rnd.Float64()))
	}
	m.sizes = chart.NewPlot(chart.NewSeries("cached", hit), chart.NewSeries("not cached", miss)).
		X(chart.Log()).Y(chart.Log().Format(milliseconds)).Titles("bytes", "duration").
		Reach(chart.ReachNear).Zoom(chart.ZoomBoth).Legend(chart.LegendBottom).OnPick(m.pick)

	for _, p := range m.plots() {
		p.FocusFrom(&m.focus).Highlight(true)
	}
	m.focus.Set(m.requests.ID())
	return m
}

func milliseconds(v float64) string {
	return time.Duration(v * float64(time.Second)).Round(100 * time.Microsecond).String()
}

func (m *model) plots() []*chart.Plot { return []*chart.Plot{m.requests, m.regions, m.sizes} }

// arrange puts the bars in the arrangement that's on.
func (m *model) arrange() {
	regions := chart.Categories("iad", "fra", "sin", "gru", "syd")
	m.regions.Stacked(m.bars > 0).X(regions).Y(chart.Linear()).Titles("", "requests by region")
	if m.bars == 2 {
		m.regions.X(chart.Linear()).Y(regions).Titles("requests by region", "")
	}
}

func (m *model) nextBars() tea.Cmd {
	m.bars = (m.bars + 1) % len(arrangements)
	m.arrange()
	m.picked = arrangements[m.bars]
	return nil
}

// pickRegion says how many requests the bars that were clicked stand for.
func (m *model) pickRegion(data []chart.Datum) tea.Cmd {
	total := 0.0
	for _, d := range data {
		if m.bars == 2 {
			d.Y = d.X
		}
		total += d.Y
	}
	m.picked = fmt.Sprintf("%.0f requests", total)
	return nil
}

// pick says which point was clicked.
func (m *model) pick(data []chart.Datum) tea.Cmd {
	d := data[0]
	m.picked = fmt.Sprintf("%s, %.0f bytes in %s", d.Name, d.X, milliseconds(d.Y))
	return nil
}

// clicked says which part of the requests was clicked.
func (m *model) clicked(p chart.Part) tea.Cmd {
	at := time.Unix(int64(p.X), 0).UTC().Format("15:04")
	switch p.Kind {
	case chart.PartSeries:
		m.picked = fmt.Sprintf("%s, %.0f requests/s at %s", p.Name, p.Y, at)
	case chart.PartAxisX:
		m.picked = "at " + at
	case chart.PartAxisY:
		m.picked = fmt.Sprintf("%.0f requests/s", p.Y)
	case chart.PartLegend, chart.NoPart:
	}
	return nil
}

// state says whether the requests in sight are the latest.
func (m *model) state() string {
	switch {
	case m.paused:
		return "paused"
	case m.requests.Live():
		return "live"
	}
	return "history"
}

// Init starts the requests.
func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick()) }

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

// advance brings in one value for each service.
func (m *model) advance() {
	at := float64(m.n)
	for i, s := range services {
		wave := 0.55 + 0.25*math.Sin(at/17+float64(i)) + 0.12*math.Sin(at/5+2*float64(i)) + 0.05*math.Sin(at*1.7)
		m.lines[i].Push(chart.Unix(start.Add(time.Duration(m.n)*span)), math.Round(s.size*wave))
	}
	m.n++
}

// note points out the limit, and when there were new versions, one after the other.
func (m *model) note() {
	notes := []chart.Note{chart.RuleY(800).Label("limit").Tone(style.Warning)}
	for i := max(m.n-kept, 0)/releases + 1; i*releases < m.n; i++ {
		at := chart.Unix(start.Add(time.Duration(i*releases) * span))
		notes = append(notes, chart.RuleX(at).Label(fmt.Sprintf("v2.%d", i)))
	}
	m.requests.Notes(notes...)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	if _, ok := msg.(tickMsg); ok {
		if !m.paused {
			m.advance()
			m.note()
		}
		return m, tea.Batch(cmd, tick())
	}
	return m, cmd
}

func (m *model) nextMarker() tea.Cmd {
	m.marker = (m.marker + 1) % (chart.ASCII + 1)
	for _, p := range m.plots() {
		p.Marker(m.marker)
	}
	return nil
}

func (m *model) nextScale() tea.Cmd {
	m.log = !m.log
	if m.log {
		m.requests.Y(chart.Log())
	} else {
		m.requests.Y(chart.Linear())
	}
	return nil
}

func (m *model) nextGrid() tea.Cmd {
	m.grid = (m.grid + 1) % len(grids)
	for _, p := range m.plots() {
		p.Axes(chart.AxisX | chart.AxisY | grids[m.grid])
	}
	return nil
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), bloom.Column(
			bloom.Grow(3, m.requests),
			bloom.Grow(2, bloom.Row(bloom.Grow(2, m.regions), bloom.Grow(3, m.sizes)).Gap(3)),
		).Gap(1))),
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(" "+m.state()+" · "+m.marker.String()+" · "+m.picked+" ·").Style(m.theme.Muted())),
			bloom.Fill(m.bar),
		).Gap(1)),
	).Keys(
		key.Do(m.keys.Marker, m.nextMarker),
		key.Do(m.keys.Scale, m.nextScale),
		key.Do(m.keys.Bars, m.nextBars),
		key.Do(m.keys.Grid, m.nextGrid),
		key.Do(m.keys.Pause, func() tea.Cmd { m.paused = !m.paused; return nil }),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Exit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
