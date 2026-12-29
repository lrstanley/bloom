// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command forms shows a profile form with stacked confirmation dialogs, in
// the style of vex.
//
// The form is the form petal's, which labels the inputs, wires up their keys
// and focus, and has the buttons that save and reset them. It's bound to
// a struct, so the program never reads the inputs. The language field is
// a combo, from the dropdown petal. It suggests the languages that match what is
// typed, in a menu that floats below it.
//
// Saving asks for confirmation in a dialog, from the overlay petal. If
// a profile was saved before, a second dialog is stacked on top and asks again.
// While a dialog is open, tab only moves between its buttons, and closing it
// gives the focus back to where it was. The top dialog recolors everything
// beneath it, as vex does, and the second one springs into place.
//
// The combo keeps its menu in a layer of its own layout, so the program never
// gathers the menu into its overlay.
//
// Keys: tab and shift+tab move focus, enter goes to the next input, and ctrl+s
// saves from any of them. Typing edits the focused input, and enter or space
// presses the focused button. Up and down move through the
// suggested languages, enter or a click picks one, and tab takes the ghost
// text. Esc closes the top dialog, and ctrl+c quits. A click outside a
// dialog closes it.
//
// Each key is a binding with an ID, on the node it belongs to. The app's is
// in keys.go, and goes on the outermost node. The petals' own are on their
// fields, buttons and dialogs. The styles are made from a bloom/style
// theme in styles.go.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback/toast"
	"bloomfx.dev/petals/form"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The IDs of the form's inputs.
const (
	fieldName     bloom.ID = "name"
	fieldEmail    bloom.ID = "email"
	fieldLanguage bloom.ID = "language"
)

// formProfile is the ID of the form. Its own buttons have IDs made from it.
const formProfile bloom.ID = "profile"

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys

	form    *form.Form
	profile profile
	toasts  *toast.Stack

	focus bloom.Focus
	saved int

	confirm, overwrite *overlay.Dialog
}

func newModel() *model {
	m := &model{
		st:   newStyles(theme.New(tint.TintRosePine, colorprofile.TrueColor)),
		keys: defaultKeys(),
	}
	// A click moves the focus before the handler of the clicked node runs.
	// Tab moves it only if no binding in the layout takes the key first.
	m.ui = bloom.New(bloom.WithTheme(m.st.theme), bloom.WithFocus(&m.focus))
	m.form = newForm(&m.profile, &m.focus, m.askToSave)

	// The first dialog stays open while the second asks again.
	m.confirm = overlay.NewDialog(m.ui, "Save profile?").SetID("confirm").
		KeepOpen(true).
		Action("Save", key.Binding{}, m.confirmSave).
		Focus(&m.focus).
		Decorate(func(l bloom.LayerNode) bloom.LayerNode {
			return l.Backdrop(m.st.backdrop).Shadow(1, 1, fx.Dim{Amount: 0.7})
		})
	m.overwrite = overlay.NewDialog(m.ui, "Overwrite the saved profile?").SetID("overwrite").
		Tone(style.Danger).
		Cancel("Back").
		Action("Overwrite", key.Binding{}, m.save).
		Focus(&m.focus).
		Decorate(func(l bloom.LayerNode) bloom.LayerNode {
			// The spring overshoots, which bounces the dialog past its place.
			spring := []anim.Option{anim.Spring(9, 0.35)}
			return l.Backdrop(m.st.backdrop).Shadow(2, 1, fx.Dim{Amount: 0.7}).Enter(spring, fx.Slide{From: fx.Top})
		})
	m.toasts = toast.New(m.ui).Durations(toast.Durations{Default: 2 * time.Second})
	m.focus.Set(fieldName)
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	// The form gives each message to its inputs, and notices what the keys handled
	// above changed.
	fcmd, _ := m.form.Update(msg, m.ui.Frame())
	ccmd, _ := m.confirm.Update(msg, m.ui.Frame())
	ocmd, _ := m.overwrite.Update(msg, m.ui.Frame())
	tcmd, _ := m.toasts.Update(msg)
	return m, tea.Batch(cmd, fcmd, ccmd, ocmd, tcmd)
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

// askToSave opens the dialog that confirms saving.
func (m *model) askToSave() tea.Cmd {
	m.confirm.Text(fmt.Sprintf("%s <%s>, %s", m.profile.name, m.profile.email, m.profile.language))
	return m.confirm.Open()
}

// confirmSave saves the profile. If a profile was saved before, it instead
// opens a second dialog on top, which asks whether to overwrite it.
func (m *model) confirmSave(a overlay.AnswerMsg) tea.Cmd {
	if m.saved == 0 {
		return m.save(a)
	}
	m.overwrite.Text(fmt.Sprintf("It was saved %d time(s) before.", m.saved))
	return m.overwrite.Open()
}

func (m *model) save(overlay.AnswerMsg) tea.Cmd {
	m.saved++
	return tea.Batch(m.confirm.Close(), m.toasts.Show(toast.Success("Profile saved")))
}

func (m *model) dialogs() int {
	n := 0
	if m.confirm.IsOpen() {
		n++
	}
	if m.overwrite.IsOpen() {
		n++
	}
	return n
}

// layout places the form above the status line, the dialogs over them, and
// the toasts over everything. The app's bindings go on the outermost node of
// the app's own layout, inside the toasts.
func (m *model) layout() bloom.Child {
	status := fmt.Sprintf(
		" focus: %s · in the form: %v · dialogs open: %d · saved %d times",
		m.focus.Current(), m.form.Focused(), m.dialogs(), m.saved,
	)

	base := bloom.Column(
		bloom.Fill(bloom.Centered(bloom.Row(bloom.Fixed(60, m.form)))),
		bloom.Fixed(1, bloom.Text(status).Style(m.st.statusBar)),
	)
	page := bloom.Overlay(m.overwrite.Attach(m.confirm.Attach(base))).
		Keys(key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }))
	return m.toasts.Attach(page)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
