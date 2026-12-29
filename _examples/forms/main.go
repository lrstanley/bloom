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
// Saving asks for confirmation in a modal dialog. If a profile was saved
// before, a second dialog is stacked on top and asks again. Each dialog is a
// focus scope: tab only moves between its buttons, and closing it gives the
// focus back to where it was. The top dialog recolors everything beneath it,
// as vex does, and the second one springs into place.
//
// The combo keeps its menu in a layer of its own layout, so the program never
// gathers the menu into its overlay. The dialogs' buttons are the control
// petal's, which handle enter, space, and clicks themselves, and flash when
// pressed.
//
// Keys: tab and shift+tab move focus, enter goes to the next input, and ctrl+s
// saves from any of them. Typing edits the focused input, and enter or space
// presses the focused button. Up and down move through the
// suggested languages, enter or a click picks one, and tab takes the ghost
// text. Esc closes the top dialog, and ctrl+c quits. A click outside a
// dialog closes it.
//
// Each key is a binding with an ID, on the node it belongs to. The app's are
// in keys.go, and go on the outermost node and the dialogs. The petals' own
// are on their fields and buttons. The styles are made from a bloom/style
// theme in styles.go.
package main

import (
	"fmt"
	"math"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback/toast"
	"bloomfx.dev/petals/form"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The IDs of the form's inputs and of the dialogs' buttons, which can take
// focus. A button shows its ID as its label.
const (
	fieldName     bloom.ID = "name"
	fieldEmail    bloom.ID = "email"
	fieldLanguage bloom.ID = "language"

	buttonCancel    bloom.ID = "cancel"
	buttonConfirm   bloom.ID = "confirm"
	buttonBack      bloom.ID = "back"
	buttonOverwrite bloom.ID = "overwrite"
)

// formProfile is the ID of the form. Its own buttons have IDs made from it.
const formProfile bloom.ID = "profile"

// The IDs of the focus scopes, which are never shown. The confirm and
// overwrite dialogs share a name with one of their buttons, and NewID keeps
// the IDs distinct.
var (
	scopeConfirm   = bloom.NewID("confirm")
	scopeOverwrite = bloom.NewID("overwrite")
)

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys

	form    *form.Form
	profile profile
	toasts  *toast.Stack
	buttons struct{ cancel, confirm, back, overwrite *control.Button } // the dialogs'

	focus bloom.Focus
	saved int

	confirm   anim.Presence
	overwrite anim.Presence // fades the overwrite dialog and its backdrop
	drop      anim.Presence // moves the overwrite dialog into place with a spring, which overshoots
}

