// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command market follows a made-up price.
//
// Each candle is an hour: how the price went from its start to its end, and how high and low
// it got. Behind them is the range that the price is usually in, around its average. The notes
// say when something happened, and at which price to sell. Below is how much was traded, and
// beside that how much the price moves within an hour, by the part of the day.
//
// Point at the price or at what was traded: they share the crosshair.
//
// Keys: tab goes to the next plot, left and right move the crosshair, v changes the marker,
// b takes away the range and the average, w shows more or less of the time, p pauses, and q
// or ctrl+c quits.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Marker, Band, Window, Pause, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Marker: key.New("app.marker", "marker", "v"),
		Band:   key.New("app.band", "band", "b"),
		Window: key.New("app.window", "window", "w"),
		Pause:  key.New("app.pause", "pause", "p"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// every is how often the price moves.
const every = 150 * time.Millisecond

// windows are how many days w shows.
var windows = []int{4, 2, 7}

// The series of the price that b hides.
const (
	seriesBand = iota
	seriesAverage
)

type tickMsg struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys
	bar   *help.Bar

	market *market

	candles              *chart.Candles
	average, high, low   *chart.Line
	volume               *chart.Bars
	spread               *chart.Boxes
	cross                chart.Crosshair // of the price and the volume
	price, traded, moves *chart.Plot

	marker chart.Marker
	window int
	paused bool
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{
		theme: t, keys: defaultKeys(), market: newMarket(), candles: chart.NewCandles(),
		average: chart.NewLine(), high: chart.NewLine(), low: chart.NewLine(),
		volume: chart.NewBars(), spread: chart.NewBoxes(),
	}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))
	m.bar = help.NewBar(m.ui)

	m.price = chart.NewPlot(
		chart.NewSeries("", chart.NewBetween(m.high, m.low)).Tone(style.Info),
		chart.NewSeries("average", m.average).Tone(style.Info),
		chart.NewSeries("price", m.candles).Tone(style.Neutral),
	).Y(chart.Linear().Format(func(v float64) string { return fmt.Sprintf("$%.2f", v) })).CrosshairFrom(&m.cross).Notes(
		chart.RuleX(chart.Unix(opened.Add(11*24*time.Hour+14*time.Hour))).Label("earnings"),
		chart.RuleY(68).Label("sell at 68").Tone(style.Warning),
	)
	m.traded = chart.NewPlot(chart.NewSeries("traded", m.volume).Tone(style.Secondary)).
		Titles("", "traded").Legend(chart.NoLegend).CrosshairFrom(&m.cross)
	m.moves = chart.NewPlot(chart.NewSeries("", m.spread).Tone(style.Secondary)).Titles("moves in an hour, $", "").
		Y(chart.Categories(parts...))
	for _, p := range m.plots() {
		p.FocusFrom(&m.focus)
	}
	m.refresh()
	m.show()
	m.focus.Set(m.price.ID())
	return m
}

func (m *model) plots() []*chart.Plot { return []*chart.Plot{m.price, m.traded, m.moves} }

// refresh draws the hours as they are now.
func (m *model) refresh() {
	n := len(m.market.hours)
	at, candles, volume := make([]float64, n), make([]chart.Candle, n), make([]float64, n)
	average, high, low := make([]float64, n), make([]float64, n), make([]float64, n)
	for i, h := range m.market.hours {
		mid, off := m.market.band(i)
		at[i], candles[i], volume[i] = chart.Unix(h.at), h.price, h.volume
		average[i], high[i], low[i] = mid, mid+off, mid-off
	}
	m.candles.SetValues(candles...).At(at...)
	m.volume.SetValues(volume...).At(at...)
	m.average.SetValues(average...).At(at...)
	m.high.SetValues(high...).At(at...)
	m.low.SetValues(low...).At(at...)
	m.spread.SetValues(m.market.spread()...)
}

// show puts as much of the time in sight as w says.
func (m *model) show() {
	x := chart.Time().In(time.UTC).Last((time.Duration(windows[m.window]) * 24 * time.Hour).Seconds())
	m.price.X(x)
	m.traded.X(x)
}

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	if _, ok := msg.(tickMsg); ok {
		if !m.paused {
			m.market.move()
			m.refresh()
		}
		cmd = tea.Batch(cmd, tick())
	}
	return m, cmd
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "market"
	return v
}

func (m *model) layout() bloom.Child {
	about := fmt.Sprintf("$%.2f · %d days · %s", m.market.price, windows[m.window], m.marker)
	return bloom.Box(m.theme.Fill().Padding(1, 2, 0), bloom.Column(
		bloom.Grow(5, m.price),
		bloom.Grow(3, bloom.Row(bloom.Grow(3, m.traded), bloom.Grow(2, m.moves)).Gap(3)),
		bloom.Fixed(1, bloom.Row(bloom.Fill(m.bar), bloom.Auto(bloom.Text(about).Style(m.theme.Muted()))).Gap(2)),
	).Gap(1)).Keys(
		key.Do(m.keys.Marker, func() tea.Cmd {
			m.marker = (m.marker + 1) % (chart.ASCII + 1)
			for _, p := range m.plots() {
				p.Marker(m.marker)
			}
			return nil
		}),
		key.Do(m.keys.Band, func() tea.Cmd {
			show := !m.price.Shown(seriesBand)
			m.price.Show(seriesBand, show).Show(seriesAverage, show)
			return nil
		}),
		key.Do(m.keys.Window, func() tea.Cmd { m.window = (m.window + 1) % len(windows); m.show(); return nil }),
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
