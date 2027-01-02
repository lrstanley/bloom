// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command menubar is a small notes editor with a menu bar, whose View menu
// changes the colors, and the look of the bar itself.
//
// The menus are made from the program's state, so Undo is dimmed until there is
// something to undo. The bar binds the shortcuts beside the items, so the
// program doesn't.
//
// Keys: f10, or a tap of alt in a terminal that reports it, goes to the bar.
// Alt+f, alt+e, alt+v and alt+h open a menu from anywhere, and then an
// underlined letter picks an item. Left and right switch menus, and go in and
// out of submenus. Esc closes the menu, and then leaves the bar. F1 lists every
// key, and ctrl+c quits.
package main

import (
	"fmt"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/nav"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the shortcuts of the menus' items. Undo, Redo, Cut and Select all
// have those of the text area.
type keys struct {
	New, Save, Quit, Numbers, Wrap, Help key.Binding
}

func defaultKeys() keys {
	return keys{
		New:     key.New("file.new", "new", "ctrl+n"),
		Save:    key.New("file.save", "save", "ctrl+s"),
		Quit:    key.New("app.quit", "quit", "ctrl+c").WithPriority(),
		Numbers: key.New("view.numbers", "line numbers", "ctrl+l"),
		Wrap:    key.New("view.wrap", "wrap lines", "alt+z"),
		Help:    key.New("help.keys", "every key", "f1"),
	}
}

var _ = key.Register(defaultKeys())

const notes = `Watering

Ferns want water every other day, and the light of a north window.
Succulents want neither.

Ask next door about the hose.`

// tints are the themes to choose from.
var tints = []struct {
	name string
	tint *tint.Tint
}{
	{"Tokyo Night", tint.TintTokyoNight},
	{"Catppuccin Latte", tint.TintCatppuccinLatte},
	{"Gruvbox Dark", tint.TintGruvboxDark},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	keys  keys

	bar    *menu.MenuBar
	text   *input.Area
	status *nav.StatusBar
	help   *help.Overlay

	saved         string // the text as it was last saved
	numbers, wrap bool
	tint          int // the theme in tints
	look          menu.MenuBarLook
}

func newModel() *model {
	m := &model{keys: defaultKeys(), saved: notes, wrap: true}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tints[0].tint, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{}),
	)
	m.text = input.NewArea().FocusFrom(&m.focus).Look(input.Inline).SetValue(notes)
	m.focus.Set(m.text.ID())
	m.status = nav.NewStatusBar()

	// The menu has the key that opens this.
	hk := help.DefaultKeyMap()
	hk.Toggle = key.Binding{}
	m.help = help.NewOverlay(m.ui).KeyMap(hk)

	m.bar = menu.NewMenuBar().FocusFrom(&m.focus).ItemsFunc(m.menus).Shortcuts(true)
	return m
}