func newModel() *model {
	m := &model{
		st:        newStyles(theme.New(tint.TintRosePine, colorprofile.TrueColor)),
		keys:      defaultKeys(),
		confirm:   anim.NewPresence(anim.Duration(200 * time.Millisecond)),
		overwrite: anim.NewPresence(anim.Duration(200 * time.Millisecond)),
		drop:      anim.NewPresence(anim.Spring(9, 0.35)),
	}
	// A click moves the focus before the handler of the clicked node runs.
	// Tab moves it only if no binding in the layout takes the key first.
	m.ui = bloom.New(bloom.WithTheme(m.st.theme), bloom.WithFocus(&m.focus))
	m.form = newForm(&m.profile, &m.focus, m.askToSave)
	// In each dialog, esc belongs to the button that backs out, and is shown
	// on it.
	m.buttons.cancel = newButton(style.Neutral, &m.focus, buttonCancel, m.closeTop).Key(m.keys.Close)
	m.buttons.confirm = newButton(style.Primary, &m.focus, buttonConfirm, m.confirmSave)
	m.buttons.back = newButton(style.Neutral, &m.focus, buttonBack, m.closeTop).Key(m.keys.Close)
	m.buttons.overwrite = newButton(style.Danger, &m.focus, buttonOverwrite, m.save)
	m.toasts = toast.New(m.ui).Durations(toast.Durations{Default: 2 * time.Second})
	m.focus.Set(fieldName)
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	// The form gives each message to its inputs, and notices what the keys handled
	// above changed.
	fcmd, _ := m.form.Update(msg, m.ui.Frame())
	tcmd, _ := m.toasts.Update(msg)
	cmds = append(cmds, fcmd, tcmd, anim.Update(msg, &m.confirm, &m.overwrite, &m.drop))
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

// askToSave opens the dialog that confirms saving.
func (m *model) askToSave() tea.Cmd {
	m.focus.Push(scopeConfirm)
	m.focus.Set(buttonConfirm)
	return m.confirm.Show()
}

// confirmSave saves the profile. If a profile was saved before, it instead
// opens a second dialog on top, which asks whether to overwrite it.
func (m *model) confirmSave() tea.Cmd {
	if m.saved == 0 {
		return m.save()
	}
	m.focus.Push(scopeOverwrite)
	m.focus.Set(buttonBack)
	return tea.Batch(m.overwrite.Show(), m.drop.Show())
}

// closeTop closes the topmost dialog, and gives the focus back to where
// it was.
func (m *model) closeTop() tea.Cmd {
	switch m.focus.Scope() {
	case scopeOverwrite:
		m.focus.Pop()
		return tea.Batch(m.overwrite.Hide(), m.drop.Hide())
	case scopeConfirm:
		m.focus.Pop()
		return m.confirm.Hide()
	}
	return nil
}

func (m *model) save() tea.Cmd {
	m.saved++
	return tea.Batch(m.closeTop(), m.closeTop(), m.toasts.Show(toast.Success("Profile saved")))
}

func (m *model) dialogs() int {
	n := 0
	if m.confirm.Shown() {
		n++
	}
	if m.overwrite.Shown() {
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
	page := bloom.Overlay(base, m.layers()...).Keys(key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }))
	return m.toasts.Attach(page)
}

// layers returns the dialogs. Each one is a modal layer, which stops
// keys from going further, so esc is a key of a button in each dialog.
// The language's menu isn't here, because it is a layer in the combo's
// own layout.
func (m *model) layers() []bloom.LayerNode {
	who := fmt.Sprintf("%s <%s>, %s", m.profile.name, m.profile.email, m.profile.language)
	confirmBody := bloom.Column(
		bloom.Text("Save profile?").Style(m.st.heading),
		bloom.Text(who),
		bloom.Fixed(1, nil),
		bloom.Row(bloom.Space(), m.buttons.cancel, m.buttons.confirm).Gap(2),
	)

	confirm := bloom.Layer(bloom.Box(m.st.dialog, confirmBody)).
		ID(scopeConfirm).
		Modal().
		On(on.ClickOutside(m.closeTop)).
		Backdrop(m.st.backdrop).
		Shadow(1, 1, fx.Dim{Amount: 0.7}).
		Presence(m.confirm, fx.Fade{}, fx.Slide{From: fx.Bottom})

	// The spring overshoots 1, which bounces the dialog past its place. The
	// spring only moves the dialog. The dialog's fade and backdrop follow a
	// separate, eased presence.
	drop := int(math.Round((1 - m.drop.Float()) * -10))
	overwriteBody := bloom.Column(
		bloom.Text("Overwrite the saved profile?").Style(m.st.headingWarn),
		bloom.Text(fmt.Sprintf("It was saved %d time(s) before.", m.saved)),
		bloom.Fixed(1, nil),
		bloom.Row(bloom.Space(), m.buttons.back, m.buttons.overwrite).Gap(2),
	)
	overwrite := bloom.Layer(bloom.Box(m.st.danger, overwriteBody)).
		ID(scopeOverwrite).
		Modal().
		On(on.ClickOutside(m.closeTop)).
		Offset(0, drop).
		Backdrop(m.st.backdrop).
		Shadow(2, 1, fx.Dim{Amount: 0.7}).
		Presence(m.overwrite, fx.Fade{})

	return []bloom.LayerNode{confirm, overwrite}
}

// newButton returns a button with ID id, which is also its label. It shares
// focus, and runs press when pressed. tone is neutral for a button such as
// cancel, primary for the main action of the form or dialog, and danger for
// the button that overwrites.
func newButton(tone style.Tone, focus *bloom.Focus, id bloom.ID, press func() tea.Cmd) *control.Button {
	return control.NewButton(string(id)).SetID(id).Tone(tone).FocusFrom(focus).OnPress(press)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
