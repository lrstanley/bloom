// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command tags is a tour of the dropdown petal's tags, a field for several values
// that shows each as a tag. It has two fields of a pull request form:
//
//   - The topics are free text, with a menu that suggests the ones in use. They
//     can't have a space in them, so one that does is drawn as invalid.
//   - The reviewers are strict, so only the people in the menu can be added, and
//     no more than five of them. The field starts with four.
//
// The line at the bottom shows what changed last and the keys that work now,
// listed by the help petal.
//
// Keys: enter or a comma makes a tag of what's typed, and down and up move through
// the suggestions. With nothing typed, backspace edits the last tag, and left and
// right select one, for enter to edit and delete to remove. Tab moves the focus,
// and ctrl+c quits. A click on a tag's mark removes it, and a double click on the
// tag edits it.
package main

import (
	"errors"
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

// topics are the topics in use, with how many projects have each.
var topics = []dropdown.Option[string]{
	{Value: "go", Detail: "98,210"},
	{Value: "tui", Detail: "6,480"},
	{Value: "cli", Detail: "41,300"},
	{Value: "lipgloss", Detail: "4,102"},
	{Value: "lipgloss-v2", Detail: "310"},
	{Value: "lipgloss-table", Detail: "58"},
	{Value: "bubbletea", Detail: "9,870"},
}

// people are who can review.
var people = []dropdown.Option[string]{
	{Value: "ana", Label: "Ana", Detail: "core"},
	{Value: "raj", Label: "Raj", Detail: "core"},
	{Value: "li", Label: "Li", Detail: "docs"},
	{Value: "sofia", Label: "Sofia", Detail: "design"},
	{Value: "tom", Label: "Tom", Detail: "infra"},
	{Value: "mei", Label: "Mei", Detail: "infra"},
}

func checkTopic(s string) error {
	if strings.Contains(s, " ") {
		return errors.New("a topic can't have spaces")
	}
	return nil
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme

	topics, reviewers *dropdown.Tags
	bar               *help.Bar
	last              string
}

func newModel() *model {
	t := theme.New(tint.TintCatppuccinMocha, colorprofile.TrueColor)
	m := &model{theme: t, last: "type a topic"}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	m.topics = m.newTags("topics", "Topics", topics).Placeholder("Add topics").Validate(checkTopic)
	m.reviewers = m.newTags("reviewers", "Reviewers", people).Placeholder("Add people").Strict(true).
		SetValue([]string{"ana", "raj", "li", "sofia"})
	m.bar = help.NewBar(m.ui)
	m.topics.Focus()
	return m
}

// newTags returns a field for up to five tags, with ID id, that suggests opts.
func (m *model) newTags(id bloom.ID, label string, opts []dropdown.Option[string]) *dropdown.Tags {
	return dropdown.NewTags(opts...).SetID(id).Label(label).FocusFrom(&m.focus).
		Look(dropdown.Boxed).Max(5).Counter(true).
		OnChange(func(msg dropdown.TagsChangeMsg) tea.Cmd {
			m.last = fmt.Sprintf("%s: %s", id, strings.Join(msg.Value, ", "))
			return nil
		}).
		OnSubmit(func(msg dropdown.TagsSubmitMsg) tea.Cmd {
			m.last = fmt.Sprintf("%s: saved %d", id, len(msg.Value))
			return nil
		})
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	// The fields need every message, to notice the focus leaving, and to get
	// text pasted in the terminal.
	topics, _ := m.topics.Update(msg, m.ui.Frame())
	reviewers, _ := m.reviewers.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, topics, reviewers)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "tags"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	panel := t.On(style.Surface)
	note := func(s string) bloom.Child { return bloom.Text(s).Style(panel.Subtle().Italic(true)) }
	form := bloom.Box(panel.Fill().Padding(1, 3), bloom.Column(
		bloom.Text("New pull request").Style(panel.ToneText(style.Primary).Bold(true)),
		note("free text · checked · suggests what's in use"),
		bloom.Auto(m.topics),
		note("strict · five at most"),
		bloom.Auto(m.reviewers),
	)).Theme(panel)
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
