// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command toolbar is a tour of the toolbar petal in each of its looks. It
// shows:
//
//   - segments joined in an outline, of which one is on, that pick how many
//     commits a chart covers
//   - a split button. Its ▾ opens a menu of other ways to merge, and the one
//     picked becomes its main action.
//   - a page with an icon toolbar for its text. Some of the tools stay
//     pressed, one opens a menu, and each has a tooltip with its key.
//   - a solid group of actions, one of which can't run, and says why
//
// Make the window narrow, and the tools that no longer fit move into the menu
// that the » opens.
//
// Every toolbar shares the model's focus and is one stop for tab. The line at
// the bottom shows what was pressed last and the keys that work now.
//
// Keys: tab and shift+tab move between the toolbars, and the arrows within
// one. Enter and space press an item, and down opens its menu. Ctrl+b,
// ctrl+t, ctrl+u and ctrl+k press the page's tools from anywhere. Ctrl+c
// quits.
package main

import (
	"fmt"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/toolbar"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Bold, Italic, Underline, Insert key.Binding

	Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Bold:      key.New("text.bold", "bold", "ctrl+b"),
		Italic:    key.New("text.italic", "italic", "ctrl+t"),
		Underline: key.New("text.underline", "underline", "ctrl+u"),
		Insert:    key.New("text.insert", "insert", "ctrl+k"),
		Quit:      key.New("app.quit", "quit", "ctrl+c").WithPriority().WithOrder(1),
	}
}

var _ = key.Register(defaultKeys())

