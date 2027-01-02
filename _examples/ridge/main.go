// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command ridge shows how values are spread, with one ridge for each moment or each month.
//
// "Latency" is how long the requests to a service take, on a log scale. Each second a new
// ridge comes in at the front, and the others flow back. What's slower than the limit is
// highlighted, so the spikes of an overloaded database show. "Climate" is how warm the days of
// each month are in a city.
//
// Point at a ridge to bring it forward and read its values, or go to one with the arrow keys.
//
// Keys: v changes the look, c the colors, m the marker, and t tilts the view. p pauses the
// latencies. In the climate, n goes to the next city, and o puts the warmest months at the
// front. r has the ridges rise again, and q or ctrl+c quits.
package main

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/chart/ridge"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Look, Color, Marker, Tilt, Pause, City, Order, Rise, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Look:   key.New("app.look", "look", "v"),
		Color:  key.New("app.color", "colors", "c"),
		Marker: key.New("app.marker", "marker", "m"),
		Tilt:   key.New("app.tilt", "tilt", "t"),
		Pause:  key.New("app.pause", "pause", "p"),
		City:   key.New("app.city", "city", "n"),
		Order:  key.New("app.order", "order", "o"),
		Rise:   key.New("app.rise", "rise", "r"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// The things to look at.
const (
	sceneLatency = "latency"
	sceneClimate = "climate"
)

// every is how often there are new latencies.
const every = time.Second

type tickMsg struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	scene *control.Choice[string]
	bar   *help.Bar

	latencies        *latencies
	latency, climate *ridge.Model
	paused           bool
	city             int
	warmest          bool // the warmest month is at the front

	look     ridge.Look
	coloring map[string]ridge.Coloring
	marker   chart.Marker
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{
		theme: t, keys: defaultKeys(), latencies: newLatencies(),
		coloring: map[string]ridge.Coloring{sceneLatency: ridge.ByDepth, sceneClimate: ridge.ByValue},
	}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	var past []ridge.Ridge
	for range window {
		past = append(past, m.latencies.next())
	}
	m.latency = ridge.New(past...).SetID(sceneLatency).FocusFrom(&m.focus).
		Axis(m.latencies.now.Scale()).Keep(window).Pace(every).Perspective(true).
		Highlight(limit, math.Inf(1), style.Warning).
		Format(func(v float64) string { return fmt.Sprintf("%.0f requests", v) })
	months, _, axis := cities[0].months()
	m.climate = ridge.New(months...).SetID(sceneClimate).FocusFrom(&m.focus).
		Axis(axis).Color(ridge.ByValue).Overlap(3.5).
		Format(func(v float64) string { return fmt.Sprintf("%.0f hours", v) })

	m.scene = control.NewChoice(
		control.Option[string]{Value: sceneLatency, Label: "Latency"},
		control.Option[string]{Value: sceneClimate, Label: "Climate"},
	).Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(control.ChoiceMsg[string]) tea.Cmd { return m.current().Rise() })
	m.bar = help.NewBar(m.ui)
	m.focus.Set(sceneLatency)
	return m
}

func (m *model) name() string { name, _ := m.scene.Value(); return name }

// current returns the chart on screen.
func (m *model) current() *ridge.Model {
	if m.name() == sceneClimate {
		return m.climate
	}
	return m.latency
}

// months returns the ridges of the city, in the order that they're to have.
func (m *model) months() []ridge.Ridge {
	ridges, means, _ := cities[m.city].months()
	if m.warmest {
		slices.SortFunc(ridges, func(a, b ridge.Ridge) int { return cmp.Compare(means[a.Label], means[b.Label]) })
	}
	return ridges
}

// about says what's on screen, and how it's drawn.
func (m *model) about() string {
	what := cities[m.city].name
	if m.name() == sceneLatency {
		what = "slower than " + milliseconds(limit)
		if m.paused {
			what = "paused"
		}
	}
	look := m.look.String()
	if m.look != ridge.Solid {
		look += " in " + m.marker.String()
	}
	return fmt.Sprintf("%s · %s by %s", what, look, m.coloring[m.name()])
}

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick(), m.latency.Rise()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	cmd, _ := m.scene.Update(msg)
	cmds = append(cmds, cmd)
	if _, ok := msg.(tickMsg); ok {
		cmds = append(cmds, tick())
		if !m.paused {
			cmds = append(cmds, m.latency.Push(m.latencies.next()))
		}
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "ridge"
	return v
}

func (m *model) layout() bloom.Child {
	t, name := m.theme, m.name()
	latency := func() bool { return name == sceneLatency }
	climate := func() bool { return name == sceneClimate }

	return bloom.Box(t.Fill().Padding(0, 1), bloom.Column(
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(m.scene), bloom.Fill(nil), bloom.Auto(bloom.Text(m.about()).Style(t.Muted())),
		).Gap(2)),
		bloom.Fixed(1, nil),
		bloom.Fill(m.current()),
		bloom.Fixed(1, nil),
		bloom.Fixed(1, m.bar),
	)).ID("app").Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = (m.look + 1) % ridge.Look(len(ridge.Looks())) //nolint:gosec // there are few
			m.latency.Look(m.look)
			m.climate.Look(m.look)
			return nil
		}),
		key.Do(m.keys.Color, func() tea.Cmd {
			m.coloring[name] = (m.coloring[name] + 1) % ridge.Coloring(len(ridge.Colorings())) //nolint:gosec // there are few
			m.current().Color(m.coloring[name])
			return nil
		}),
		key.Do(m.keys.Marker, func() tea.Cmd {
			m.marker = (m.marker + 1) % chart.Marker(len(chart.Markers())) //nolint:gosec // there are few
			m.latency.Marker(m.marker)
			m.climate.Marker(m.marker)
			return nil
		}),
		key.Do(m.keys.Tilt, func() tea.Cmd { return m.current().TiltTo(!m.current().InPerspective()) }),
		key.Do(m.keys.Pause, func() tea.Cmd { m.paused = !m.paused; return nil }).When(latency),
		key.Do(m.keys.City, func() tea.Cmd {
			m.city = (m.city + 1) % len(cities)
			return m.climate.To(m.months()...)
		}).When(climate),
		key.Do(m.keys.Order, func() tea.Cmd { m.warmest = !m.warmest; return m.climate.To(m.months()...) }).When(climate),
		key.Do(m.keys.Rise, func() tea.Cmd { return m.current().Rise() }),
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
