// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command sparklines is a tour of the chart petal's sparklines, with the made-up
// numbers of a few services:
//
//   - the looks: blocks, a line and an area, each with the last value, and once more
//     with two rows
//   - the highest and the lowest value, in colors of their own
//   - thresholds, which color each cell by its value
//   - values on both sides of zero: a horizon, which folds them over so that they fit in a
//     row, and wins, which only say on which side they are
//   - a table with a sparkline in each row. They have one scale, so they compare
//   - a status bar with two of them, and one in a sentence, which is only text
//
// New values come in at the right, five times a second.
//
// v changes the dots of the lines and the areas, for fonts without braille. s starts
// the scales at the lowest value rather than at zero, so that small changes show. p
// stops new values from coming in.
//
// Keys: v changes the marker, s the scales, p pauses, up and down move in the table,
// and q or ctrl+c quits.
package main

import (
	"fmt"
	"math"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Marker, Scales, Pause, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Marker: key.New("app.marker", "marker", "v"),
		Scales: key.New("app.scales", "scales", "s"),
		Pause:  key.New("app.pause", "pause", "p"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

const (
	every = 200 * time.Millisecond // how often new values come in
	kept  = 48                     // how many of them a sparkline shows
	// labelWidth is the width of the names before the sparklines.
	labelWidth = 12
)

// service is a row of the table.
type service struct {
	name           string
	latency        *chart.Sparkline // in seconds
	base, size     float64          // of its latency
	errors, failed float64          // its error rate in percent, and that now
}

// line is a sparkline of the tour, with its name.
type line struct {
	name   string
	spark  *chart.Sparkline
	change bool // whether its values are on both sides of zero
}

type tickMsg struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys
	hints *help.Bar

	lines    []line
	services []*service
	table    *table.Model[*service]
	bar      *nav.StatusBar
	cpu, mem *chart.Sparkline
	errors   []float64 // for the sentence

	n      int // values so far
	marker chart.Marker
	lowest bool
	paused bool
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), bar: nav.NewStatusBar()}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	m.hints = help.NewBar(m.ui)

	percent := chart.Linear().Format(func(v float64) string { return fmt.Sprintf("%.0f%%", v) })
	spark := func() *chart.Sparkline { return chart.NewSparkline().Keep(kept).Y(percent).Labels(chart.SparkLast) }
	signed := func(look chart.SparklineLook) *chart.Sparkline {
		return chart.NewSparkline().Keep(kept).Look(look).Labels(chart.SparkLast).
			Y(chart.Linear().Format(func(v float64) string { return fmt.Sprintf("%+.0f", v) }))
	}
	m.lines = []line{
		{"blocks", spark(), false},
		{"line", spark().Look(chart.SparkLine).Tone(style.Info), false},
		{"area", spark().Look(chart.SparkArea).Tone(style.Secondary), false},
		{"extremes", spark().Extremes(true).Labels(chart.SparkLast | chart.SparkHigh | chart.SparkLow), false},
		{"thresholds", spark().Thresholds(55, 75), false},
		{"two rows", spark().Look(chart.SparkLine).Height(2).Tone(style.Info), false},
		{"", spark().Look(chart.SparkArea).Height(2).Thresholds(55, 75), false},
		{"horizon", signed(chart.SparkHorizon), true},
		{"wins", signed(chart.SparkWins), true},
	}
	load := func() *chart.Sparkline { return spark().Y(percent.Range(0, 100)).Width(12).Keep(24) }
	m.cpu, m.mem = load().Thresholds(55, 75), load().Tone(style.Info)

	m.services = []*service{
		{name: "api-gateway", base: 0.040, size: 0.012, errors: 0.1},
		{name: "billing", base: 0.110, size: 0.080, errors: 2.4},
		{name: "search", base: 0.070, size: 0.030, errors: 0.6},
		{name: "web", base: 0.022, size: 0.006, errors: 0.2},
	}
	for _, s := range m.services {
		s.latency = chart.NewSparkline().Keep(kept).Y(chart.Duration().Range(0, 0.2)).Tone(style.Info).Thresholds(0.1, 0.16)
	}
	for range kept {
		m.measure()
	}

	right := lipgloss.Right
	m.table = table.New(
		table.NewColumn("SERVICE", func(s *service) string { return s.name }),
		table.NewColumn("P95", func(*service) string { return "" }).Width(24).Grow(1).
			Render(func(c table.Cell[*service]) bloom.Child { return c.Row.latency }),
		table.NewColumn("NOW", func(s *service) string {
			v, _ := s.latency.Last()
			return fmt.Sprintf("%.0fms", v*1000)
		}).Align(right).Width(6),
		table.NewColumn("ERR", func(s *service) string { return fmt.Sprintf("%.1f%%", s.failed) }).Align(right).Width(5).
			Tone(func(s *service) style.Tone {
				if s.failed > 1 {
					return style.Danger
				}
				return style.Success
			}),
	).Key(func(s *service) string { return s.name }).SetRows(m.services).FocusFrom(&m.focus)
	m.focus.Set(m.table.ID())
	return m
}

