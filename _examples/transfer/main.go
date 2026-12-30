// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command transfer is a tour of the transfer list petal, which moves items from
// what's available to what's chosen. It has two, on two tabs of an editor's
// settings:
//
//   - The formatters run in the order they're chosen in, so the chosen ones can be
//     moved up and down. One of them is required, and stays chosen.
//   - The languages keep the order of the source on both sides, under its
//     headings.
//
// In a narrow terminal, the two lists go one above the other. The line at the
// bottom shows the keys that work now, listed by the help petal.
//
// Keys: space marks an item, and right and left move the marked items across, or
// the item under the cursor if none are marked. shift+right and shift+left move
// all that the filter shows, and / opens the filter. alt+up and alt+down reorder
// the chosen items. Tab goes to the other list, and then to the tabs. Ctrl+c quits.
// With the mouse, click items and the arrows between the lists, double-click an
// item to move it across, or drag a chosen one to another place.
package main

import (
	"fmt"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/control/transfer"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// quit is a priority binding on a chord, which works while typing.
var quit = key.Register(key.New("app.quit", "quit", "ctrl+c").WithPriority())

var formatters = list.Items{
	{Title: "trim-space", Detail: "every file", Disabled: true, Reason: "required"},
	{Title: "gofumpt", Detail: "Go"},
	{Title: "goimports", Detail: "Go"},
	{Title: "golines", Detail: "Go"},
	{Title: "prettier", Detail: "web"},
	{Title: "biome", Detail: "web", Badge: "new", Tone: style.Success},
	{Title: "stylua", Detail: "Lua"},
	{Title: "ruff", Detail: "Python"},
	{Title: "sqruff", Detail: "SQL"},
	{Title: "isort", Detail: "Python"},
	{Title: "rustfmt", Detail: "Rust"},
	{Title: "shfmt", Detail: "shell"},
	{Title: "taplo", Detail: "TOML"},
	{Title: "yamlfmt", Detail: "YAML"},
}

var languages = list.Items{
	list.Heading("Systems"),
	{Title: "C"},
	{Title: "Go"},
	{Title: "Rust"},
	{Title: "Zig"},
	list.Heading("Scripting"),
	{Title: "Bash"},
	{Title: "Lua"},
	{Title: "Perl"},
	{Title: "Ruby"},
	list.Heading("Web"),
	{Title: "CSS"},
	{Title: "HTML"},
	{Title: "TypeScript"},
	{Title: "Vue"},
	list.Heading("Data"),
	{Title: "JSON"},
	{Title: "SQL"},
	{Title: "TOML"},
	{Title: "YAML"},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme

	tabs  *nav.Tabs[string]
	pages []*transfer.Model
	bar   *help.Bar
	last  string
}

func newModel() *model {
	t := theme.New(tint.TintCatppuccinMocha, colorprofile.TrueColor)
	m := &model{theme: t}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	m.pages = []*transfer.Model{
		m.newPage("formatters", formatters).StylesFunc(checkboxes("■", "▣", "□")).Titles("Available", "Runs in this order").
			SetValue([]string{"trim-space", "goimports", "gofumpt"}),
		m.newPage("languages", languages).StylesFunc(checkboxes("☑", "⊟", "☐")).Titles("Off", "On").SourceOrder(true).
			SetValue([]string{"Go", "Bash"}),
	}
	m.tabs = nav.NewTabs(nav.Tab[string]{Value: "Formatters"}, nav.Tab[string]{Value: "Languages"}).
		SetID("tabs").FocusFrom(&m.focus)
	m.bar = help.NewBar(m.ui)
	m.pages[0].Focus()
	return m
}

func (m *model) newPage(id bloom.ID, src list.Source) *transfer.Model {
	return transfer.New(src).SetID(id).FocusFrom(&m.focus).
		OnChange(func(msg transfer.ChangeMsg) tea.Cmd {
			m.last = fmt.Sprintf("%s: %s", id, strings.Join(msg.Value, ", "))
			return nil
		})
}

// checkboxes returns the default styles of a transfer list, with on before the
// marked items and off before the others. Partial is for trees, but the column is
// as wide as the widest of the three.
func checkboxes(on, partial, off string) func(style.Scope) transfer.Styles {
	return func(sc style.Scope) transfer.Styles {
		st := transfer.DefaultStyles(sc)
		rows := &st.List.Rows
		rows.Check, rows.Partial, rows.Uncheck = on, partial, off
		return st
	}
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	// A transfer list needs every message, to get text pasted into its filters.
	for _, p := range m.pages {
		cmd, _ := p.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "transfer"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	return bloom.Box(t.Fill().Padding(1, 2, 0), bloom.Column(
		bloom.Auto(m.tabs),
		bloom.Fill(m.pages[m.tabs.Index()]),
		bloom.Fixed(1, bloom.Text(m.last).Style(t.Muted().Italic(true)).Truncate()),
		bloom.Fixed(1, m.bar),
	)).Keys(key.Do(quit, func() tea.Cmd { return tea.Quit }))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
