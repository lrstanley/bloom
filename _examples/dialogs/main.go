// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command dialogs asks its questions with the overlay petal's dialogs.
//
// Each button on the page opens a dialog of another kind:
//
//   - Rename asks for text, and checks it before it closes.
//   - What's new only tells the user something. Its text is too long for the
//     dialog, so it scrolls.
//   - Discard asks to confirm. It starts on the button that backs out.
//   - Delete can't be undone, so the service's name has to be typed first.
//     Deleting takes a moment, and the dialog stays open with a spinner until
//     it's done.
//   - Quit has three answers. If saving would overwrite someone else's
//     changes, a second dialog opens over it.
//
// Keys: tab and shift+tab move the focus, and enter presses the focused
// button. The buttons on the page show their own keys, and so do those in the
// dialogs. In a dialog, left and right move between the buttons. Esc or a click
// outside closes it. Ctrl+c quits.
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
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys. The ones that open a dialog are on the page's buttons, and
// the ones that answer it on the dialog's.
var (
	quit = key.Register(key.New("app.quit", "quit", "ctrl+c").WithPriority()) // over a dialog too

	rename  = key.Register(key.New("app.rename", "rename", "r"))
	news    = key.Register(key.New("app.news", "what's new", "w"))
	discard = key.Register(key.New("app.discard", "discard", "d"))
	remove  = key.Register(key.New("app.delete", "delete", "x"))
	leave   = key.Register(key.New("app.leave", "quit", "q"))

	yes = key.Register(key.New("answer.yes", "yes", "y"))
	no  = key.Register(key.New("answer.no", "no", "n"))
)

const changes = `• Deploys start twice as fast
• Logs can be filtered by region
• Secrets are rotated every 30 days, unless a service turns that off
• The plan shows what a change will cost
• Rollbacks keep the environment of the release they go back to
• Health checks can ask for a header
• Canary deploys stop by themselves when errors go up`

// deleted reports that the service has been deleted.
type deleted struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus

	name    string // the service's
	edits   int    // how many changes aren't saved
	status  string // what the last answer did
	busy    bool   // whether the service is being deleted
	buttons []*control.Button

	rename, news, discard, remove, leave, overwrite *overlay.Dialog
}

func newModel() *model {
	m := &model{name: "payments-prod", edits: 3, status: "nothing asked yet"}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintCatppuccinMacchiato, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus),
	)

	name := input.NewText().Required(true).Validate(func(s string) error {
		if strings.Contains(s, " ") {
			return errors.New("no spaces")
		}
		return nil
	})
	m.rename = m.dialog("Rename service").
		Detail("Its address changes with it.").
		Input(name).
		Action("Rename", key.Binding{}, func(a overlay.AnswerMsg) tea.Cmd {
			m.name, m.status = a.Value, "renamed"
			return nil
		})
	m.news = m.dialog("What's new in 2.4").Text(changes).Max(44, 9)
	m.discard = m.dialog("Discard changes?").
		Tone(style.Warning).
		Detail("This can't be undone.").
		Action("Discard", yes, func(overlay.AnswerMsg) tea.Cmd {
			m.edits, m.status = 0, "changes discarded"
			return nil
		})
	m.remove = m.dialog("Delete service?").
		Tone(style.Danger).
		KeepOpen(true).
		OnDismiss(func(overlay.Reason) bool { return !m.busy }).
		Action("Delete", key.Binding{}, func(overlay.AnswerMsg) tea.Cmd {
			spin := m.deleting(true)
			return tea.Batch(spin, tea.Tick(time.Second, func(time.Time) tea.Msg { return deleted{} }))
		})
	m.leave = m.dialog("Save before you quit?").
		Action("Don't save", no, func(overlay.AnswerMsg) tea.Cmd { return tea.Quit }).
		Action("Save", yes, func(overlay.AnswerMsg) tea.Cmd { return m.overwrite.Open() }).
		KeepOpen(true)
	m.overwrite = m.dialog("Overwrite newer changes?").
		Tone(style.Warning).
		Text("Someone else saved this service 2 minutes ago.").
		Cancel("Go back").
		Action("Overwrite", key.New("answer.overwrite", "overwrite", "o"), func(overlay.AnswerMsg) tea.Cmd { return tea.Quit })

	button := func(label string, kb key.Binding, open func() tea.Cmd) {
		m.buttons = append(m.buttons, control.NewButton(label).Key(kb).FocusFrom(&m.focus).OnPress(open))
	}
	button("Rename", rename, func() tea.Cmd { name.SetValue(m.name); return m.rename.Open() })
	button("What's new", news, m.news.Open)
	button("Discard", discard, func() tea.Cmd {
		m.discard.Text(fmt.Sprintf("There are %d changes that aren't saved.", m.edits))
		return m.discard.Open()
	})
	button("Delete", remove, func() tea.Cmd {
		m.remove.Text(m.name + " and its 4 volumes will be gone for good.").Require(m.name)
		return m.remove.Open()
	})
	button("Quit", leave, m.leave.Open)
	m.buttons[0].Focus()
	return m
}

// deleting sets whether the service is being deleted. Until that's done, the
// dialog can't be left.
func (m *model) deleting(on bool) tea.Cmd {
	m.busy = on
	bs := m.remove.Buttons()
	bs[0].Disabled(on)
	return bs[1].SetLoading(on)
}

// dialog returns a dialog that uses the model's focus.
func (m *model) dialog(title string) *overlay.Dialog {
	return overlay.NewDialog(m.ui, title).Focus(&m.focus).
		OnCancel(func() tea.Cmd { m.status = "nothing changed"; return nil })
}

// dialogs returns every dialog, with the ones that open over others last.
func (m *model) dialogs() []*overlay.Dialog {
	return []*overlay.Dialog{m.rename, m.news, m.discard, m.remove, m.leave, m.overwrite}
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	if _, ok := msg.(deleted); ok {
		m.status = "deleted"
		cmds = append(cmds, m.deleting(false), m.remove.Close())
	}
	for _, d := range m.dialogs() {
		cmd, _ := d.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	for _, b := range m.buttons {
		cmd, _ := b.Update(msg)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	th := m.ui.Theme()
	facts := func(label, value string) bloom.Child {
		return bloom.Row(
			bloom.Fixed(10, bloom.Text(label).Style(th.Muted())),
			bloom.Fill(bloom.Text(value).Style(th.Text())),
		)
	}
	buttons := make([]bloom.Child, len(m.buttons))
	for i, b := range m.buttons {
		buttons[i] = b
	}
	card := bloom.Box(th.Frame(style.Neutral, style.Idle).Padding(1, 2), bloom.Column(
		facts("Service", m.name),
		facts("Region", "eu-central-1, us-east-1"),
		facts("Release", "2.4.0, 2 hours ago"),
		facts("Changes", fmt.Sprintf("%d not saved", m.edits)),
		facts("Status", m.status),
		bloom.Fixed(1, nil),
		bloom.Auto(bloom.Wrap(buttons...).Gap(2, 1)),
	))

	page := bloom.Child(bloom.Centered(card))
	for _, d := range m.dialogs() {
		page = d.Attach(page)
	}
	return bloom.Overlay(page).Keys(key.Do(quit, func() tea.Cmd { return tea.Quit }))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
