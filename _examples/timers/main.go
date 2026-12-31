// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command timers is a tour of the timer petal. It shows:
//
//   - a stopwatch with laps
//   - a countdown between work and breaks, which starts the other one when it's
//     done. Its minutes are seconds here, so that it's over soon
//   - when some tokens expire. They change color as they get close to it
//
// Keys: tab moves between the stopwatch and the countdown. Space starts and pauses
// the one with focus, r resets it, and l takes a lap. Clicking on the borders does
// the same. a gives the countdown more time, v changes how it looks, n renews the
// tokens that expired, m changes how much moves, and q or ctrl+c quits.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/feedback/timer"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	More, Look, Renew, Motion, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		More:   key.New("app.more", "add time", "a"),
		Look:   key.New("app.look", "look", "v"),
		Renew:  key.New("app.renew", "renew", "n"),
		Motion: key.New("app.motion", "motion", "m"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

const (
	work = 25 * time.Second
	rest = 5 * time.Second
)

// token is something that expires.
type token struct {
	name     string
	lifetime time.Duration
	left     *timer.Timer
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys
	bar   *help.Bar

	watch, session *timer.Timer
	resting        bool
	look           timer.Look
	tokens         []token
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), look: timer.Digits}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))
	m.bar = help.NewBar(m.ui)

	m.watch = timer.NewStopwatch().Title("Stopwatch").Look(timer.Digits)
	m.session = timer.New(work).Title("Work").Look(m.look).OnDone(m.next)
	for _, tm := range []*timer.Timer{m.watch, m.session} {
		tm.Boxed(true).Controls(true).FocusFrom(&m.focus)
	}
	m.watch.Focus()

	for _, tk := range []struct {
		name           string
		lifetime, left time.Duration
	}{
		{"deploy", 15 * time.Minute, 728 * time.Second},
		{"registry", 2 * time.Minute, 66 * time.Second},
		{"staging", time.Minute, 17 * time.Second},
		{"preview", 30 * time.Second, 7 * time.Second},
	} {
		left := timer.NewExpiry(time.Now().Add(tk.left)).Lifetime(tk.lifetime).Bar(feedback.LineBar)
		m.tokens = append(m.tokens, token{tk.name, tk.lifetime, left})
	}
	return m
}

// next goes from work to a break, or back, once the time for it is up.
func (m *model) next() tea.Cmd {
	m.resting = !m.resting
	if m.resting {
		return m.session.Title("Break").Tone(style.Info).Set(rest).Start()
	}
	return m.session.Title("Work").Tone(style.Success).Set(work).Start()
}

func (m *model) nextLook() tea.Cmd {
	m.look = (m.look + 1) % (timer.Ring + 1)
	width := 0 // as large as fits
	if m.look == timer.Ring {
		width = 20
	}
	m.session.Look(m.look).Width(width)
	return nil
}

// renew gives the tokens that expired all of their time again.
func (m *model) renew() tea.Cmd {
	var cmds []tea.Cmd
	for _, tk := range m.tokens {
		if tk.left.State() == timer.Done {
			cmds = append(cmds, tk.left.Until(time.Now().Add(tk.lifetime)))
		}
	}
	return tea.Batch(cmds...)
}

func (m *model) nextMotion() tea.Cmd {
	anim.SetMotion((anim.Motion() + 1) % (anim.Off + 1))
	return nil
}

func (m *model) timers() []*timer.Timer {
	all := []*timer.Timer{m.watch, m.session}
	for _, tk := range m.tokens {
		all = append(all, tk.left)
	}
	return all
}

func (m *model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.ui.Init()}
	for _, tk := range m.tokens {
		cmds = append(cmds, tk.left.Start())
	}
	return tea.Batch(cmds...)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, tm := range m.timers() {
		cmd, _ := tm.Update(msg)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "timers"
	v.ReportFocus = true // timers move less often while the terminal is in the background
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	rows := make([]bloom.Child, len(m.tokens))
	for i, tk := range m.tokens {
		rows[i] = bloom.Fixed(1, bloom.Row(bloom.Fixed(10, bloom.Text(tk.name).Style(t.Muted())), bloom.Fill(tk.left)))
	}
	tokens := bloom.Box(t.Frame(style.Neutral, style.Idle).Padding(0, 1), bloom.Column(rows...)).
		Edge(bloom.Top, bloom.Start, bloom.Text(" Tokens expire in ").Style(t.Heading()))

	return bloom.Column(
		bloom.Fill(bloom.Row(
			bloom.Fill(m.watch),
			bloom.Fill(bloom.Column(m.session, tokens)),
		)),
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(fmt.Sprintf(" %s · motion: %s", m.look, anim.Motion())).Style(t.Muted())),
			bloom.Fill(m.bar),
		).Gap(2)),
	).Keys(
		key.Do(m.keys.More, func() tea.Cmd { return m.session.Add(10 * time.Second) }),
		key.Do(m.keys.Look, m.nextLook),
		key.Do(m.keys.Renew, m.renew),
		key.Do(m.keys.Motion, m.nextMotion),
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