// commits are the commits of each day, week, month and year of the chart.
var commits = map[string]string{
	"day":   "▁▁▂▅▇▃▁",
	"week":  "▃▅▂▇▆▁▁▄▆▃▇▅▂▁",
	"month": "▂▃▅▄▆▇▅▃▂▄▅▇▆▄▃▅▆▇▇▅▃",
	"year":  "▁▂▂▃▄▃▅▆▅▇▆▅▇▆▄▅▃▄▅▆▇▆▅▄▃▅▆▇",
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	span, merge, text, page *toolbar.Model

	bar  *help.Bar // the keys that work now
	last string
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	k := defaultKeys()
	m := &model{theme: t, keys: k, last: "-"}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{}),
	)

	m.span = toolbar.New(
		toolbar.Item{ID: "day", Label: "Day", Kind: menu.Radio},
		toolbar.Item{ID: "week", Label: "Week", Kind: menu.Radio, On: true},
		toolbar.Item{ID: "month", Label: "Month", Kind: menu.Radio},
		toolbar.Item{ID: "year", Label: "Year", Kind: menu.Radio},
	).FocusFrom(&m.focus)

	m.merge = toolbar.New(
		toolbar.Item{ID: "merge", Label: "Merge", Split: true, Menu: []menu.Item{
			{ID: "merge commit", Label: "Merge", Kind: menu.Radio, On: true},
			{ID: "squash", Label: "Squash and merge", Kind: menu.Radio},
			{ID: "rebase", Label: "Rebase and merge", Kind: menu.Radio},
		}},
	).Look(toolbar.Solid).Tone(style.Success).FocusFrom(&m.focus)

	m.text = toolbar.New(
		toolbar.Item{ID: "bold", Icon: "B", Label: "Bold", Attr: style.Bold, Kind: menu.Check, On: true, Binding: k.Bold},
		toolbar.Item{ID: "italic", Icon: "I", Label: "Italic", Attr: style.Italic, Kind: menu.Check, Binding: k.Italic},
		toolbar.Item{ID: "underline", Icon: "U", Label: "Underline", Attr: style.Underline, Kind: menu.Check, Binding: k.Underline},
		toolbar.Item{ID: "strike", Icon: "S", Label: "Strikethrough", Attr: style.Strikethrough, Kind: menu.Check},
		toolbar.Separator(),
		toolbar.Item{ID: "body", Icon: "¶", Label: "Body", Kind: menu.Radio, On: true},
		toolbar.Item{ID: "quote", Icon: "❝", Label: "Quote", Kind: menu.Radio},
		toolbar.Item{ID: "list", Icon: "•", Label: "List", Kind: menu.Radio},
		toolbar.Separator(),
		toolbar.Item{ID: "insert", Icon: "+", Label: "Insert", Binding: k.Insert, Menu: []menu.Item{
			{ID: "link", Label: "Link"},
			{ID: "image", Label: "Image"},
			{ID: "table", Label: "Table"},
		}},
	).Look(toolbar.Icons).FocusFrom(&m.focus)

	m.page = toolbar.New(
		toolbar.Item{ID: "copy", Label: "Copy"},
		toolbar.Item{ID: "publish", Label: "Publish", Status: feedback.Denied, Why: "Only editors can publish"},
		toolbar.Item{ID: "delete", Label: "Delete", Danger: true},
		toolbar.Separator(),
		toolbar.Item{ID: "pin", Label: "Pin", Kind: menu.Check},
		toolbar.Item{ID: "watch", Label: "Watch", Kind: menu.Check, On: true},
	).Look(toolbar.Solid).FocusFrom(&m.focus)

	m.bar = help.NewBar(m.ui)
	m.focus.Set(m.span.ID())
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	switch msg := msg.(type) {
	case toolbar.PressMsg:
		m.last = msg.Item.ID
		if msg.Item.Kind == menu.Check {
			m.last += map[bool]string{true: ": on", false: ": off"}[msg.Item.On]
		}
	case menu.PickMsg:
		m.last = msg.Item.ID
		if msg.ID == m.merge.ID() {
			// The way to merge that was picked is now what the button does.
			m.merge.Edit("merge", func(it *toolbar.Item) { it.Label = msg.Item.Label })
		}
	}
	// The toolbars' menus need every message too.
	for _, t := range []*toolbar.Model{m.span, m.merge, m.text, m.page} {
		cmd, _ := t.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

// chart returns the chart of the span that is on.
func (m *model) chart() bloom.Child {
	for _, it := range m.span.Items() {
		if it.On {
			return bloom.Text(commits[it.ID] + "  commits by " + it.ID).Style(m.theme.ToneText(style.Primary)).NoWrap()
		}
	}
	return nil
}

// body returns the page's text, as the tools that are on set it.
func (m *model) body() bloom.Child {
	st := lipgloss.NewStyle().
		Bold(m.text.On("bold")).
		Italic(m.text.On("italic")).
		Underline(m.text.On("underline")).
		Strikethrough(m.text.On("strike"))
	mark := ""
	switch {
	case m.text.On("quote"):
		mark = "▌ "
	case m.text.On("list"):
		mark = "• "
	}
	rows := make([]bloom.Child, 0, 3)
	for line := range strings.Lines("Petals open at dawn.\nBees arrive by ten.\nThe rest is weather.") {
		rows = append(rows, bloom.Row(
			bloom.Text(mark).Style(m.theme.ToneText(style.Primary)),
			bloom.Fill(bloom.Text(strings.TrimSpace(line)).Style(st).NoWrap()),
		))
	}
	return bloom.Column(rows...)
}

func (m *model) layout() bloom.Child {
	page := m.theme.On(style.Surface)
	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), bloom.Column(
			bloom.Column(m.span, m.chart()),
			m.merge,
			bloom.Box(page.Box(style.Idle).Padding(0, 1), bloom.Column(
				m.text,
				bloom.Box(lipgloss.NewStyle().Padding(1, 1), m.body()),
				m.page,
			)).Theme(page),
		).Gap(1))),
		bloom.Fixed(1, bloom.Row(bloom.Text(" "+m.last+" ·").Style(m.theme.Muted()), bloom.Fill(m.bar)).Gap(1)),
	).Keys(
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
