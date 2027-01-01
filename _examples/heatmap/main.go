// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command heatmap is a tour of the heatmap petal, with three things to look at.
//
//   - A year of commits, as a calendar. Enter or a click on a day opens it: what was
//     committed then is under the calendar.
//   - The requests of a few services in each of the last minutes. A new column comes in
//     while you watch, and the others move along.
//   - How much the metrics of a service go up and down together, as cells that fill the
//     room, with a color for each way.
//
// Keys: the arrows (or h, j, k and l) move, and pgup and pgdown go by a month. v changes
// the look and c how values turn into colors. p pauses the services, and q quits. Tab
// goes to the tabs at the top.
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
	"bloomfx.dev/petals/chart/heatmap"
	"bloomfx.dev/petals/content/timeline"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Look, Scale, Pause, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Look:  key.New("app.look", "look", "v"),
		Scale: key.New("app.scale", "scale", "c"),
		Pause: key.New("app.pause", "pause", "p"),
		Quit:  key.New("app.quit", "quit", "q"),
		Exit:  key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// The things to look at.
const (
	sceneCommits  = "commits"
	sceneServices = "services"
	sceneMetrics  = "metrics"
)

// every is how often there's a new column of the services.
const every = 700 * time.Millisecond

type tickMsg struct{}

const continuous = "continuous"

// scale is a way to turn values into colors, with its name.
type scale struct {
	name string
	of   heatmap.Scale
}

var scales = map[string][]scale{
	sceneCommits: {
		{"quantiles", heatmap.Quantiles(5)}, {"breaks", heatmap.Breaks(1, 4, 8, 16)}, {continuous, heatmap.Continuous()},
	},
	sceneServices: {
		{continuous, heatmap.Continuous().Range(0, most)}, {"even", heatmap.Even(5).Range(0, most)},
	},
	sceneMetrics: {{continuous, heatmap.Continuous().Range(-1, 1)}, {"even", heatmap.Even(7).Range(-1, 1)}},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	scene *control.Choice[string]
	maps  map[string]*heatmap.Model
	day   *timeline.Model
	bar   *help.Bar

	services *services
	paused   bool
	look     heatmap.Look
	scale    map[string]int // the one of each scene
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), services: newServices(), scale: map[string]int{}}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	commits, total := year()
	m.maps = map[string]*heatmap.Model{
		sceneCommits: heatmap.New(commits).Format(contributions).Caption(contributions(total) + " in the last year").
			Ramp(func(sc style.Scope) chart.Ramp { return chart.Sequential(sc, style.Success) }).
			OnActivate(func(e heatmap.ActivateMsg) tea.Cmd { m.open(e.Cell); return nil }),
		sceneServices: heatmap.New(m.services.matrix()).Caption("by minute").
			Format(func(v float64) string { return fmt.Sprintf("%.0f req/s", v) }).Ramp(chart.Heat),
		sceneMetrics: heatmap.New(metrics()).CellSize(0, 0).
			Format(func(v float64) string { return fmt.Sprintf("%+.2f", v) }).Tip(m.relation).
			Ramp(func(sc style.Scope) chart.Ramp { return chart.Diverging(sc, style.Danger, style.Info) }),
	}
	for name, h := range m.maps {
		h.SetID(bloom.ID(name)).FocusFrom(&m.focus).Scale(scales[name][0].of)
	}
	m.day = timeline.New().FocusFrom(&m.focus).ExactTimes(true).Zone(time.UTC).
		Clock(func() time.Time { return today.In(time.UTC) })
	today, _ := m.maps[sceneCommits].Cursor()
	m.open(today)

	m.scene = control.NewChoice(
		control.Option[string]{Value: sceneCommits, Label: "Commits"},
		control.Option[string]{Value: sceneServices, Label: "Services"},
		control.Option[string]{Value: sceneMetrics, Label: "Metrics"},
	).Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(e control.ChoiceMsg[string]) tea.Cmd { m.restyle(e.Value); return nil })
	m.bar = help.NewBar(m.ui)
	m.focus.Set(sceneCommits)
	return m
}

func contributions(v float64) string {
	if v == 1 {
		return "1 contribution"
	}
	return fmt.Sprintf("%.0f contributions", v)
}

// open shows what was committed on the day of c.
func (m *model) open(c heatmap.Cell) {
	m.day.SetEvents(commitsOn(c)...).Empty("Nothing on "+c.Label, "")
}

// relation is the box beside a pair of metrics.
func (m *model) relation(c heatmap.Cell) bloom.Child {
	says := "don't depend on each other"
	switch {
	case c.Row == c.Column:
		return nil
	case c.Value > 0.5:
		says = "go up together"
	case c.Value < -0.5:
		says = "one goes up as the other goes down"
	}
	sc := m.theme.On(style.Overlay)
	return bloom.Column(bloom.Text(c.Label).Style(sc.Heading()), bloom.Text(says).Style(sc.Muted()))
}

// current returns the name of the scene on screen.
func (m *model) current() string { name, _ := m.scene.Value(); return name }

// restyle gives the look and the scale to the heatmap called name.
func (m *model) restyle(name string) {
	m.maps[name].Look(m.look).Scale(scales[name][m.scale[name]].of)
}

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, update := range []func(tea.Msg) (tea.Cmd, bool){
		m.scene.Update,
		func(msg tea.Msg) (tea.Cmd, bool) { return m.day.Update(msg, m.ui.Frame()) },
	} {
		cmd, _ := update(msg)
		cmds = append(cmds, cmd)
	}
	if _, ok := msg.(tickMsg); ok {
		cmds = append(cmds, tick())
		if !m.paused {
			m.services.measure()
			m.maps[sceneServices].SetData(m.services.matrix())
		}
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "heatmap"
	return v
}

func (m *model) layout() bloom.Child {
	t, name := m.theme, m.current()
	about := fmt.Sprintf("%s · %s", m.look, scales[name][m.scale[name]].name)
	rows := []bloom.Child{
		bloom.Fixed(1, bloom.Row(bloom.Auto(m.scene), bloom.Fill(nil), bloom.Auto(bloom.Text(about).Style(t.Muted()))).Gap(2)),
		bloom.Fixed(1, nil),
	}
	if name == sceneCommits {
		rows = append(rows, bloom.Auto(m.maps[name]), bloom.Fixed(1, nil), bloom.Fill(m.day))
	} else {
		rows = append(rows, bloom.Fill(m.maps[name]))
	}
	rows = append(rows, bloom.Fixed(1, m.bar))

	return bloom.Box(t.Fill().Padding(0, 1), bloom.Column(rows...)).ID("app").Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = (m.look + 1) % heatmap.Look(len(heatmap.Looks())) //nolint:gosec // there are few
			m.restyle(name)
			return nil
		}),
		key.Do(m.keys.Scale, func() tea.Cmd {
			m.scale[name] = (m.scale[name] + 1) % len(scales[name])
			m.restyle(name)
			return nil
		}),
		key.Do(m.keys.Pause, func() tea.Cmd { m.paused = !m.paused; return nil }).
			When(func() bool { return name == sceneServices }),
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
