// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command table-log shows a table as a live log: the requests to a service,
// added as they come in.
//
//   - The table stays at the newest request while that is in sight. Scrolled
//     up, the requests being read stay where they are.
//   - A button then says how many requests are new, and goes to the newest.
//   - Only the latest requests are kept. The oldest are dropped as others are
//     added, which doesn't move the ones in sight.
//   - A filter shows the new requests that match it. Sorting by a column pauses
//     the following, because new requests can then land on any row.
//
// To follow lines of text rather than rows, see the logs example.
//
// Keys: up/down or j/k move, pgup/pgdown move a page, home/end go to the
// oldest or the newest; G goes to the newest; / filters; left/right pick a
// column and s sorts by it; p pauses the requests; q quits.
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

const (
	// kept is how many requests the log keeps. It starts with as many, so each
	// new one drops the oldest.
	kept = 5000
	// every is how often requests are added.
	every = 200 * time.Millisecond
)

// keys are the app's bindings.
type keys struct {
	Newest, Pause, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Newest: key.New("app.newest", "newest", "G"),
		Pause:  key.New("app.pause", "pause", "p"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

type tickMsg struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	traffic traffic
	log     []*request
	table   *table.Model[*request]
	newest  *control.Button // says how many requests are new, and goes to them
	line    *nav.StatusBar
	bar     *help.Bar
	paused  bool
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys()}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))
	m.table = table.New(
		table.NewColumn("TIME", func(r *request) string { return r.at.Format("15:04:05.000") }),
		table.NewColumn("STATUS", func(r *request) string { return strconv.Itoa(r.status) }).Sortable().Tone(statusTone),
		table.NewColumn("METHOD", func(r *request) string { return r.method }).Sortable().Collapse(1),
		table.NewColumn("PATH", func(r *request) string { return r.path }).Sortable().Grow(1),
		table.NewColumn("TOOK", func(r *request) string { return r.took.String() }).Align(lipgloss.Right).
			Sort(func(a, b *request) int { return int(a.took - b.took) }).Tone(tookTone),
	).
		// Following needs a key that stays with each request, because its
		// index changes as older ones are dropped.
		Key(func(r *request) string { return strconv.Itoa(r.id) }).
		Follow(table.FollowEnd).
		// The wheel scrolls away from the newest right away, without moving the
		// cursor up to the first row first.
		Free(true).
		Boxed(true).Title("requests").
		FocusFrom(&m.focus)
	m.table.Focus()
	m.newest = control.NewButton("").Tone(style.Primary).Variant(style.Solid).OnPress(m.table.Newest)
	m.line = nav.NewStatusBar()
	m.bar = help.NewBar(m.ui)
	m.add(kept)
	return m
}

// add adds the next n requests to the log, and drops the oldest ones past
// those it keeps.
func (m *model) add(n int) {
	for range n {
		m.log = append(m.log, m.traffic.next())
	}
	m.log = m.log[max(len(m.log)-kept, 0):]
	m.table.SetRows(m.log)
}

func statusTone(r *request) style.Tone {
	switch {
	case r.status >= 500:
		return style.Danger
	case r.status >= 400:
		return style.Warning
	}
	return style.Success
}

func tookTone(r *request) style.Tone {
	if r.took >= time.Second {
		return style.Warning
	}
	return style.Neutral
}

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	tcmd, _ := m.table.Update(msg, m.ui.Frame()) // for text pasted into the filter
	cmds := []tea.Cmd{cmd, tcmd}
	if _, ok := msg.(tickMsg); ok {
		if !m.paused {
			m.add(m.traffic.burst())
		}
		cmds = append(cmds, tick())
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "table-log"
	return v
}

func (m *model) layout() bloom.Child {
	return bloom.Box(m.theme.Fill(), bloom.Column(
		bloom.Fill(bloom.LayoutFunc(m.requests)),
		bloom.Fixed(1, m.status()),
		bloom.Fixed(1, m.bar),
	)).ID("app").Keys(
		key.Do(m.keys.Newest, m.table.Newest),
		key.Do(m.keys.Pause, func() tea.Cmd { m.paused = !m.paused; return nil }),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Exit, func() tea.Cmd { return tea.Quit }),
	)
}

// requests lays out the table. While there are new requests out of sight,
// the button that goes to them is on its bottom border.
func (m *model) requests(bloom.Context) bloom.Child {
	n := m.table.Added()
	if n == 0 {
		return m.table
	}
	m.newest.Label(fmt.Sprintf("%d new ↓", n))
	return bloom.Overlay(m.table, bloom.Layer(m.newest).Anchor(bloom.Center, bloom.End))
}

// status says what the table is doing, and how many requests it shows.
func (m *model) status() *nav.StatusBar {
	state := nav.Segment{Text: "scrolled up"}
	switch c, _ := m.table.Sorted(); {
	case m.paused:
		state = nav.Segment{Text: "paused", Tone: style.Warning, Badge: true}
	case m.table.Following():
		state = nav.Segment{Text: "following", Tone: style.Success, Badge: true}
	case c >= 0:
		state = nav.Segment{Text: "sorted"}
	}
	shown, total := m.table.Matched()
	return m.line.Left(state).Right(nav.Segment{Text: fmt.Sprintf("%d of %d requests", shown, total)})
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
