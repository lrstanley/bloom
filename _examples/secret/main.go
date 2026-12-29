// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command secret is a tour of the secret petal, an input for what shouldn't
// be seen:
//
//   - a new password, with a strength meter. It can be revealed, and hides
//     again after 5 seconds. A password that's too weak is turned away.
//   - an API token, which can only be pasted. It can be copied, but never
//     revealed.
//   - a saved passphrase, which says that it's hidden instead of showing dots.
//     Typing replaces it, unless it was revealed first.
//
// There's a dot for each character while it's typed. Once the focus leaves,
// the mask is the same however long the value is. Text pasted in the terminal
// goes to the focused input, through its Update.
//
// The line under the inputs shows what they report, which never has a value in
// it. Under that is the help petal's bar of the keys that work now. F1 opens a
// list of every key.
//
// Keys: typing edits, ctrl+r reveals and hides, alt+c copies the token, and
// ctrl+v pastes in terminals that let programs read the clipboard. Enter
// submits, tab and shift+tab move between the inputs, f1 lists every key, and
// ctrl+c quits. A click on show, hide or copy does the same as its key.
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
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's own bindings, which go on the outermost node.
type keys struct {
	Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		// This is a priority binding, so it quits from inside an input too.
		// The help bar lists it last, and leaves it out last when there is
		// little room.
		Quit: key.New("app.quit", "quit", "ctrl+c").WithPriority().WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

// The IDs of the inputs, which the model's focus moves between.
const (
	fieldPassword   bloom.ID = "password"
	fieldToken      bloom.ID = "token"
	fieldPassphrase bloom.ID = "passphrase"
)

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	password, token, passphrase *input.Secret
	last                        string

	bar  *help.Bar     // lists the keys that work now, on the last line
	help *help.Overlay // lists every key, on f1
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "-"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	m.password = input.NewSecret().SetID(fieldPassword).FocusFrom(&m.focus).Look(input.Boxed).
		Label("New password").Strength(input.EstimateStrength).
		Validate(func(v string) error {
			if input.EstimateStrength(v) < input.Fair {
				return errors.New("too easy to guess")
			}
			return nil
		})
	m.token = input.NewSecret().SetID(fieldToken).FocusFrom(&m.focus).Look(input.Boxed).
		Label("API token").Mask(input.SecretBullets).
		PasteOnly(true).Revealable(false).Copyable(true).Clearable(true).
		Validate(func(v string) error {
			if !strings.HasPrefix(v, "tok_") {
				return errors.New("a token starts with tok_")
			}
			return nil
		})
	m.passphrase = input.NewSecret().SetID(fieldPassphrase).FocusFrom(&m.focus).
		Label("Passphrase").Mask(input.SecretLabel).SetValue("correct horse battery staple")
	m.focus.Set(fieldPassword)
	m.bar = help.NewBar(m.ui)
	hk := help.DefaultKeyMap()
	hk.Toggle = hk.Toggle.WithKeys("?", "f1") // an input types "?"
	m.help = help.NewOverlay(m.ui).KeyMap(hk)
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	// These messages don't hold the value, so they're safe to show or log.
	switch msg := msg.(type) {
	case input.SecretChangeMsg:
		m.last = string(msg.ID) + " changed"
	case input.SecretSubmitMsg:
		m.last = string(msg.ID) + " submitted"
	}
	// Text pasted while the list of keys is open goes to its filter, and
	// otherwise to the focused input.
	if cmd, used := m.help.Update(msg, m.ui.Frame()); used {
		return m, tea.Batch(append(cmds, cmd)...)
	}
	for _, in := range []*input.Secret{m.password, m.token, m.passphrase} {
		cmd, _ := in.Update(msg, m.ui.Frame())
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
		caption("a dot per key, 12 once you leave · strength meter"),
		m.password,
		bloom.Fixed(1, nil),
		caption("paste only · copied without being shown"),
		m.token,
		bloom.Fixed(1, nil),
		caption("inset · saved before · a label for a mask"),
		m.passphrase,
	)
	return m.help.Attach(bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), fields)),
		bloom.Fixed(1, bloom.Text(" "+m.last).Style(m.theme.Muted()).Truncate()),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().PaddingLeft(1), m.bar)),
	).Keys(key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit })))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
