// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command alerts shows the messages of a service's page with the alert petal.
//
// A banner across the top holds for the whole page. The callouts under it are
// each about one thing, and have buttons to do something about it. Retrying the
// deploy shows a spinner on its button, and then another callout takes the
// place of the first. The line at the bottom says what happened last.
//
// Alerts unfold and fold in the page, and what's under them moves along.
//
// Keys: the buttons show their own. Tab and shift+tab move between them, and x
// dismisses the alert with the focus, as its × does. v changes the look of the
// callouts, d gives them more space, b brings every alert back, and q quits.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback/alert"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys. Retry, rotate and log are on the alerts' buttons.
var (
	look   = key.Register(key.New("app.look", "look", "v"))
	dense  = key.Register(key.New("app.density", "density", "d"))
	back   = key.Register(key.New("app.back", "bring back", "b"))
	quit   = key.Register(key.New("app.quit", "quit", "q", "ctrl+c"))
	retry  = key.Register(key.New("deploy.retry", "retry", "r"))
	rotate = key.Register(key.New("token.rotate", "rotate", "t"))
	log    = key.Register(key.New("build.log", "view log", "l"))
)

// deployed reports that the deploy went through.
type deployed struct{}

type model struct {
	ui     *bloom.Root
	focus  bloom.Focus
	bar    *help.Bar
	look   alert.Look
	space  alert.Density
	deploy time.Duration // how long a deploy takes

	banner, failed, done, token, note, last *alert.Alert
}

func newModel(deploy time.Duration) *model {
	m := &model{deploy: deploy}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus),
	)
	m.bar = help.NewBar(m.ui)

	m.banner = alert.New("Maintenance tonight 02:00–02:30 UTC").Text("writes are paused").
		Look(alert.Banner).Dismissible(true)
	m.failed = alert.New("Deploy failed").Tone(style.Danger).
		Text("Image pull backoff on web-api-7d9f. Check the registry.").
		Action("Retry", retry, m.retry)
	m.done = alert.New("Deployed web-api").Tone(style.Success).
		Text("v2.14.0 is on all 3 replicas.").
		Dismissible(true).Hidden(true)
	m.token = alert.New("Token expires in 2 days").Tone(style.Warning).
		Text("Rotate it before CI starts failing.").
		Dismissible(true)
	m.token.
		Action("Rotate now", rotate, func() tea.Cmd {
			m.last.Title("Rotated the token").Text("just now")
			return m.token.Hide()
		}).
		Action("Remind me later", key.Binding{}, m.token.Hide)
	m.note = alert.New("Heads up").
		Text("Replicas are replaced one at a time, so a deploy takes about a minute for each.")
	m.last = alert.New("Built v2.14.0").Tone(style.Success).Look(alert.Line).Text("12:04").
		Action("view log", log, func() tea.Cmd {
			m.last.Text("nothing in the log")
			return nil
		})

	for _, a := range []*alert.Alert{m.banner, m.failed, m.done, m.token, m.note, m.last} {
		a.FocusFrom(&m.focus)
	}
	return m
}

// retry deploys again, which takes a moment and then works.
func (m *model) retry() tea.Cmd {
	return tea.Batch(
		m.failed.Buttons()[0].SetLoading(true),
		tea.Tick(m.deploy, func(time.Time) tea.Msg { return deployed{} }),
	)
}

// nextLook changes the look of the callouts. The banner and the last line have
// looks of their own.
func (m *model) nextLook() tea.Cmd {
	m.look = (m.look + 1) % alert.Banner
	return m.restyle()
}

// nextDensity gives the callouts more space, or less.
func (m *model) nextDensity() tea.Cmd {
	m.space = alert.Comfortable - m.space
	return m.restyle()
}

func (m *model) restyle() tea.Cmd {
	for _, a := range []*alert.Alert{m.failed, m.done, m.token, m.note} {
		a.Look(m.look).Density(m.space)
	}
	return nil
}

// restore puts the page back as it was at first.
func (m *model) restore() tea.Cmd {
	return tea.Batch(m.banner.Show(), m.failed.Show(), m.done.Hide(), m.token.Show())
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	if _, ok := msg.(deployed); ok {
		m.last.Title("Deployed v2.14.0").Text("just now")
		cmds = append(cmds, m.failed.Buttons()[0].SetLoading(false), m.failed.Hide(), m.done.Show())
	}
	cmd, _ := m.failed.Update(msg) // for the spinner
	return m, tea.Batch(append(cmds, cmd)...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	page := bloom.Column(
		bloom.Row(
			bloom.Text("web-api").Style(t.Heading()),
			bloom.Text("eu-central-1 · 3 replicas").Style(t.Muted()),
		).Gap(2),
		m.failed.Slot(),
		m.done.Slot(),
		m.token.Slot(),
		m.note.Slot(),
	).Gap(1)
	return bloom.Box(t.Fill(), bloom.Column(
		m.banner,
		bloom.Fill(bloom.Box(t.Fill().Padding(1, 2), page)),
		bloom.Box(t.Fill().Padding(0, 2, 1), m.last),
		bloom.Fixed(1, m.bar),
	)).Keys(
		key.Do(look, m.nextLook),
		key.Do(dense, m.nextDensity),
		key.Do(back, m.restore),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel(time.Second)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
