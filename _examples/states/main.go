// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command states is a tour of the blank petal, which shows what goes where
// there's nothing to show. Each pane of a build server's page has nothing in it,
// for a different reason:
//
//   - There are no pipelines yet, so it offers to make the first one.
//   - Two filters hide every branch, so it offers to clear them.
//   - The runs couldn't be loaded. It can try again, which shows a spinner, and
//     has the whole error for who wants to read it.
//   - Secrets are for admins only, and it can explain which rule says so.
//   - The artifacts need a connection, and it says what works without one.
//   - The reviews are empty because all of them are done, so that one has art
//     and a tone of its own.
//
// A pane that's too small for the art leaves it out, and one that's smaller still
// shows one row. Resize the window to see it.
//
// Keys: the buttons show their own, and tab moves between them. v switches to the
// compact look, b empties the panes again, and q quits.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback/blank"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys. The last four are on the slates' buttons.
var (
	look      = key.Register(key.New("app.look", "look", "v"))
	back      = key.Register(key.New("app.back", "empty again", "b"))
	quit      = key.Register(key.New("app.quit", "quit", "q", "ctrl+c"))
	create    = key.Register(key.New("pipeline.new", "new pipeline", "n"))
	unfilter  = key.Register(key.New("branches.clear", "clear filters", "x"))
	retry     = key.Register(key.New("runs.retry", "retry", "r"))
	reconnect = key.Register(key.New("artifacts.reconnect", "reconnect", "c"))
)

const timeout = `GET https://ci.internal/api/runs?limit=50
context deadline exceeded (Client.Timeout exceeded while awaiting headers)
attempt 3 of 3, request 7f3c91ab`

// pane is a part of the page, which shows its slate until it has rows.
type pane struct {
	name  string
	slate *blank.Slate
	rows  []string
	full  bool
}

// loaded reports that what a pane waited for has arrived.
type loaded struct{ pane *pane }

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	bar   *help.Bar
	look  blank.Look
	wait  time.Duration // how long loading takes
	panes []*pane
}

func newModel(wait time.Duration) *model {
	m := &model{wait: wait}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus),
	)
	m.bar = help.NewBar(m.ui)

	pipelines := m.pane("pipelines", blank.New(blank.Empty, "No pipelines yet").
		Text("Pipelines run your builds and deploys on every push."),
		"build-and-test")
	pipelines.slate.Action("New pipeline", create, pipelines.fill)

	branches := m.pane("branches", blank.New(blank.NoResults, `Nothing matches "stag"`).
		Text("2 filters hide 4 branches."),
		"master", "release/2.x", "feat/runners", "fix/cache-keys")
	branches.slate.Action("Clear filters", unfilter, branches.fill)

	runs := m.pane("runs", blank.New(blank.Failed, "Couldn't load runs").
		Text("/runs timed out (10s).").Details(timeout),
		"#418 passed", "#417 passed", "#416 failed")
	runs.slate.Action("Retry", retry, func() tea.Cmd { return m.load(runs) })

	m.pane("secrets", blank.New(blank.Denied, "Admins only").
		Text("Your role is viewer. Ask an owner for access.").
		Details("Secrets need secrets:read, which the viewer role doesn't have. mara and joel own this project."))

	artifacts := m.pane("artifacts", blank.New(blank.Offline, "You're offline").
		Text("38 runs are cached. Changes will sync later."),
		"web-api.tar.gz", "coverage.html")
	artifacts.slate.Action("Reconnect", reconnect, func() tea.Cmd { return m.load(artifacts) })

	m.pane("reviews", blank.New(blank.Empty, "All caught up").
		Text("You reviewed 6 changes today.").
		Tone(style.Success).Glyph("✓").Art("╭───╮\n│ ✓ │\n╰───╯"))
	return m
}

// pane adds a pane that shows slate until it's filled with rows.
func (m *model) pane(name string, slate *blank.Slate, rows ...string) *pane {
	p := &pane{name: name, slate: slate.FocusFrom(&m.focus), rows: rows}
	m.panes = append(m.panes, p)
	return p
}

// fill shows the pane's rows in place of its slate.
func (p *pane) fill() tea.Cmd { p.full = true; return nil }

// load fills p after a moment, with a spinner on its button until then.
func (m *model) load(p *pane) tea.Cmd {
	return tea.Batch(
		p.slate.Buttons()[0].SetLoading(true),
		tea.Tick(m.wait, func(time.Time) tea.Msg { return loaded{p} }),
	)
}

func (m *model) nextLook() tea.Cmd {
	m.look = blank.Compact - m.look
	for _, p := range m.panes {
		p.slate.Look(m.look)
	}
	return nil
}

func (m *model) empty() tea.Cmd {
	for _, p := range m.panes {
		p.full = false
		p.slate.SetOpen(false)
	}
	return nil
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	if msg, ok := msg.(loaded); ok {
		cmds = append(cmds, msg.pane.slate.Buttons()[0].SetLoading(false), msg.pane.fill())
	}
	for _, p := range m.panes {
		cmd, _ := p.slate.Update(msg) // for the spinners
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	row := func(panes []*pane) bloom.Child {
		boxes := make([]bloom.Child, len(panes))
		for i, p := range panes {
			boxes[i] = bloom.Fill(p.box(t))
		}
		return bloom.Fill(bloom.Row(boxes...).Gap(1))
	}
	return bloom.Box(t.Fill(), bloom.Column(
		row(m.panes[:3]),
		row(m.panes[3:]),
		bloom.Fixed(1, m.bar),
	)).Keys(
		key.Do(look, m.nextLook),
		key.Do(back, m.empty),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	)
}

// box returns the pane with its name on the line around it.
func (p *pane) box(t *style.Theme) bloom.Child {
	var body bloom.Child = p.slate
	if p.full {
		body = bloom.Text(strings.Join(p.rows, "\n")).Style(t.Text())
	}
	return bloom.Box(t.Frame(style.Neutral, style.Idle).Padding(0, 1), body).
		Edge(bloom.Top, bloom.Start, bloom.Text(" "+p.name+" ").Style(t.Muted()))
}

func main() {
	if _, err := tea.NewProgram(newModel(time.Second)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
