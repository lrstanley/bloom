// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command timeline shows what happened in a repository with the timeline petal.
//
// Each event is a sentence of who did what, on a rail that carries on from day to
// day. An event with more to tell has an arrow, and enter or a click unfolds it.
// Point at a time to see all of it. The last row loads older events, which takes a
// moment.
//
// Keys: up and down move, enter and space unfold, o opens what an event is about,
// and / filters. t switches to the time of day, n has something new happen, v
// changes the look, d gives the events more space, and q quits.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/timeline"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys.
var (
	happen = key.Register(key.New("app.happen", "new event", "n"))
	look   = key.Register(key.New("app.look", "look", "v"))
	dense  = key.Register(key.New("app.density", "density", "d"))
	quit   = key.Register(key.New("app.quit", "quit", "q", "ctrl+c"))
)

// loaded has the events that were loaded.
type loaded struct{ events []timeline.Event }

type model struct {
	ui     *bloom.Root
	focus  bloom.Focus
	bar    *help.Bar
	feed   *timeline.Model
	looks  timeline.Look
	space  timeline.Density
	now    func() time.Time
	runs   int // the CI runs that n made
	opened string
}

// newModel returns the example. Loading events takes load, and now tells the time.
func newModel(load time.Duration, now func() time.Time) *model {
	m := &model{now: now}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{}),
	)
	m.bar = help.NewBar(m.ui)
	start := now()
	m.feed = timeline.New(recent(start, m.ui.Theme())...).
		Title("Activity").Info("acme/payments").Boxed(true).FocusFrom(&m.focus).
		Clock(now).Zone(start.Location()).
		More("load older").
		OnMore(func() tea.Cmd {
			return tea.Tick(load, func(time.Time) tea.Msg { return loaded{older(start)} })
		}).
		OnActivate(func(r timeline.Ref) tea.Cmd {
			m.opened = r.Event.Target
			return nil
		})
	m.focus.Set(m.feed.ID())
	return m
}

// recent returns the events of the last two days.
func recent(now time.Time, t *style.Theme) []timeline.Event {
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	return []timeline.Event{
		{Time: ago(2 * time.Minute), Actor: "ana", Action: "merged", Target: "#412", Note: "retry on 5xx", Tone: style.Primary, Child: changes(t)},
		{
			Time: ago(9 * time.Minute), Actor: "ci", Action: "failed on", Target: "main", Tone: style.Danger,
			Body: "TestRefund timed out after 30s\nretry 2 of 3 · runner-eu-4",
		},
		{
			Time: ago(time.Hour), Actor: "deploy", Action: "rolled back", Target: "api v1.13.1", Tone: style.Warning,
			Body: "error rate over 2% for five minutes",
		},
		{Time: ago(3 * time.Hour), Actor: "deploy", Action: "finished", Target: "api v1.14.0", Tone: style.Success},
		{Time: ago(26 * time.Hour), Actor: "ana", Action: "assigned", Target: "#409", Note: "to marek"},
		{
			Time: ago(27 * time.Hour), Actor: "marek", Action: "commented on", Target: "#405", Tone: style.Info,
			Body: "This holds the lock while it calls the provider, so one slow refund blocks the rest. Could we take a copy first?",
		},
	}
}

// changes is what #412 changed. An event can have any layout for its details.
func changes(t *style.Theme) bloom.Child {
	row := func(plus, minus, file string) bloom.Child {
		return bloom.Row(
			bloom.Fixed(4, bloom.Text(plus).Style(t.ToneText(style.Success))),
			bloom.Fixed(4, bloom.Text(minus).Style(t.ToneText(style.Danger))),
			bloom.Fill(bloom.Text(file).Style(t.Muted()).Truncate()),
		)
	}
	return bloom.Column(row("+42", "−7", "refunds/client.go"), row("+61", "−0", "refunds/client_test.go"))
}

// older returns the events before those.
func older(now time.Time) []timeline.Event {
	day := func(d int) time.Time { return now.AddDate(0, 0, -d) }
	return []timeline.Event{
		{Time: day(3), Actor: "priya", Action: "released", Target: "v1.13.0", Tone: style.Primary, Body: "Partial refunds, and webhooks that are sent again when they fail."},
		{Time: day(4), Actor: "ci", Action: "passed on", Target: "release-1.13", Tone: style.Success},
		{Time: day(12), Actor: "marek", Action: "opened", Target: "#405", Note: "queue refunds", Tone: style.Success},
		{Time: day(20), Actor: "priya", Action: "created", Target: "acme/payments"},
	}
}

// event has something new happen, at the top.
func (m *model) event() tea.Cmd {
	m.runs++
	m.feed.Prepend(timeline.Event{
		Key: fmt.Sprintf("run-%d", m.runs), Time: m.now(),
		Actor: "ci", Action: "started on", Target: "main", Note: fmt.Sprintf("run %d", 80+m.runs), Tone: style.Info,
	})
	return nil
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.ui.Init(), m.feed.Start())
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	if msg, ok := msg.(loaded); ok {
		m.feed.Append(msg.events...).More("")
	}
	more, _ := m.feed.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, more)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	status := bloom.Text("o or a click on what an event is about opens it").Style(t.Subtle())
	if m.opened != "" {
		status = bloom.Text("opened " + m.opened).Style(t.ToneText(style.Info))
	}
	return bloom.Box(t.Fill().Padding(0, 1), bloom.Column(
		bloom.Fill(m.feed),
		bloom.Fixed(1, bloom.Box(t.Fill().Padding(0, 2), status.Truncate())),
		bloom.Fixed(1, m.bar),
	)).Keys(
		key.Do(happen, m.event),
		key.Do(look, func() tea.Cmd {
			m.looks = (m.looks + 1) % (timeline.Brief + 1)
			m.feed.Look(m.looks)
			return nil
		}),
		key.Do(dense, func() tea.Cmd {
			m.space = timeline.Comfortable - m.space
			m.feed.Density(m.space)
			return nil
		}),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel(time.Second, time.Now)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
