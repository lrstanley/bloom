// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command pin is a tour of the PIN petal, an input with a cell for each
// character of a code:
//
//   - a one-time passcode, in boxed cells. A pretend server checks it, and
//     only 482917 is right. Any other code shakes and clears.
//   - a recovery code, in underlined slots, which takes letters too
//   - a new PIN, in filled cells in groups of three, which hides what's typed.
//     It turns away one digit repeated.
//
// Filling the last cell submits a code, and a code that's accepted moves the
// focus to the next one. Text pasted in the terminal is spread across the
// cells of the focused input, through its Update.
//
// The line under the codes shows what happened last. Under that is the help
// petal's bar of the keys that work now. F1 opens a list of every key.
//
// Keys: typing fills a cell and moves to the next, and backspace steps back.
// Left and right move between the cells, enter submits, tab and shift+tab
// move between the codes, f1 lists every key, and ctrl+c quits. A click moves
// to a cell.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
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
	fieldPasscode bloom.ID = "passcode"
	fieldRecovery bloom.ID = "recovery code"
	fieldPIN      bloom.ID = "PIN"
)

// passcode is the only one-time passcode that the pretend server accepts.
const passcode = "482917"

// checkedMsg is the pretend server's answer to a one-time passcode.
type checkedMsg struct{ err error }

// check asks the pretend server whether code is right.
func check(code string) tea.Cmd {
	return tea.Tick(400*time.Millisecond, func(time.Time) tea.Msg {
		if code != passcode {
			return checkedMsg{errors.New("that code is wrong or has expired")}
		}
		return checkedMsg{}
	})
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	passcode, recovery, pin *input.PIN
	last                    string

	bar  *help.Bar     // lists the keys that work now, on the last line
	help *help.Overlay // lists every key, on f1
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "-"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	m.passcode = input.NewPIN(6).SetID(fieldPasscode).FocusFrom(&m.focus).Look(input.Boxed).
		OnSubmit(func(msg input.SubmitMsg) tea.Cmd {
			m.last = "checking the passcode…"
			return check(msg.Value)
		})
	m.recovery = input.NewPIN(6).SetID(fieldRecovery).FocusFrom(&m.focus).Look(input.Inline).
		Restrict(input.IsAlphanumeric).
		OnSubmit(func(input.SubmitMsg) tea.Cmd { return m.accept(fieldRecovery, fieldPIN) })
	m.pin = input.NewPIN(6).SetID(fieldPIN).FocusFrom(&m.focus).
		Group(3).Mask(true).Placeholder("·").
		Validate(func(code string) error {
			if strings.Count(code, code[:1]) == len(code) {
				return errors.New("too easy to guess")
			}
			return nil
		}).
		OnSubmit(func(input.SubmitMsg) tea.Cmd { return m.accept(fieldPIN, fieldPasscode) })
	m.focus.Set(fieldPasscode)
	m.bar = help.NewBar(m.ui)
	hk := help.DefaultKeyMap()
	hk.Toggle = hk.Toggle.WithKeys("?", "f1") // an input types "?"
	m.help = help.NewOverlay(m.ui).KeyMap(hk)
	return m
}

// accept says that the code in the input with ID id was accepted, and moves
// the focus on to next.
func (m *model) accept(id, next bloom.ID) tea.Cmd {
	m.last = string(id) + " accepted"
	m.focus.Set(next)
	return nil
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	if msg, ok := msg.(checkedMsg); ok {
		if msg.err != nil {
			m.last = "passcode rejected"
			cmds = append(cmds, m.passcode.Reject(msg.err))
		} else {
			cmds = append(cmds, m.accept(fieldPasscode, fieldRecovery))
		}
	}
	// Text pasted while the list of keys is open goes to its filter, and
	// otherwise to the focused input.
	if cmd, used := m.help.Update(msg, m.ui.Frame()); used {
		return m, tea.Batch(append(cmds, cmd)...)
	}
	for _, in := range []*input.PIN{m.passcode, m.recovery, m.pin} {
		if cmd, used := in.Update(msg); used {
			cmds = append(cmds, cmd)
			break // the paste may have moved the focus to the next one
		}
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	caption := func(s string) bloom.Child {
		return bloom.Text(s).Style(m.theme.Subtle().Italic(true))
	}
	fields := bloom.Column(
		caption("boxed · checked by a server · try "+passcode),
		m.passcode,
		caption("inline · letters and digits"),
		m.recovery,
		caption("inset · masked · groups of three · validation"),
		m.pin,
	).Gap(1)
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
