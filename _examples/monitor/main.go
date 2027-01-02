// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command monitor is a tour of the chart petal's histories, as a monitor of
// a made-up machine:
//
//   - the network, with what's received going up and what's sent going down, and
//     a line between them. The titles have the rates now and the highest one of each
//   - the load of the CPU, from calm to alarming colors
//   - the memory, in the color of its series, on axes
//
// The newest values come in at the right, five times a second. Point at a graph for
// the values there, or move the crosshair with keys in the one that has focus. Pointing
// at one direction of the network fades the other.
//
// c changes the colors: a ramp by height, the color of the series from faint to
// full, or that color alone. v changes the marker. s gives each direction of the
// network a scale of its own, so that the smaller one fills its half, or one scale for
// both, so that they can be compared. p stops new values from coming in.
//
// Keys: tab goes to the next graph, left and right move the crosshair, c changes the
// colors, v the marker, s the scales, p pauses, and q or ctrl+c quits.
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
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Colors, Marker, Scales, Pause, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Colors: key.New("app.colors", "colors", "c"),
		Marker: key.New("app.marker", "marker", "v"),
		Scales: key.New("app.scales", "scales", "s"),
		Pause:  key.New("app.pause", "pause", "p"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

const (
	every  = 200 * time.Millisecond // how often the machine is measured
	window = time.Minute            // how much of the time is in sight
	kept   = int(window / every)
)

// start is when the machine was first measured.
var start = time.Date(2026, time.March, 9, 13, 10, 0, 0, time.UTC)

// colorings are the ways to color a history that c goes through.
var colorings = []string{"by height", "faint to full", "solid"}

type tickMsg struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys
	bar   *help.Bar

	rx, tx, cpu, memory *chart.History
	net, load, used     *chart.Plot
	received, sent      style.Tone // the colors of rx and tx

	n        int // measurements so far
	coloring int
	marker   chart.Marker
	cross    chart.Crosshair // of all of the graphs
	split    bool
	paused   bool
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys()}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))
	m.bar = help.NewBar(m.ui)

	history := func() *chart.History { return chart.NewHistory().Keep(kept) }
	m.rx, m.tx, m.cpu, m.memory = history(), history().Down(true), history().Ramp(chart.Heat), history()
	for range kept {
		m.measure()
	}

	plot := func(y chart.Scale) *chart.Plot {
		return chart.NewPlot().X(chart.Time().In(time.UTC).Last(window.Seconds())).Y(y).
			Axes(chart.NoAxes).Legend(chart.NoLegend).FocusFrom(&m.focus)
	}
	// The first two are the easiest to tell apart in the theme.
	tones := chart.SeriesTones(t.Scope)
	m.received, m.sent = tones[0], tones[1]
	percent := chart.Linear().Range(0, 100).Format(func(v float64) string { return fmt.Sprintf("%.0f%%", v) })
	m.net = plot(chart.Linear().Format(rate)).
		SetSeries(chart.NewSeries("rx", m.rx).Tone(m.received), chart.NewSeries("tx", m.tx).Tone(m.sent)).
		Axes(chart.AxisY | chart.ZeroLine).Highlight(true)
	m.load = plot(percent).SetSeries(chart.NewSeries("cpu", m.cpu))
	m.used = plot(percent).SetSeries(chart.NewSeries("memory", m.memory).Tone(style.Info)).
		Axes(chart.AxisX | chart.AxisY | chart.GridY)
	for _, p := range []*chart.Plot{m.net, m.load, m.used} {
		p.CrosshairFrom(&m.cross)
	}
	m.focus.Set(m.net.ID())
	return m
}

func rate(v float64) string { return feedback.Bytes(v) + "/s" }

// Init starts the measurements.
func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick()) }

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

