// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command barlist shows the busiest routes of a server, and who requests them.
//
// The counts go up while you watch, and the routes change places. While the pointer is over
// them they don't, so that a click opens the one that was aimed at. That shows the clients
// of the route on the right. Those that fail a lot are in red.
//
// Keys: up and down (or k and j) move, enter opens a route, and a shows all of them. v
// changes the look, s the order, p pauses the counts, and q quits. Tab goes from one list
// to the other.
package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/barlist"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Look, Order, Pause, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Look:  key.New("app.look", "look", "v"),
		Order: key.New("app.order", "order", "s"),
		Pause: key.New("app.pause", "pause", "p"),
		Quit:  key.New("app.quit", "quit", "q"),
		Exit:  key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

const (
	every  = time.Second // how often the counts go up
	top    = 8           // how many routes show at first
	narrow = 80          // below this, the lists are above each other
)

type tickMsg struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	routes, clients *barlist.Model
	bar             *help.Bar

	counts []barlist.Item
	opened string
	look   barlist.Look
	order  barlist.Order
	paused bool
	rand   *rand.Rand
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{
		theme: t, keys: defaultKeys(), counts: routes(),
		rand: rand.New(rand.NewPCG(4, 2)), //nolint:gosec // it's to be the same each time
	}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	m.routes = barlist.New(m.counts...).Top(top).SetID("routes").FocusFrom(&m.focus).
		OnActivate(func(e barlist.ActivateMsg) tea.Cmd { return m.open(e.Text) })
	m.clients = barlist.New().Look(barlist.Inside).Tone(style.Secondary).Max(100).Ranks(false).
		Format(func(v float64) string { return fmt.Sprintf("%.0f%%", v) }).
		SetID("clients").FocusFrom(&m.focus)
	m.bar = help.NewBar(m.ui)
	m.opened = m.counts[0].Text
	m.clients.Set(clientsOf(m.opened)...)
	m.focus.Set("routes")
	return m
}

// open shows the clients of a route.
func (m *model) open(route string) tea.Cmd {
	m.opened = route
	return m.clients.To(clientsOf(route)...)
}

// count adds the requests of the last moment.
func (m *model) count() tea.Cmd {
	for i := range m.counts {
		it := &m.counts[i]
		it.Value += float64(m.rand.IntN(int(it.Value/6) + 40))
	}
	return m.routes.To(m.counts...)
}

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	if _, ok := msg.(tickMsg); ok {
		cmd = tea.Batch(cmd, tick())
		if !m.paused {
			cmd = tea.Batch(cmd, m.count())
		}
	}
	return m, cmd
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "barlist"
	v.ReportFocus = true // the routes are sorted again once the pointer is gone
	return v
}

func (m *model) layout() bloom.Child {
	return bloom.Column(
		bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			routes := m.panel(m.routes, "Requests by route", m.look.String()+" · "+m.order.String())
			clients := m.panel(m.clients, "Clients of "+m.opened, "")
			if ctx.Width() < narrow {
				return bloom.Column(bloom.Grow(2, routes), bloom.Fill(clients))
			}
			return bloom.Row(bloom.Grow(3, routes), bloom.Grow(2, clients))
		})),
		bloom.Fixed(1, m.bar),
	).Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = (m.look + 1) % barlist.Look(len(barlist.Looks())) //nolint:gosec // there are few
			m.routes.Look(m.look)
			return nil
		}),
		key.Do(m.keys.Order, func() tea.Cmd {
			m.order = (m.order + 1) % (barlist.Unsorted + 1)
			m.routes.Order(m.order)
			return nil
		}),
		key.Do(m.keys.Pause, func() tea.Cmd { m.paused = !m.paused; return nil }),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Exit, func() tea.Cmd { return tea.Quit }),
	)
}

// panel puts a list in a box, with a title and what goes across from it.
func (m *model) panel(list *barlist.Model, title, info string) bloom.Child {
	state := style.Idle
	if list.Focused() {
		state = style.Focus
	}
	return bloom.Box(m.theme.Frame(style.Neutral, state), list).
		Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(m.theme.Heading()).Truncate()).
		Edge(bloom.Bottom, bloom.End, bloom.Text(info).Style(m.theme.Muted()))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
