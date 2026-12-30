// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command multiselect is a tour of the dropdown petal's multi-select, a field for
// several of a list of options. It has four fields of a form for a deploy, one for
// each way to show what's picked:
//
//   - The services are chips, which fold into a badge once they don't all fit. No
//     more than six can be picked.
//   - The reviewers leave the menu as they're picked, and go back when they're
//     taken away. The field grows to show them all.
//   - The regions are numbered, because the deploy goes to them in the order that
//     they're picked.
//   - The people to tell are a list with commas. There are only a few, so the menu
//     has no search.
//
// The line at the bottom shows what changed last and the keys that work now, listed
// by the help petal.
//
// Keys: enter, space or down opens a menu, as does the first letter of an option,
// which goes to the search. In the menu, space or enter picks an option or takes it
// away, shift with up or down picks a range, and ctrl+a picks all, then none. Esc
// closes it. On a closed field, backspace removes the last pick. In the field of the
// reviewers, left and right select a chip to remove. Tab moves the focus, and ctrl+c
// quits. A click on an option picks it, and one on a chip's mark
// removes it.
package main

import (
	"cmp"
	"fmt"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// quit is a priority binding on a chord, which works while typing.
var quit = key.Register(key.New("app.quit", "quit", "ctrl+c").WithPriority())

var services = []dropdown.Option[string]{
	{Value: "api", Detail: "12 pods", Group: "Core"},
	{Value: "web", Detail: "8 pods", Group: "Core"},
	{Value: "worker", Detail: "20 pods", Group: "Core"},
	{Value: "cron", Detail: "1 pod", Group: "Core"},
	{Value: "search", Detail: "6 pods", Group: "Data"},
	{Value: "cache", Detail: "3 pods", Group: "Data"},
	{Value: "ledger", Group: "Data", Disabled: true, Why: "frozen"},
	{Value: "billing", Detail: "4 pods", Group: "Edge"},
	{Value: "webhooks", Detail: "2 pods", Group: "Edge"},
}

var regions = []dropdown.Option[string]{
	{Value: "eu-west-1", Label: "Dublin", Detail: "eu-west-1"},
	{Value: "eu-central-1", Label: "Frankfurt", Detail: "eu-central-1"},
	{Value: "us-east-1", Label: "Virginia", Detail: "us-east-1"},
	{Value: "ap-south-1", Label: "Mumbai", Detail: "ap-south-1"},
	{Value: "sa-east-1", Label: "São Paulo", Detail: "sa-east-1"},
}

var reviewers = []dropdown.Option[string]{
	{Value: "Ana", Detail: "platform"},
	{Value: "Bruno", Detail: "platform"},
	{Value: "Chidi", Detail: "security"},
	{Value: "Elena", Detail: "security"},
	{Value: "Hiro", Detail: "web"},
	{Value: "Mei", Detail: "web"},
	{Value: "Sofia", Detail: "data"},
}

var people = []dropdown.Option[string]{
	{Value: "Ana"}, {Value: "Raj"}, {Value: "Li"}, {Value: "Sofia"},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme

	fields []*dropdown.MultiSelect[string]
	bar    *help.Bar
	last   string
}

func newModel() *model {
	t := theme.New(tint.TintCatppuccinMocha, colorprofile.TrueColor)
	m := &model{theme: t, last: "pick some services"}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	m.fields = []*dropdown.MultiSelect[string]{
		m.newField("services", "Services", services).Max(6).SetValue([]string{"api", "web"}),
		m.newField("reviewers", "Reviewers", reviewers).HidePicked(true),
		m.newField("order", "Rollout order", regions).Ordered(true),
		m.newField("notify", "Notify", people).Display(dropdown.List).Searchable(false).
			SetValue([]string{"Ana", "Li"}),
	}
	m.bar = help.NewBar(m.ui)
	m.fields[0].Focus()
	return m
}

// newField returns a field with ID id for some of opts.
func (m *model) newField(id bloom.ID, label string, opts []dropdown.Option[string]) *dropdown.MultiSelect[string] {
	return dropdown.NewMultiSelect(opts...).SetID(id).Label(label).FocusFrom(&m.focus).StylesFunc(fieldStyles).
		OnChange(func(msg dropdown.MultiChangeMsg[string]) tea.Cmd {
			m.last = fmt.Sprintf("%s: %s", id, cmp.Or(strings.Join(msg.Value, ", "), "none"))
			return nil
		})
}

// fieldStyles returns the styles of a boxed field, whose menu has a check mark
// before the options picked and a dot before the others.
func fieldStyles(sc style.Scope) dropdown.MultiSelectStyles {
	st := dropdown.MultiSelectStylesFor(sc, dropdown.Boxed)
	rows := &st.List.Rows
	rows.Check, rows.Partial, rows.Uncheck = "✓", "–", "·"
	return st
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	// The fields need every message, to notice the focus leaving, and to get text
	// pasted in the terminal.
	for _, f := range m.fields {
		cmd, _ := f.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "multiselect"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	panel := t.On(style.Surface)
	rows := []bloom.Child{bloom.Text("New deploy").Style(panel.ToneText(style.Primary).Bold(true))}
	for i, s := range []string{
		"chips · six at most · the rest fold into a badge",
		"picks leave the menu · the field grows",
		"numbered · in the order picked",
		"a list with commas · no search",
	} {
		rows = append(rows, bloom.Text(s).Style(panel.Subtle().Italic(true)), bloom.Auto(m.fields[i]))
	}
	form := bloom.Box(panel.Fill().Padding(1, 3), bloom.Column(rows...)).Theme(panel)
	footer := bloom.Row(
		bloom.Auto(bloom.Text(" "+m.last+" ·").Style(t.Muted().Italic(true)).Truncate()).Min(12),
		bloom.Fill(m.bar),
	).Gap(1)
	return bloom.Box(t.Fill(), bloom.Column(
		bloom.Fill(bloom.Centered(bloom.Row(bloom.Fixed(56, form)))),
		bloom.Fixed(1, footer),
	)).Keys(key.Do(quit, func() tea.Cmd { return tea.Quit }))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
