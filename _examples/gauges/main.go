// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command gauges is a tour of the gauge petal, as a monitor of a made-up
// machine. It shows:
//
//   - disks, as meters with labels, colored by how full they are
//   - what the memory is used for, as one bar with a legend
//   - the cores of the CPU, as meters that stand side by side
//   - the load, the temperature and the battery, as arcs. The battery is in
//     the danger tone when it's nearly empty, rather than when it's full
//
// The machine is measured twice a second, and each gauge springs to its new
// value. The pointer over a part of the memory, or over a core, shows more in
// a tooltip.
//
// b changes what the meters are drawn with: blocks, thin lines, or segments. c
// colors them by thresholds, or with a gradient from cool to hot. l puts the
// legend of the memory in a list. m steps the motion down from full to reduced
// to off, where the gauges jump.
//
// Keys: b changes the bars, c the colors, l the legend, m the motion, and q or
// ctrl+c quits.
package main

import (
	"fmt"
	"math"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/feedback/gauge"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Bars, Colors, Legend, Motion, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Bars:   key.New("app.bars", "bars", "b"),
		Colors: key.New("app.colors", "colors", "c"),
		Legend: key.New("app.legend", "legend", "l"),
		Motion: key.New("app.motion", "motion", "m"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// every is how often the machine is measured.
const every = 500 * time.Millisecond

type tickMsg struct{}

const (
	cores  = 12
	memory = 32e9 // bytes
)

// bars are what the meters can be drawn with.
var bars = []struct {
	name string
	bar  feedback.Bar
}{
	{"blocks", feedback.BlockBar},
	{"lines", feedback.LineBar},
	{"segments", feedback.SegmentBar},
}

type model struct {
	ui    *bloom.Root
	theme *style.Theme
	keys  keys

	disks, cores        *gauge.Meters
	memory              *gauge.Split
	load, temp, battery *gauge.Arc

	ticks    int
	bars     int // in bars
	gradient bool
	list     bool
	motion   anim.MotionLevel
	bar      *help.Bar
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys()}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	m.disks = gauge.NewMeters().Format(gauge.AmountOf(feedback.Bytes))
	m.cores = gauge.NewMeters().Vertical(true).Values(false)
	m.memory = gauge.NewSplit().Total(memory).Rest("free").Format(gauge.Amount(feedback.Bytes))
	m.load = gauge.NewArc("load").Tone(style.Primary, style.Secondary)
	m.temp = gauge.NewArc("temp").Sweep(270).Max(100).Thresholds(0.7, 0.85).
		Format(func(v, _ float64) string { return fmt.Sprintf("%.0f°C", v) })
	m.battery = gauge.NewArc("battery").Thresholds(0.3, 0.15)
	m.color()
	m.bar = help.NewBar(m.ui)
	return m
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.measure(), tick()) }

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

// wave returns a made-up measurement between from and to, which rises and falls
// at its own pace.
func (m *model) wave(from, to, pace float64) float64 {
	return from + (to-from)*(0.5+0.5*math.Sin(float64(m.ticks)*pace+from*40))
}

// measure measures the machine, and moves the gauges.
func (m *model) measure() tea.Cmd {
	now := make([]gauge.Meter, cores)
	sum := 0.0
	for i := range now {
		v := m.wave(0.03*float64(i), 0.55+0.04*float64(i), 0.21+0.013*float64(i))
		now[i] = gauge.Meter{Label: fmt.Sprintf("%02d", i), Value: v}
		sum += v
	}
	filling := math.Min(float64(m.ticks)*0.004, 0.2)
	return tea.Batch(
		m.cores.To(now...),
		m.disks.To(
			gauge.Meter{Label: "/", Value: 212e9, Max: 512e9},
			gauge.Meter{Label: "/home", Value: (0.62 + filling) * 2e12, Max: 2e12},
			gauge.Meter{Label: "/var/lib/docker", Value: (0.79 + filling) * 256e9, Max: 256e9},
		),
		m.memory.To(
			gauge.Part{Label: "apps", Value: m.wave(9e9, 14e9, 0.17)},
			gauge.Part{Label: "cached", Value: m.wave(5e9, 8e9, 0.11)},
			gauge.Part{Label: "buffers", Value: 0.4e9},
			gauge.Part{Label: "shared", Value: m.wave(1e9, 2e9, 0.07)},
		),
		m.load.To(sum/cores),
		m.temp.To(m.wave(52, 93, 0.13)),
		m.battery.To(math.Max(0.36-float64(m.ticks)*0.006, 0.04)),
	)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	if _, ok := msg.(tickMsg); ok {
		m.ticks++
		return m, tea.Batch(cmd, m.measure(), tick())
	}
	// Pass everything else to the gauges, for the frames of their springs.
	for _, g := range []interface {
		Update(msg tea.Msg) (tea.Cmd, bool)
	}{m.disks, m.cores, m.memory, m.load, m.temp, m.battery} {
		gcmd, _ := g.Update(msg)
		cmd = tea.Batch(cmd, gcmd)
	}
	return m, cmd
}

// color gives the meters their bars, and their colors.
func (m *model) color() {
	for _, g := range []*gauge.Meters{m.disks, m.cores} {
		g.Bar(bars[m.bars].bar).Tone(style.Success, style.Warning, style.Danger)
		if m.gradient {
			g.Thresholds(0, 0)
		} else {
			g.Thresholds(0.7, 0.9)
		}
	}
}

func (m *model) cycleBars() tea.Cmd {
	m.bars = (m.bars + 1) % len(bars)
	m.color()
	return nil
}

func (m *model) toggleColors() tea.Cmd {
	m.gradient = !m.gradient
	m.color()
	return nil
}

func (m *model) toggleLegend() tea.Cmd {
	m.list = !m.list
	m.memory.Legend(gauge.LegendWrap)
	if m.list {
		m.memory.Legend(gauge.LegendList)
	}
	return nil
}

// cycleMotion steps the program's motion down from full to reduced to off,
// then back to full.
func (m *model) cycleMotion() tea.Cmd {
	m.motion = (m.motion + 1) % (anim.Off + 1)
	anim.SetMotion(m.motion)
	return nil
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	sc := m.theme.Scope
	pane := func(title string, c bloom.Child) bloom.Child {
		return bloom.Box(sc.Frame(style.Neutral, style.Idle).Padding(0, 1), c).
			Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(sc.Heading()))
	}
	arc := func(a *gauge.Arc) bloom.Child { return bloom.Fill(bloom.Centered(a.Width(18))) }
	colors := "thresholds"
	if m.gradient {
		colors = "gradient"
	}
	return bloom.Column(
		bloom.Auto(pane("Disks", m.disks)),
		bloom.Auto(pane("Memory", m.memory)),
		bloom.Fill(bloom.Row(
			bloom.Auto(pane("Cores", m.cores)),
			bloom.Fill(pane("Machine", bloom.Row(arc(m.load), arc(m.temp), arc(m.battery)).Gap(1))),
		)),
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(fmt.Sprintf(" %s · %s · motion: %s ·", bars[m.bars].name, colors, m.motion)).Style(sc.Muted())),
			bloom.Fill(m.bar),
		).Gap(1)),
	).Keys(
		key.Do(m.keys.Bars, m.cycleBars),
		key.Do(m.keys.Colors, m.toggleColors),
		key.Do(m.keys.Legend, m.toggleLegend),
		key.Do(m.keys.Motion, m.cycleMotion),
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