// measure adds a value to each history.
func (m *model) measure() {
	at, x := float64(m.n), chart.Unix(start.Add(time.Duration(m.n)*every))
	// wave returns a value from 0 to 1 that rises and falls at its own pace.
	wave := func(pace float64) float64 {
		v := 0.45 + 0.3*math.Sin(at*pace) + 0.15*math.Sin(at*pace*3.7+1) + 0.1*math.Sin(at*pace*11)
		return min(max(v, 0), 1)
	}
	m.rx.Push(x, 112e6*wave(0.11))
	m.tx.Push(x, 31e6*wave(0.083))
	m.cpu.Push(x, 100*wave(0.095))
	m.memory.Push(x, 48+30*wave(0.017))
	m.n++
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	if _, ok := msg.(tickMsg); ok {
		if !m.paused {
			m.measure()
		}
		return m, tea.Batch(cmd, tick())
	}
	return m, cmd
}

func (m *model) nextColors() tea.Cmd {
	m.coloring = (m.coloring + 1) % len(colorings)
	for _, h := range []*chart.History{m.rx, m.tx, m.cpu, m.memory} {
		h.Solid(m.coloring == 2)
	}
	m.cpu.Ramp(nil)
	if m.coloring == 0 {
		m.cpu.Ramp(chart.Heat)
	}
	return nil
}

func (m *model) nextMarker() tea.Cmd {
	m.marker = (m.marker + 1) % (chart.ASCII + 1)
	for _, p := range []*chart.Plot{m.net, m.load, m.used} {
		p.Marker(m.marker)
	}
	return nil
}

func (m *model) toggleScales() tea.Cmd {
	m.split = !m.split
	m.net.Y(chart.Linear().Format(rate).Split(m.split))
	return nil
}

// scales says how the network is scaled, and returns the binding that changes it.
func (m *model) scales() (now string, change key.Binding) {
	change = m.keys.Scales
	if m.split {
		change.Label = "one scale"
		return "own scales", change
	}
	change.Label = "own scales"
	return "one scale", change
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

// pane puts a graph in a box, with titles on its border.
func (m *model) pane(title, note string, now, peak, graph bloom.Child) bloom.Child {
	return bloom.Box(m.theme.Box(style.Idle).Padding(0, 1), graph).
		Edge(bloom.Top, bloom.Start, bloom.Row(
			bloom.Text(title).Style(m.theme.Heading()), bloom.Text(note).Style(m.theme.Muted()),
		).Gap(1)).
		Edge(bloom.Top, bloom.End, now).
		Edge(bloom.Bottom, bloom.Start, peak).
		Edge(bloom.Bottom, bloom.End, bloom.Text(fmt.Sprintf("%.0fs", window.Seconds())).Style(m.theme.Muted()))
}

func (m *model) layout() bloom.Child {
	text := func(tone style.Tone, format string, v func() (float64, bool)) bloom.Child {
		value, _ := v()
		return bloom.Text(fmt.Sprintf(format, rate(value))).Style(m.theme.ToneText(tone))
	}
	percent := func(prefix string, tone style.Tone, v func() (float64, bool)) bloom.Child {
		value, _ := v()
		return bloom.Text(fmt.Sprintf("%s%.0f%%", prefix, value)).Style(m.theme.ToneText(tone))
	}
	scale, rescale := m.scales()
	return bloom.Column(
		bloom.Grow(5, m.pane("net eth0", scale,
			bloom.Row(text(m.received, "▲ rx %s", m.rx.Last), text(m.sent, "▼ tx %s", m.tx.Last)).Gap(2),
			bloom.Row(text(style.Neutral, "peak ▲ %s", m.rx.Peak), text(style.Neutral, "▼ %s", m.tx.Peak)).Gap(1), m.net)),
		bloom.Grow(4, bloom.Row(
			bloom.Fill(m.pane("cpu", "", percent("", style.Success, m.cpu.Last), percent("peak ", style.Neutral, m.cpu.Peak), m.load)),
			bloom.Fill(m.pane("memory", "", percent("", style.Info, m.memory.Last), percent("peak ", style.Neutral, m.memory.Peak), m.used)),
		).Gap(1)),
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(" "+colorings[m.coloring]+" · "+m.marker.String()+" ·").Style(m.theme.Muted())),
			bloom.Fill(m.bar),
		).Gap(1)),
	).Keys(
		key.Do(m.keys.Colors, m.nextColors),
		key.Do(m.keys.Marker, m.nextMarker),
		key.Do(rescale, m.toggleScales),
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
