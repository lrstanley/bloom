// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command paginator is a tour of the paginator petal, with 288 deploys in a table
// that shows one page of them at a time.
//
//   - Below the table is how many rows a page has, which ones it shows, and the
//     pages. Another size keeps the first row in sight.
//   - A click on a "…" opens a field for the number of the page to go to.
//   - Above the table, what's new in the program is a carousel, with a dot for
//     each note.
//
// Keys: p and n turn the pages of the table, and g goes to one by its number. Tab
// moves the focus from the table to the size, the pages and the dots, where the
// arrows turn the pages. V switches between the numbers and the compact look, and
// q or ctrl+c quits.
package main

import (
	"fmt"
	"os"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Look, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Look: key.New("app.look", "look", "v"),
		Quit: key.New("app.quit", "quit", "q", "ctrl+c").WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

// deploy is a row of the table.
type deploy struct {
	id                      int
	service, owner, version string
	ok                      bool
}

func deploys(n int) []deploy {
	services := []string{"api-gateway", "auth-service", "billing-worker", "search-index", "web"}
	owners := []string{"mara", "joel", "priya", "tomas"}
	out := make([]deploy, n)
	for i := range out {
		id := n - i // the newest first
		out[i] = deploy{
			id: id, service: services[id*7%len(services)], owner: owners[id*3%len(owners)],
			version: fmt.Sprintf("v2.%d.%d", id/12, id%12), ok: id%9 != 0,
		}
	}
	return out
}

// notes are the pages of the carousel.
var notes = [...]struct{ title, text string }{
	{"Every deploy is kept", "Turn the pages below to go back to the first."},
	{"Deploys have owners", "The one who started it hears how it went."},
	{"Failed deploys stay", "Their logs are kept for 30 days."},
	{"Quieter alerts", "Only the first failure in a row sends one."},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	deploys []deploy
	table   *table.Model[deploy]
	pages   *nav.Paginator
	news    *nav.Paginator
	compact bool

	bar *help.Bar
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), deploys: deploys(288)}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	rows := collection.DefaultKeyMap()
	rows.Activate.Disabled = true // there's nothing to open
	m.table = table.New(
		table.NewColumn("#", func(d deploy) string { return strconv.Itoa(d.id) }).Align(lipgloss.Right).Width(4),
		table.NewColumn("SERVICE", func(d deploy) string { return d.service }).Grow(1),
		table.NewColumn("VERSION", func(d deploy) string { return d.version }).Width(9),
		table.NewColumn("OWNER", func(d deploy) string { return d.owner }).Width(7),
		table.NewColumn("RESULT", result).Width(9).Tone(func(d deploy) style.Tone {
			if d.ok {
				return style.Success
			}
			return style.Danger
		}),
	).Key(func(d deploy) string { return strconv.Itoa(d.id) }).RowKeyMap(rows).Filterable(false).
		FocusFrom(&m.focus).Boxed(true).Title("Deploys")

	m.pages = nav.NewPaginator(len(m.deploys)).SetSize(10).Sizes(10, 25, 50).Range(nav.PageRange).
		FocusFrom(&m.focus).OnChange(func(nav.PageMsg) tea.Cmd { m.show(); return nil })
	// Its keys work only with focus, so that p and n are for the table.
	m.news = nav.NewPaginator(len(notes)).Look(nav.PaginatorDots).Tone(style.Info).FocusFrom(&m.focus).
		KeyMap(nav.DefaultPaginatorKeyMap().FocusedOnly())

	m.show()
	m.table.Focus()
	m.bar = help.NewBar(m.ui)
	return m
}

// show puts the deploys of the current page in the table.
func (m *model) show() {
	from, to := m.pages.Bounds()
	m.table.SetRows(m.deploys[from:to])
	m.table.SetCursor(strconv.Itoa(m.deploys[from].id))
}

func result(d deploy) string {
	if d.ok {
		return "✓ live"
	}
	return "✗ failed"
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	pages, _ := m.pages.Update(msg, m.ui.Frame())
	rows, _ := m.table.Update(msg, m.ui.Frame())
	return m, tea.Batch(append(cmds, pages, rows)...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	note := notes[m.news.Index()]
	news := bloom.Box(m.theme.Frame(style.Neutral, style.Idle).Padding(0, 2), bloom.Row(
		bloom.Fill(bloom.Column(
			bloom.Text(note.title).Style(m.theme.Heading()),
			bloom.Text(note.text).Style(m.theme.Muted()),
		)),
		m.news,
	).Gap(2).Align(bloom.Center))

	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2, 0), bloom.Column(
			news,
			bloom.Fill(m.table),
			m.pages,
		))),
		bloom.Fixed(1, bloom.Row(bloom.Fixed(1, nil), m.bar)),
	).Gap(1).Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			m.compact = !m.compact
			look := nav.PaginatorNumbers
			if m.compact {
				look = nav.PaginatorCompact
			}
			m.pages.Look(look)
			return nil
		}),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