// menus returns the titles of the bar and their menus, for the state that the
// program is in now.
func (m *model) menus() []menu.Item {
	edit, ek := m.text.Editor(), m.text.Editor().Keys()
	_, _, selected := edit.Selection()
	return []menu.Item{
		{Label: "File", Items: []menu.Item{
			{Label: "New", Binding: m.keys.New, Run: do(func() { m.saved = ""; m.text.SetValue("") })},
			only(m.dirty(), "saved", menu.Item{Label: "Save", Binding: m.keys.Save, Run: do(func() { m.saved = m.text.Value() })}),
			menu.Separator(),
			{Label: "Quit", Binding: m.keys.Quit, Run: func() tea.Cmd { return tea.Quit }},
		}},
		{Label: "Edit", Items: []menu.Item{
			only(edit.CanUndo(), "no edits", menu.Item{Label: "Undo", Binding: ek.Undo, Run: do(func() { edit.Undo() })}),
			only(edit.CanRedo(), "nothing undone", menu.Item{Label: "Redo", Binding: ek.Redo, Run: do(func() { edit.Redo() })}),
			menu.Separator(),
			only(selected, "nothing selected", menu.Item{Label: "Cut", Mnemonic: "t", Binding: ek.Cut, Run: edit.Cut}),
			{Label: "Select all", Mnemonic: "a", Binding: ek.SelectAll, Run: do(edit.SelectAll)},
		}},
		{Label: "View", Items: []menu.Item{
			{Label: "Line numbers", Kind: menu.Check, On: m.numbers, Binding: m.keys.Numbers, Run: do(func() {
				m.numbers = !m.numbers
				m.text.LineNumbers(m.numbers)
			})},
			{Label: "Wrap lines", Kind: menu.Check, On: m.wrap, Binding: m.keys.Wrap, Run: do(func() {
				m.wrap = !m.wrap
				m.text.Wrap(map[bool]bloom.WrapMode{true: bloom.WrapWords, false: bloom.WrapNone}[m.wrap])
			})},
			menu.Separator(),
			{Label: "Theme", Items: m.themes()},
			{Label: "Menu bar", Items: []menu.Item{
				m.lookItem("Flat", menu.MenuBarFlat),
				m.lookItem("Reverse video", menu.MenuBarInverted),
			}},
		}},
		{Label: "Help", Items: []menu.Item{
			{Label: "Every key", Binding: m.keys.Help, Run: m.help.Open},
			{Label: "Check for updates", Status: feedback.Denied, Why: "offline"},
		}},
	}
}

func (m *model) themes() []menu.Item {
	items := make([]menu.Item, len(tints))
	for i, t := range tints {
		items[i] = menu.Item{Label: t.name, Kind: menu.Radio, On: m.tint == i, Run: func() tea.Cmd {
			m.tint = i
			return m.ui.FadeTheme(theme.New(t.tint, colorprofile.TrueColor))
		}}
	}
	return items
}

func (m *model) lookItem(label string, l menu.MenuBarLook) menu.Item {
	return menu.Item{Label: label, Kind: menu.Radio, On: m.look == l, Run: do(func() {
		m.look = l
		m.bar.Look(l)
	})}
}

// do returns an [menu.Item.Run] that calls fn, and has nothing more to run.
func do(fn func()) func() tea.Cmd {
	return func() tea.Cmd { fn(); return nil }
}

// only returns it, dimmed and with the reason why beside it unless ok.
func only(ok bool, why string, it menu.Item) menu.Item {
	if !ok {
		it.Status, it.Why = feedback.Unavailable, why
	}
	return it
}

func (m *model) dirty() bool { return m.text.Value() != m.saved }

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	// The petals need every message too.
	f := m.ui.Frame()
	bar, _ := m.bar.Update(msg, f)
	text, _ := m.text.Update(msg, f)
	keys, _ := m.help.Update(msg, f)
	return m, tea.Batch(cmd, bar, text, keys)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	// A terminal reports a tap of alt only if it's asked to, and then reports
	// text as keys too. One that can't ignores this, and has f10.
	v.KeyboardEnhancements.ReportEventTypes = true
	v.KeyboardEnhancements.ReportAllKeysAsEscapeCodes = true
	v.KeyboardEnhancements.ReportAssociatedText = true
	return v
}

func (m *model) layout() bloom.Child {
	name := "notes.md"
	if m.dirty() {
		name += " •"
	}
	at := m.text.Editor().Cursor()
	m.status.
		Left(nav.Segment{Text: fmt.Sprintf("%d words", len(strings.Fields(m.text.Value())))}).
		Right(nav.Segment{Text: fmt.Sprintf("Ln %d, Col %d", at.Line+1, at.Col+1)},
			nav.Segment{Text: "f10 menu", Tone: style.Primary, OnClick: m.bar.Activate})
	return m.help.Attach(bloom.Column(
		bloom.Auto(m.bar.End(name)),
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), m.text)),
		bloom.Auto(m.status),
	))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
