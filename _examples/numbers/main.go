// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command numbers is a tour of the number petal, an input whose number can be
// typed or stepped:
//
//   - a timeout, with − and + buttons, a unit, and separators between its
//     thousands
//   - a scale, with a step of 0.05 and ▲ and ▼ on its border
//   - a number of retries, bare in a line of text
//   - two rows of a settings list, between arrows. Left and right step them,
//     and up and down move between the rows.
//   - an opacity, with a track to drag along
//
// The line under the numbers shows the last change. Under that is the help
// petal's bar of the keys that work now. F1 opens a list of every key.
//
// Keys: tab and shift+tab move the focus. Up and down step the number, and
// with shift they take a big step. Typing replaces the number, enter ends the
// edit, and esc takes it back. F1 lists every key, and ctrl+c quits. A click on
// a button steps, and holding it down keeps stepping. The wheel steps the
// focused number. A drag across a number steps it too, and a click on it edits
// it.
package main

import (
	"fmt"
	"os"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's own bindings. Up and Down go on the settings list, and
// Quit on the outermost node.
type keys struct {
	Up, Down, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Up:   key.New("settings.up", "previous setting", "up", "k"),
		Down: key.New("settings.down", "next setting", "down", "j"),
		// This is a priority binding, so it quits from inside an input too.
		// The help bar lists it last, and leaves it out last when there is
		// little room.
		Quit: key.New("app.quit", "quit", "ctrl+c").WithPriority().WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	timeout, scale, retries, tabs, margin, opacity *input.Number
	numbers                                        []*input.Number
	last                                           string

	bar  *help.Bar     // lists the keys that work now, on the last line
	help *help.Overlay // lists every key, on f1
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "-"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	number := func(id bloom.ID) *input.Number {
		n := input.NewNumber().SetID(id).FocusFrom(&m.focus).
			OnChange(func(msg input.NumberChangeMsg) tea.Cmd {
				m.last = fmt.Sprintf("%s: %v", msg.ID, msg.Value)
				return nil
			})
		m.numbers = append(m.numbers, n)
		return n
	}
	m.timeout = number("timeout").Min(0).Max(30000).Step(50).Thousands(",").Suffix("ms").Width(10).SetValue(1250)
	m.scale = number("scale").Look(input.Boxed).Stepper(input.Stacked).Label("Scale").
		Min(0.25).Max(4).Step(0.05).SetValue(0.75)
	m.retries = number("retries").Look(input.Inline).Stepper(input.Bare).Label("retries").
		Min(0).Max(10).SetValue(3)
	m.tabs = number("tab width").Look(input.Inline).Stepper(input.Arrows).Min(1).Max(16).SetValue(4)
	m.margin = number("margin").Look(input.Inline).Stepper(input.Arrows).Min(40).Max(200).Suffix("cols").SetValue(80)
	m.opacity = number("opacity").Look(input.Inline).Stepper(input.Arrows).Label("opacity").
		Min(0).Max(1).Step(0.05).Track(24).SetValue(0.45)
	m.focus.Set(m.timeout.ID())
	m.bar = help.NewBar(m.ui)
	hk := help.DefaultKeyMap()
	hk.Toggle = hk.Toggle.WithKeys("?", "f1") // most of the inputs take "?" as text
	m.help = help.NewOverlay(m.ui).KeyMap(hk)
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	// Text pasted while the list of keys is open goes to its filter.
	if cmd, used := m.help.Update(msg, m.ui.Frame()); used {
		return m, tea.Batch(append(cmds, cmd)...)
	}
	// Pass every other message to the numbers. The focused one gets pasted text,
	// and one whose button is held gets the timer that steps it again.
	for _, n := range m.numbers {
		cmd, _ := n.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	caption := func(s string) bloom.Child {
		return bloom.Text(s).Style(m.theme.Subtle().Italic(true))
	}
	fields := bloom.Column(
		caption("a button on each side · hold one to keep stepping"),
		m.timeout,
		bloom.Fixed(1, nil),
		caption("stacked buttons · steps of 0.05"),
		m.scale,
		bloom.Fixed(1, nil),
		caption("bare · up and down, the wheel, or a drag"),
		m.retries,
		bloom.Fixed(1, nil),
		caption("arrows · up and down are left to the list"),
		m.settings(),
		bloom.Fixed(1, nil),
		caption("a track to drag along"),
		m.opacity,
	)
	return m.help.Attach(bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), fields)),
		bloom.Fixed(1, bloom.Text(" "+m.last).Style(m.theme.Muted()).Truncate()),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().PaddingLeft(1), m.bar)),
	).Keys(key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit })))
}

// settings returns the list of settings, whose keys move the focus between
// its rows.
func (m *model) settings() bloom.Child {
	row := func(label string, n *input.Number) bloom.Child {
		return bloom.Row(bloom.Fixed(14, bloom.Text(label).Style(m.theme.Muted())), bloom.Fill(n))
	}
	move := func(to *input.Number) func() tea.Cmd {
		return func() tea.Cmd { return to.Focus() }
	}
	// The list itself can't take the focus, so without this its keys would work
	// from everywhere.
	inside := func() bool { return m.tabs.Focused() || m.margin.Focused() }
	return bloom.Column(row("Tab width", m.tabs), row("Right margin", m.margin)).
		Keys(key.Do(m.keys.Up, move(m.tabs)).When(inside), key.Do(m.keys.Down, move(m.margin)).When(inside))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
