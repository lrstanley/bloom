// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command stats is a tour of the chart petal's stats: numbers that matter, each with
// how it changed and how it went. They're the made-up ones of a web service.
//
// The tiles are a [chart.StatGrid]. Make the window narrower, and they go on more rows.
// Make it lower, and the large one gets smaller, and then all of them are on one row
// each. The status bar has a stat too, on one row.
//
// Each compares the last days with the days before. An arrow says which way it went, and
// its color whether that's good, as fewer errors are. The arrow keys go to another day,
// and the digits that change roll over.
//
// Keys: left and right change the day, f the frames, and q or ctrl+c quits.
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
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Before, After, Frame, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Before: key.New("app.before", "day before", "left"),
		After:  key.New("app.after", "day after", "right"),
		Frame:  key.New("app.frame", "frame", "f"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

const (
	firstDay = 60 // which has enough days before it to compare with
	lastDay  = 90
)

// metric is a number of the service.
type metric struct {
	stat  *chart.Stat
	trend *chart.Sparkline
	days  int                   // how many it's of
	on    func(day int) float64 // what it was on a day
	total bool                  // it's the sum of its days, rather than the average
}

// over returns the metric for the days up to day, but not day itself.
func (m *metric) over(day int) float64 {
	sum := 0.0
	for d := day - m.days; d < day; d++ {
		sum += m.on(d)
	}
	if m.total {
		return sum
	}
	return sum / float64(m.days)
}

type model struct {
	ui    *bloom.Root
	theme *style.Theme
	keys  keys

	day     int
	frame   chart.StatFrame
	metrics []*metric
	tiles   *chart.StatGrid
	now     *chart.Stat // in the status bar
	bar     *nav.StatusBar
	hints   *help.Bar
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), day: firstDay + 20, bar: nav.NewStatusBar()}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithTooltips(bloom.Tooltips{}))
	m.hints = help.NewBar(m.ui)

	// wave returns a value around base, which rises and falls by size.
	wave := func(base, size, pace float64) func(int) float64 {
		return func(day int) float64 {
			at := float64(day)
			return base + size*(0.7*math.Sin(at*pace)+0.3*math.Sin(at*pace*2.7+1))
		}
	}
	percent := func(v float64) string { return fmt.Sprintf("%.2f%%", v) }
	latency := wave(0.138, 0.030, 0.31)

	uptime := chart.NewStat("Uptime", 0).Look(chart.StatLarge).Format(percent).
		Change(func(by float64) string { return fmt.Sprintf("%.2f pts", by) })
	m.metrics = []*metric{
		{stat: uptime, days: 30, on: wave(99.93, 0.06, 0.07)},
		{stat: chart.NewStat("Requests", 0), days: 7, on: wave(177_000, 26_000, 0.17), total: true},
		{stat: chart.NewStat("Errors", 0).Format(percent).Goal(chart.LessIsBetter), days: 7, on: wave(0.34, 0.12, 0.26)},
		{stat: chart.NewStat("Latency p95", 0).Format(chart.Duration().Text).Goal(chart.LessIsBetter), days: 7, on: latency},
		{stat: chart.NewStat("Signups", 0).Format(func(v float64) string { return fmt.Sprintf("%.0f", v) }), days: 7, on: wave(46, 14, 0.21), total: true},
	}
	m.now = chart.NewStat("p95", 0).Look(chart.StatInline).Format(chart.Duration().Text).Goal(chart.LessIsBetter)
	m.metrics = append(m.metrics, &metric{stat: m.now, days: 7, on: latency})

	stats := make([]*chart.Stat, 0, len(m.metrics))
	for _, o := range m.metrics {
		o.trend = chart.NewSparkline().FromLowest(true).Tone(style.Info)
		stats = append(stats, o.stat.Trend(o.trend).Period(fmt.Sprintf("%dd", o.days)))
	}
	uptime.Period("30 days")
	m.metrics[0].trend.Tone(style.Success)
	m.tiles = chart.NewStatGrid(stats[:len(stats)-1]...) // all but the one in the status bar
	return m
}

// show puts the numbers of the day in the stats. The command rolls their digits over.
func (m *model) show() tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(m.metrics))
	for _, o := range m.metrics {
		days := make([]float64, o.days)
		for i := range days {
			days[i] = o.on(m.day - o.days + i)
		}
		o.trend.SetValues(days...)
		against := fmt.Sprintf("vs %dd before", o.days)
		if o.stat == m.now {
			against = "" // to leave room for the keys
		}
		o.stat.Compare(o.over(m.day-o.days), against)
		cmds = append(cmds, o.stat.To(o.over(m.day)))
	}
	return tea.Batch(cmds...)
}

// move goes by days.
func (m *model) move(by int) func() tea.Cmd {
	return func() tea.Cmd {
		m.day = min(max(m.day+by, firstDay), lastDay)
		return m.show()
	}
}

func (m *model) nextFrame() tea.Cmd {
	m.frame = (m.frame + 1) % chart.StatFrame(len(chart.StatFrames())) //nolint:gosec // there are few
	for _, o := range m.metrics {
		o.stat.Frame(m.frame)
	}
	m.tiles.Gap(0, 0)
	if m.frame != chart.StatOutlined { // whose borders set them apart
		m.tiles.Gap(2, 1)
	}
	return nil
}

// Init shows the first day.
func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.show()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	tiles, _ := m.tiles.Update(msg)
	now, _ := m.now.Update(msg)
	return m, tea.Batch(cmd, tiles, now)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "stats"
	return v
}

func (m *model) layout() bloom.Child {
	day := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, m.day)
	return bloom.Column(
		bloom.Fixed(1, bloom.Row(
			bloom.Text(" api-gateway").Style(m.theme.Heading()),
			bloom.Text("up to "+day.Format("Jan 2")+" · "+m.frame.String()).Style(m.theme.Muted()),
		).Gap(2)),
		bloom.Fill(m.tiles),
		m.bar.Left(nav.Segment{Text: "api-gateway", Badge: true, Tone: style.Primary}, nav.Segment{Child: m.now}).
			Right(nav.Segment{Child: m.hints, MinWidth: 12}),
	).Keys(
		key.Do(m.keys.Before, m.move(-1)),
		key.Do(m.keys.After, m.move(1)),
		key.Do(m.keys.Frame, m.nextFrame),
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
