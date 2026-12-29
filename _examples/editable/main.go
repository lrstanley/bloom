// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command editable is a tour of the editable petal, text that turns into an
// input in place to be edited, and then back. It shows the settings of
// a service:
//
//   - the service's name, as a title with a dotted line under it. The r key edits
//     it from anywhere, and the focus then goes back to where it was.
//   - an owner, which can't be blank
//   - a port, which has to be from 1 to 65535. While it isn't, the field stays
//     open and says why.
//   - a team, which always shows its pencil, and takes a moment to save. Saving
//     "root" fails, and the field then opens again with the error.
//   - a region, which can't be edited
//
// The line under the settings shows the last change. Under that is the help
// petal's bar of the keys that work now.
//
// Keys: up, down, tab and shift+tab move the focus. Enter or f2 edits the
// focused value, and so does a double click on one, or a click on the pencil
// next to it. Enter then saves it and esc cancels. R renames the service, and
// ctrl+c quits.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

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

// keys are the app's own bindings.
type keys struct {
	Up, Down, Rename, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Up:     key.New("settings.up", "previous", "up", "k"),
		Down:   key.New("settings.down", "next", "down", "j"),
		Rename: key.New("service.rename", "rename", "r"),
		// This is a priority binding, so it quits during an edit too. The help bar
		// lists it last, and leaves it out last when there is little room.
		Quit: key.New("app.quit", "quit", "ctrl+c").WithPriority().WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	name     *input.Editable
	settings []*input.Editable
	all      []*input.Editable // the name and the settings
	last     string

	bar *help.Bar // lists the keys that work now, on the last line
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "-"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	editable := func(id bloom.ID, value string) *input.Editable {
		return input.NewEditable().SetID(id).FocusFrom(&m.focus).Required(true).SetValue(value).
			OnSubmit(func(msg input.SubmitMsg) tea.Cmd {
				m.last = fmt.Sprintf("%s: %s", msg.ID, msg.Value)
				return nil
			})
	}
	m.name = editable("name", "api-gateway").StylesFunc(func(sc style.Scope) input.EditableStyles {
		st := input.EditableStylesFor(sc, input.Inset, input.Underlined)
		st.View, st.ViewHover = st.View.Bold(true), st.ViewHover.Bold(true)
		return st
	})
	m.settings = []*input.Editable{
		editable("owner", "liam.stanley"),
		editable("port", "8080").Restrict(input.IsDigit).Width(8).Validate(checkPort),
		editable("team", "platform").Cue(input.Pencil).SaveWith(saveTeam),
		editable("region", "eu-west-1").Disabled(true),
	}
	m.all = append([]*input.Editable{m.name}, m.settings...)
	m.focus.Set("owner")
	m.bar = help.NewBar(m.ui)
	return m
}

func checkPort(s string) error {
	if n, err := strconv.Atoi(s); err != nil || n < 1 || n > 65535 {
		return errors.New("1–65535")
	}
	return nil
}

// saveTeam stands in for a request to a server. It runs in the background.
func saveTeam(team string) error {
	time.Sleep(1200 * time.Millisecond)
	if team == "root" {
		return errors.New("no such team")
	}
	return nil
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	// Every editable gets every message. One of them may be saving, or have lost
	// the focus during an edit.
	for _, e := range m.all {
		cmd, _ := e.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	rows := []bloom.Child{m.name, bloom.Fixed(1, nil)}
	for _, e := range m.settings {
		label := bloom.Text(string(e.ID())).Style(m.theme.Muted())
		rows = append(rows, bloom.Row(bloom.Fixed(10, bloom.Box(lipgloss.NewStyle().PaddingLeft(1), label)), bloom.Fill(e)))
	}
	move := func(step func(*bloom.Frame) bool) func() tea.Cmd {
		return func() tea.Cmd { step(m.ui.Frame()); return nil }
	}
	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 1), bloom.Column(rows...))),
		bloom.Fixed(1, bloom.Text("  "+m.last).Style(m.theme.Muted()).Truncate()),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().PaddingLeft(2), m.bar)),
	).Keys(
		key.Do(m.keys.Up, move(m.focus.Prev)),
		key.Do(m.keys.Down, move(m.focus.Next)),
		key.Do(m.keys.Rename, m.name.Edit),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
