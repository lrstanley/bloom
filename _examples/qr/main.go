// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command qr is a tour of the QR code petal. The code on the right follows the
// text as it's typed, so a phone can scan it at any time. The samples are a link,
// a network to join, and a secret to set up an authenticator with.
//
// The controls under the text change how much of the code can be unreadable, what
// it's drawn with, whether it's light on dark, and whether it has a background or
// the page shows through it. A code that doesn't fit in the window says how much
// room it needs instead.
//
// Keys: tab and shift+tab move between the text and the controls, the arrows
// choose, space flips a switch, and ctrl+c quits. A click does the same.
package main

import (
	"fmt"
	"os"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/media/qr"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The samples.
const (
	link   = "https://bloomfx.dev"
	wifi   = "WIFI:T:WPA;S:Greenhouse;P:water-the-petals;;"
	signIn = "otpauth://totp/Bloom:gardener?secret=JBSWY3DPEHPK3PXP&issuer=Bloom"
)

// keys are the app's bindings.
type keys struct {
	Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Quit: key.New("app.quit", "quit", "ctrl+c").WithPriority().WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	code *qr.Code

	text     *input.Text
	sample   *control.Choice[string]
	level    *control.Choice[qr.Level]
	look     *control.Choice[qr.Look]
	inverted *control.Toggle
	clear    *control.Toggle
	bar      *help.Bar // the keys that work now
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), code: qr.New(link)}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	m.text = input.NewText().FocusFrom(&m.focus).Look(input.Boxed).Label("Text").SetValue(link).
		OnChange(func(msg input.ChangeMsg) tea.Cmd {
			m.code.SetText(msg.Value)
			m.sample.Clear() // so that it can be chosen again
			return nil
		})
	m.sample = newChoice(m, func(text string) {
		m.text.SetValue(text)
		m.code.SetText(text)
	},
		control.Option[string]{Value: link, Label: "Link"},
		control.Option[string]{Value: wifi, Label: "Wi-Fi"},
		control.Option[string]{Value: signIn, Label: "Sign-in"},
	)
	m.level = newChoice(m, func(l qr.Level) { m.code.Level(l) }, options(qr.Levels())...)
	m.look = newChoice(m, func(l qr.Look) { m.code.Look(l) }, options(qr.Looks())...)
	m.inverted = control.NewSwitch("Light on dark").FocusFrom(&m.focus).
		OnChange(func(msg control.ToggleMsg) tea.Cmd {
			m.code.Inverted(msg.State == control.Checked)
			return nil
		})

	m.clear = control.NewSwitch("No background").FocusFrom(&m.focus)
	m.code.StylesFunc(func(sc style.Scope) qr.Styles {
		st := qr.DefaultStyles(sc)
		if m.clear.Checked() {
			st.Code = sc.Text() // only a foreground
		}
		return st
	})

	m.bar = help.NewBar(m.ui)
	m.focus.Set(m.text.ID())
	return m
}

// newChoice returns a choice of opts that shares the model's focus. The first is
// chosen, and pick runs with each one chosen after it.
func newChoice[T comparable](m *model, pick func(T), opts ...control.Option[T]) *control.Choice[T] {
	return control.NewChoice(opts...).Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(msg control.ChoiceMsg[T]) tea.Cmd {
			pick(msg.Value)
			return nil
		})
}

// options returns an option for each value, labeled with its name.
func options[T interface {
	comparable
	fmt.Stringer
}](values []T) []control.Option[T] {
	opts := make([]control.Option[T], len(values))
	for i, v := range values {
		opts[i] = control.Option[T]{Value: v, Label: v.String()}
	}
	return opts
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	cmd, _ := m.text.Update(msg, m.ui.Frame())
	cmds = append(cmds, cmd)
	// The controls need the frames of what slides in them.
	for _, c := range []interface {
		Update(msg tea.Msg) (tea.Cmd, bool)
	}{m.sample, m.level, m.look, m.inverted, m.clear} {
		cmd, _ = c.Update(msg)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

// about says what the code is like.
func (m *model) about() string {
	c := m.code.Matrix()
	if c == nil {
		return "too long"
	}
	return fmt.Sprintf("version %d, %d×%d modules", c.Version(), c.Size(), c.Size())
}

func (m *model) layout() bloom.Child {
	field := func(label string, c bloom.Child) bloom.Child {
		return bloom.Row(bloom.Fixed(8, bloom.Text(label).Style(m.theme.Muted())), c)
	}
	side := bloom.Column(
		m.text,
		field("Sample", m.sample),
		field("Level", m.level),
		field("Look", m.look),
		m.inverted,
		m.clear,
		bloom.Text(m.about()).Style(m.theme.Subtle().Italic(true)),
	).Gap(1)
	return bloom.Column(
		bloom.Fill(bloom.Row(
			bloom.Fixed(38, bloom.Box(lipgloss.NewStyle().Padding(1, 2), side)),
			bloom.Fill(m.code),
		)),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().PaddingLeft(1), m.bar)),
	).Keys(key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
