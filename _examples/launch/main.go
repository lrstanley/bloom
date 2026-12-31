// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command launch demonstrates the motion effects, in a deploy console that
// puts each to use. Cards shimmer as placeholders until their data arrives.
// Their numbers then roll over like an odometer as they change. Deploying
// needs the service's name typed in as confirmation, and a wrong name shakes
// the input. A tour spotlights each card in turn, and decodes its explanation
// into place. A successful deploy bursts confetti from the button and
// glitches a LIVE badge into the header.
//
// The styles are made from a bloom/style theme in styles.go. The keys are
// bloom/key bindings. The app's are in keys.go, on the outermost node, and
// each component's are in its own file. The form's input captures text, so
// typing goes to it.
//
// Keys: tab and shift+tab move focus, typing edits the input, enter deploys,
// ctrl+t starts the tour, enter and the arrows step it, esc ends it, ctrl+p
// pauses the numbers, ctrl+r starts over, ctrl+c quits.
package main

import (
	"fmt"
	"image"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/overlay/tour"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// Node IDs. cardID.Sub(i) is the card for statistic i.
const (
	cardID       bloom.ID = "card"
	inputConfirm bloom.ID = "confirm"
)

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys

	stats stats
	form  form
	tour  *tour.Tour
	text  anim.Value // what the tour says, as it decodes
	bar   *help.Bar  // the key hints, made from the bindings

	focus bloom.Focus
}

func newModel() *model {
	// Effects that play once run from 0 to 1 at a steady pace. They start at
	// 1, where they have finished, so nothing plays yet.
	effect := func(d time.Duration) anim.Value {
		return anim.NewValue(1, anim.Duration(d), anim.Ease(anim.Linear))
	}
	m := &model{st: newStyles(theme.New(tint.TintAyuMirage, colorprofile.TrueColor)), keys: defaultKeys()}
	m.ui = bloom.New(bloom.WithTheme(m.st.theme), bloom.WithFocus(&m.focus))
	m.stats = stats{
		st:      m.st,
		keys:    defaultStatsKeys(),
		shimmer: anim.NewLoop(shimmerPeriod),
		every:   time.Second,
		roll:    effect(700 * time.Millisecond),
	}
	for i, c := range cards {
		m.stats.vals[i], m.stats.prev[i] = c.start, c.start
	}
	m.form = form{
		st:    m.st,
		keys:  defaultFormKeys(),
		focus: &m.focus,
		shake: effect(450 * time.Millisecond),
		burst: effect(1800 * time.Millisecond),
		badge: effect(700 * time.Millisecond),
	}
	m.form.in, m.form.button = m.form.newConfirm(), m.form.newButton()
	m.text = effect(800 * time.Millisecond)
	m.tour = newTour(&m.text).Focus(&m.focus)
	m.bar = help.NewBar(m.ui).Annotate(m.annotate)
	m.focus.Set(inputConfirm)
	return m
}

// annotate keeps the bar to the console's own keys. It leaves out the keys
// that move and press the focus, because people expect those. It labels the
// input's submit key "deploy", and gives it the same weight as the tour,
// pausing and starting over. A narrow bar keeps those four the longest.
func (m *model) annotate(h *help.Hint) {
	switch h.ID {
	case "input.submit":
		h.Label, h.Weight = "deploy", 1
	case m.ui.FocusKeys().Next.ID, m.ui.FocusKeys().Press.ID:
		h.Secondary = true
	}
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.ui.Init(), m.stats.load())
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	switch msg := msg.(type) {
	case loadedMsg, statsMsg:
		cmds = append(cmds, m.stats.Update(msg))
	default:
		// Text pasted from the terminal arrives in its own message. It goes
		// to the input while the input has focus.
		icmd, _ := m.form.in.Update(msg, m.ui.Frame())
		cmds = append(cmds, icmd)
	}
	cmds = append(cmds, anim.Update(msg,
		&m.stats.shimmer, &m.stats.roll,
		&m.form.shake, &m.form.burst, &m.form.badge,
		&m.text,
	))
	toured, _ := m.tour.Update(msg, m.ui.Frame())
	cmds = append(cmds, toured)
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

// handlers returns the app's bindings, for the outermost node.
func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Tour, m.tour.Start),
	}
}

// layout places the header, the cards, the form and the key hints, with the
// tour over them.
func (m *model) layout() bloom.Child {
	header := bloom.Row(
		bloom.Text("◆ deploy").Style(m.st.heading),
		bloom.Text("· production").Style(m.st.label),
		bloom.Space(),
		m.form.badgeNode(),
	).Gap(1)

	paused := ""
	if m.stats.paused {
		paused = " (paused)"
	}
	state := fmt.Sprintf("updates: %d%s · tour: %d", m.stats.updates, paused, m.tour.Index()+1)

	base := bloom.Child(bloom.Column(
		header,
		bloom.Fixed(1, nil),
		&m.stats,
		bloom.Fixed(1, nil),
		&m.form,
		bloom.Space(),
		bloom.Row(bloom.Fill(m.bar), bloom.Text(state).Style(m.st.status)).Gap(2),
	))

	// Confetti bursts from the middle of the button, over everything.
	if m.form.deployed && m.form.burst.Animating() {
		if r, ok := m.ui.Frame().Rect(m.form.button.ID()); ok {
			center := image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
			burst := fx.Burst{At: center, Count: 90, Seed: m.form.bursts}
			base = bloom.Transition(m.form.burst.Float(), base, burst)
		}
	}
	return bloom.Overlay(m.tour.Attach(base)).Keys(m.handlers()...)
}

func main() {
	if _, err := tea.NewProgram(newModel(), tea.WithFPS(60)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