// Init starts the values.
func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick()) }

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

// measure adds a value to each sparkline.
func (m *model) measure() {
	// wave returns a value from 0 to 1 that rises and falls at its own pace.
	wave := func(pace float64) float64 {
		at := float64(m.n)
		return min(max(0.5+0.3*math.Sin(at*pace)+0.15*math.Sin(at*pace*3.7+1)+0.1*math.Sin(at*pace*11), 0), 1)
	}
	for _, l := range m.lines {
		v := 12 + 80*wave(0.13)
		if l.change {
			v -= 52
		}
		l.spark.Push(v)
	}
	m.cpu.Push(20 + 70*wave(0.17))
	m.mem.Push(40 + 20*wave(0.05))
	for i, s := range m.services {
		s.latency.Push(s.base + s.size*(2*wave(0.09+0.03*float64(i))-1))
		s.failed = s.errors * (0.8 + 0.4*wave(0.05))
	}
	m.errors = append(m.errors, math.Round(9*wave(0.21)))
	m.errors = m.errors[max(len(m.errors)-12, 0):]
	m.n++
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	if _, ok := msg.(tickMsg); ok {
		if !m.paused {
			m.measure()
			m.table.Refresh()
		}
		return m, tea.Batch(cmd, tick())
	}
	tbl, _ := m.table.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, tbl)
}

func (m *model) nextMarker() tea.Cmd {
	m.marker = (m.marker + 1) % (chart.ASCII + 1)
	for _, l := range m.lines {
		l.spark.Marker(m.marker)
	}
	return nil
}

func (m *model) toggleScales() tea.Cmd {
	m.lowest = !m.lowest
	for _, l := range m.lines {
		l.spark.FromLowest(m.lowest)
	}
	return nil
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.MouseMode = tea.MouseModeAllMotion
	return v
}

func (m *model) layout() bloom.Child {
	muted := m.theme.Muted()
	rows := make([]bloom.Child, 0, len(m.lines))
	for _, l := range m.lines {
		rows = append(rows, bloom.Row(bloom.Fixed(labelWidth, bloom.Text(l.name).Style(muted)), bloom.Fill(l.spark)))
	}
	scale := "from zero"
	if m.lowest {
		scale = "from the lowest value"
	}
	box := m.theme.Box(style.Idle).Padding(0, 1)
	title := func(s string) bloom.Child { return bloom.Text(s).Style(m.theme.Heading()) }
	return bloom.Column(
		bloom.Box(box, bloom.Column(rows...)).
			Edge(bloom.Top, bloom.Start, title("looks")).
			Edge(bloom.Top, bloom.End, bloom.Text(m.marker.String()+" · "+scale).Style(muted)),
		bloom.Box(box, bloom.Fixed(len(m.services)+1, m.table)).Edge(bloom.Top, bloom.Start, title("in a table")),
		bloom.Box(box, bloom.Text("Errors went "+m.theme.ToneText(style.Danger).Render(chart.Spark(m.errors...))+
			" in the last few seconds.")).Edge(bloom.Top, bloom.Start, title("in a sentence")),
		bloom.Fill(nil),
		m.bar.Left(nav.Segment{Text: "main", Badge: true, Tone: style.Primary}, nav.Segment{Child: m.cpu, Text: "cpu"},
			nav.Segment{Child: m.mem, Text: "mem"}).
			Right(nav.Segment{Child: m.hints, MinWidth: 12}),
	).Keys(
		key.Do(m.keys.Marker, m.nextMarker),
		key.Do(m.keys.Scales, m.toggleScales),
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
