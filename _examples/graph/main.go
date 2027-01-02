// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command graph shows the jobs of a pipeline as it runs, and the services of a site that call
// each other.
//
// "Pipeline" goes one way, from what's first to what waits for it. Select a job to see its
// edges, and trace it to light up all that it holds up. The tests and the builds can be folded.
// "Services" has no direction, so the nodes find their places by themselves. Drag one, and its
// neighbors follow.
//
// Keys: v changes the look, f which way the pipeline goes, and r runs it again. tab goes to the
// scenes. q or ctrl+c quits.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/graph"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Look, Flow, Run, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Look: key.New("app.look", "look", "v"),
		Flow: key.New("app.flow", "flow", "f"),
		Run:  key.New("app.run", "run again", "r"),
		Quit: key.New("app.quit", "quit", "q"),
		Exit: key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// The things to look at.
const (
	scenePipeline = "pipeline"
	sceneServices = "services"
)

const second = 70 * time.Millisecond // of the pipeline

type tickMsg struct{ run int }

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	scene *control.Choice[string]
	jobs  *graph.Model
	mesh  *graph.Model
	calls []graph.Edge
	bar   *help.Bar

	flow graph.Flow
	look graph.Look
	run  int // how often it ran
	at   int // seconds into that
	said string
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), run: 1}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	opened := func(e graph.ActivateMsg) tea.Cmd { m.said = "opened " + e.Text; return nil }
	moved := func(graph.MoveMsg) tea.Cmd { m.said = ""; return nil }
	m.jobs = graph.New(nil, wiring()).SetID("jobs").FocusFrom(&m.focus).SetFolded(tests, true).SetFolded(builds, true).
		Legend(true).OnMove(moved).OnActivate(opened)
	nodes, calls := mesh()
	m.calls = calls
	m.mesh = graph.New(nodes, calls).SetID("mesh").FocusFrom(&m.focus).Flow(graph.Free).Look(graph.Compact).
		Legend(true).OnMove(moved).OnActivate(opened)

	m.scene = control.NewChoice(
		control.Option[string]{Value: scenePipeline, Label: "Pipeline"},
		control.Option[string]{Value: sceneServices, Label: "Services"},
	).Look(control.Segments).FocusFrom(&m.focus).Select(0).OnChange(func(c control.ChoiceMsg[string]) tea.Cmd {
		m.said = ""
		if c.Value == sceneServices {
			return m.mesh.Settle()
		}
		return nil
	})
	m.bar = help.NewBar(m.ui)
	m.step()
	m.focus.Set("jobs")
	return m
}

// step shows the jobs as they are now, and reports whether they're done.
func (m *model) step() bool {
	nodes, groups, over := pipeline(m.at, m.run%2 == 1)
	m.jobs.SetGroups(groups...).SetNodes(nodes...)
	return over
}

func (m *model) tick() tea.Cmd {
	run := m.run
	return tea.Tick(second, func(time.Time) tea.Msg { return tickMsg{run} })
}

func (m *model) again() tea.Cmd {
	m.run++
	m.at, m.said = 0, ""
	m.step()
	return m.tick()
}

func (m *model) chosen() string { scene, _ := m.scene.Value(); return scene }

// shown returns the graph that's on screen.
func (m *model) shown() *graph.Model {
	if m.chosen() == sceneServices {
		return m.mesh
	}
	return m.jobs
}

// about says what's selected.
func (m *model) about() string {
	n, ok := m.shown().Cursor()
	switch {
	case m.said != "":
		return m.said
	case !ok && m.chosen() == scenePipeline:
		return fmt.Sprintf("Run %d · %ds", m.run, m.at)
	case !ok:
		return "Drag a service"
	case m.chosen() == sceneServices:
		to, from := counts(m.calls, n.Text)
		return fmt.Sprintf("%s · called by %d · calls %d", n.Text, to, from)
	}
	return n.Text + " · " + n.Status.String()
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.tick()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	cmd, _ := m.scene.Update(msg)
	cmds = append(cmds, cmd)
	if t, ok := msg.(tickMsg); ok && t.run == m.run {
		m.at++
		if !m.step() {
			cmds = append(cmds, m.tick())
		}
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "graph"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	return bloom.Box(t.Fill().Padding(0, 1), bloom.Column(
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(m.scene), bloom.Fill(nil), bloom.Auto(bloom.Text(m.about()).Style(t.Muted())),
		).Gap(2)),
		bloom.Fixed(1, nil),
		bloom.Fill(m.shown()),
		bloom.Fixed(1, nil),
		bloom.Fixed(1, m.bar),
	)).ID("app").Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = next(graph.Looks(), m.look)
			m.jobs.Look(m.look)
			return nil
		}).When(func() bool { return m.chosen() == scenePipeline }),
		key.Do(m.keys.Flow, func() tea.Cmd {
			m.flow = next([]graph.Flow{graph.Right, graph.Down}, m.flow)
			m.jobs.Flow(m.flow)
			return nil
		}).When(func() bool { return m.chosen() == scenePipeline }),
		key.Do(m.keys.Run, m.again).When(func() bool { return m.chosen() == scenePipeline }),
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
