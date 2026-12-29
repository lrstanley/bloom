// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command badges is a tour of the feedback petal's small labels, on a page of
// services:
//
//   - Badges at the top count what's new, up to 99+. Others show each service's
//     version and checks.
//   - A dot shows how each service is doing. It pulses for those that are live.
//   - Tags are the filters that are on. Removing one lists more services.
//   - Avatars show who is on call, with a dot for whether they're around.
//     Their tooltips have their names.
//
// Keys: tab moves between the filters, and backspace (or a click on the ×)
// removes one. f puts the filters back, v changes how the labels are drawn, l
// takes the services off the air and back, and q quits.
package main

import (
	"fmt"
	"os"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's own bindings. The filters have theirs.
type keys struct {
	Filters, Variant, Live, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Filters: key.New("app.filters", "reset filters", "f"),
		Variant: key.New("app.variant", "variant", "v"),
		Live:    key.New("app.live", "live", "l"),
		Quit:    key.New("app.quit", "quit", "q", "ctrl+c").WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

// service is a row of the page.
type service struct {
	dot     *feedback.Dot
	live    bool // whether it's serving while the services are on the air
	version string
	checks  string
	tone    style.Tone // of the checks
	owner   string
	tags    []string // what the filters look for
}

func newService(name, state string, tone style.Tone, version, checks string, checked style.Tone, owner string, tags ...string) *service {
	return &service{
		dot:  feedback.NewDot(name).Note(state).Tone(tone),
		live: tone == style.Success, version: version, checks: checks, tone: checked, owner: owner, tags: tags,
	}
}

// onCall is who is on call, and whether they're around.
var onCall = []struct {
	name     string
	presence feedback.Presence
}{
	{"Lena Sommer", feedback.Online},
	{"Mika Kaur", feedback.Away},
	{"Jo Ray", feedback.Busy},
	{"deploy-bot", feedback.Offline},
}

// variants are the ones that v goes through.
var variants = []style.Variant{style.Soft, style.Outline, style.Solid}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	keys  keys
	bar   *help.Bar

	services []*service
	filters  []*feedback.Tag
	variant  int // in variants
	live     bool
}

func newModel() *model {
	m := &model{
		keys: defaultKeys(),
		services: []*service{
			newService("api", "live", style.Success, "v2.14.0", "passing", style.Success, "Lena Sommer", "backend", "p1"),
			newService("worker", "degraded", style.Warning, "v2.13.2", "2 flaky", style.Warning, "Mika Kaur", "backend", "p1", "needs-review"),
			newService("db", "down", style.Danger, "v16.4", "failing", style.Danger, "Jo Ray", "backend", "p1", "needs-review"),
			newService("cron", "idle", style.Neutral, "v1.0.8", "skipped", style.Neutral, "deploy-bot", "backend"),
			newService("web", "live", style.Success, "v4.2.1", "passing", style.Success, "Lena Sommer", "frontend", "p1"),
			newService("docs", "live", style.Success, "v0.9.0", "passing", style.Success, "Mika Kaur", "frontend"),
		},
	}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintCatppuccinMocha, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{}),
	)
	m.bar = help.NewBar(m.ui)
	m.resetFilters()
	return m
}

// resetFilters turns every filter on again.
func (m *model) resetFilters() tea.Cmd {
	m.filters = nil
	for _, text := range []string{"backend", "p1", "needs-review"} {
		t := feedback.NewTag(text).Variant(variants[m.variant]).FocusFrom(&m.focus)
		m.filters = append(m.filters, t.OnRemove(func() tea.Cmd { return m.remove(t) }))
	}
	return m.filters[0].Focus()
}

// remove turns off the filter t. The one that takes its place gets the focus.
func (m *model) remove(t *feedback.Tag) tea.Cmd {
	i := slices.Index(m.filters, t)
	m.filters = slices.Delete(m.filters, i, i+1)
	if len(m.filters) == 0 {
		t.Blur()
		return nil
	}
	return m.filters[min(i, len(m.filters)-1)].Focus()
}

// nextVariant draws the labels in the next variant.
func (m *model) nextVariant() tea.Cmd {
	m.variant = (m.variant + 1) % len(variants)
	for _, t := range m.filters {
		t.Variant(variants[m.variant])
	}
	return nil
}

// setLive makes the dots of the services that are serving pulse, or stops them.
func (m *model) setLive(on bool) tea.Cmd {
	m.live = on
	var cmds []tea.Cmd
	for _, s := range m.services {
		cmds = append(cmds, s.dot.SetLive(on && s.live))
	}
	return tea.Batch(cmds...)
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.setLive(true)) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, s := range m.services {
		cmd, _ := s.dot.Update(msg)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(m.keys.Filters, m.resetFilters),
		key.Do(m.keys.Variant, m.nextVariant),
		key.Do(m.keys.Live, func() tea.Cmd { return m.setLive(!m.live) }),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

// shown reports whether s has every tag that the filters look for.
func (m *model) shown(s *service) bool {
	return !slices.ContainsFunc(m.filters, func(t *feedback.Tag) bool { return !slices.Contains(s.tags, t.Text()) })
}

func (m *model) layout() bloom.Child {
	th, v := m.ui.Theme(), variants[m.variant]
	muted := func(s string) bloom.Child { return bloom.Text(s).Style(th.Muted()) }
	count := func(name string, n int, t style.Tone) bloom.Child {
		return bloom.Row(bloom.Text(name), feedback.NewCount(n).Tone(t).Variant(v)).Gap(1)
	}

	people := []bloom.Child{muted("On call")}
	for _, p := range onCall {
		people = append(people, feedback.NewAvatar(p.name).Presence(p.presence).Variant(v))
	}
	filters := []bloom.Child{muted("Filters")}
	for _, t := range m.filters {
		filters = append(filters, t)
	}
	if len(m.filters) == 0 {
		filters = append(filters, muted("none"))
	}

	var rows []bloom.Child
	for _, s := range m.services {
		if !m.shown(s) {
			continue
		}
		rows = append(rows, bloom.Fixed(1, bloom.Row(
			bloom.Fill(s.dot),
			bloom.Fixed(9, feedback.NewBadge(s.version).Variant(v)),
			bloom.Fixed(9, feedback.NewBadge(s.checks).Tone(s.tone).Variant(v)),
			bloom.Fixed(4, feedback.NewAvatar(s.owner).Variant(v)),
		).Gap(2)))
	}

	return bloom.Box(th.Fill().Padding(1, 2), bloom.Column(
		bloom.Auto(bloom.Wrap(
			count("Inbox", 3, style.Primary), count("Alerts", 128, style.Danger), count("Drafts", 12, style.Neutral),
			bloom.Row(people...).Gap(2),
		).Gap(3, 1)),
		bloom.Auto(bloom.Wrap(filters...).Gap(1, 1)),
		bloom.Fill(bloom.Box(th.Frame(style.Neutral, style.Idle).Padding(0, 1), bloom.Column(rows...))),
		bloom.Fixed(1, m.bar),
	).Gap(1)).Keys(m.handlers()...)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
