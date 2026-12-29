// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command keymap is a tour of bloom/key, where every key is a binding with
// an ID, put on the node it belongs to.
//
// Each component declares its own bindings in its own file: the file list
// (files.go) and the filter (filter.go). The dialog that confirms opening
// a file is the overlay petal's, which has bindings of its own.
// The app's bindings are on the root, in this file. Root.Update gives a key
// press to the focused node, then to the nodes around it. The panel on the
// right (help.go) is made from Root.Bindings, so it always shows what works
// now, by scope, and changes as the focus moves.
//
// The filter captures text, so typing "q" there types it rather than
// quitting. ctrl+c is a priority binding, so it still quits. "g g" and
// "space f" are sequences. The footer shows the keys pressed so far, and the
// help petal's which-key lists what comes next once a sequence is waiting.
//
// ctrl+k swaps in a keymap that rebinds keys by ID, as one from a config
// file would, and every component follows it. ctrl+g changes the glyphs keys
// are written in, for the whole program. ctrl+l changes how keys are drawn:
// as keycaps, in brackets, or bare.
package main

import (
	"fmt"
	"os"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
)

// The IDs of the nodes that keys go to.
const (
	paneFiles  bloom.ID = "files"
	paneFilter bloom.ID = "filter"
	dialogOpen bloom.ID = "confirm"
)

// appKeys are the app's own bindings. They go on the outermost node, so they
// work wherever the focus is, unless a node inside takes the key first.
type appKeys struct {
	Quit, Exit, Glyphs, Kbd, Keymap, Find, Files key.Binding
}

func defaultAppKeys() appKeys {
	return appKeys{
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
		Glyphs: key.New("app.glyphs", "glyphs", "ctrl+g").WithPriority(),
		Kbd:    key.New("app.kbd", "key style", "ctrl+l").WithPriority(),
		Keymap: key.New("app.keymap", "keymap", "ctrl+k").WithPriority(),
		Find:   key.New("app.find", "filter", "space f", "/"),
		Files:  key.New("app.files", "files", "space e"),
	}
}

// confirm opens the file that the dialog asks about.
var confirm = key.Register(key.New("confirm.yes", "open", "y"))

var _ = key.Register(defaultAppKeys())

// keymaps are the keymaps a user could have, by binding ID, as a config file
// would hold them. The second one is like emacs. One keymap can have IDs
// from any of the components.
var keymaps = []struct {
	name      string
	overrides map[string][]string
}{
	{name: "defaults"},
	{name: "emacs", overrides: map[string][]string{
		"files.up":     {"ctrl+p", "up"},
		"files.down":   {"ctrl+n", "down"},
		"files.top":    {"alt+<", "home"},
		"files.bottom": {"alt+>", "end"},
		"app.quit":     {"ctrl+x ctrl+c"},
		"app.find":     {"ctrl+s"},
		"app.files":    {"ctrl+x d"},
	}},
}

var glyphSets = []struct {
	name string
	g    key.GlyphSet
}{
	{"text", key.Text},
	{"symbols", key.Symbols},
	{"compact", key.Compact},
}

var startFiles = []string{
	"README.md", "go.mod", "bloom.go", "focus.go", "keys.go",
	"layer.go", "mouse.go", "root.go", "text.go", "viewport.go",
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	km    *key.Map
	look  *look
	keys  appKeys

	keymap, glyphs int
	status         string

	files  *fileList
	filter *input.Text
	dialog *overlay.Dialog // asks whether to open asked
	asked  string
	help   *helpPanel
	which  *help.WhichKey
}

func newModel() *model {
	m := &model{
		km:     &key.Map{},
		look:   newLook(),
		keys:   defaultAppKeys(),
		status: "tab moves the focus · the panel shows what works now",
	}
	m.ui = bloom.New(bloom.WithTheme(m.look.theme), bloom.WithFocus(&m.focus), bloom.WithKeymap(m.km))
	m.files = newFileList(paneFiles, m.look, &m.focus, startFiles)
	m.filter = newFilter(paneFilter, &m.focus, m.files.SetQuery)
	m.dialog = overlay.NewDialog(m.ui, "").SetID(dialogOpen).Rebind(m.km).Focus(&m.focus).
		Action("Open", confirm, func(overlay.AnswerMsg) tea.Cmd { m.status = "opened " + m.asked; return nil }).
		OnCancel(func() tea.Cmd { m.status = "didn't open " + m.asked; return nil }).
		// Leave the panel in sight, which lists the dialog's keys.
		Decorate(func(l bloom.LayerNode) bloom.LayerNode { return l.Anchor(bloom.Start, bloom.End).Margin(2) })
	m.help = &helpPanel{ui: m.ui, look: m.look}
	// The which-key goes in the corner, and draws keys the way the rest of
	// the app does.
	m.which = help.NewWhichKey(m.ui).StylesFunc(func(sc style.Scope) help.WhichKeyStyles {
		st := help.WhichKeyStylesFor(sc, help.Popup)
		st.Hints.Kbd = m.look.keys(m.look.theme.On(style.Overlay), style.Idle)
		return st
	})
	m.focus.Set(paneFiles)
	key.SetGlyphs(glyphSets[m.glyphs].g)
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	// Pass every message to the filter too, so that it gets pasted text
	// while it has focus.
	fcmd, _ := m.filter.Update(msg, m.ui.Frame())
	dcmd, _ := m.dialog.Update(msg, m.ui.Frame())
	switch msg := msg.(type) {
	// These are the messages the components send to the app.
	case filterDoneMsg:
		m.focus.Set(paneFiles)
	case openMsg:
		m.asked = msg.name
		cmd = tea.Batch(cmd, m.dialog.Title("Open "+msg.name+"?").Open())
	case statusMsg:
		m.status = string(msg)
	}
	return m, tea.Batch(cmd, fcmd, dcmd)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "bloom/key"
	return v
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func (m *model) cycleKeymap() tea.Cmd {
	m.keymap = (m.keymap + 1) % len(keymaps)
	// One call to Set rebinds the bindings whose IDs it lists, in
	// every component.
	if err := m.km.Set(keymaps[m.keymap].overrides); err != nil {
		m.status = err.Error()
		return nil
	}
	m.status = "keymap: " + keymaps[m.keymap].name
	return nil
}

func (m *model) cycleGlyphs() tea.Cmd {
	m.glyphs = (m.glyphs + 1) % len(glyphSets)
	key.SetGlyphs(glyphSets[m.glyphs].g)
	return nil
}

func (m *model) cycleKbd() tea.Cmd {
	m.look.kbd = (m.look.kbd + 1) % len(kbdLooks)
	return nil
}

func (m *model) handlers() []key.Handler {
	focus := func(id bloom.ID) func() tea.Cmd {
		return func() tea.Cmd { m.focus.Set(id); return nil }
	}
	return []key.Handler{
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Exit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Find, focus(paneFilter)),
		key.Do(m.keys.Files, focus(paneFiles)),
		key.Do(m.keys.Keymap, m.cycleKeymap),
		key.Do(m.keys.Glyphs, m.cycleGlyphs),
		key.Do(m.keys.Kbd, m.cycleKbd),
	}
}

// layout places a header, the filter and the files beside the help panel,
// and a footer, with the dialog and the which-key over them. The app's
// bindings go on the outermost node.
func (m *model) layout() bloom.Child {
	t := m.look.theme
	setting := func(name, value string) bloom.Child {
		return bloom.Row(bloom.Text(name+" ").Style(t.Muted()), bloom.Text(value).Style(t.Heading()))
	}
	head := bloom.Row(
		feedback.NewBadge("bloom/key").Tone(style.Primary).Variant(style.Solid),
		setting("keymap", keymaps[m.keymap].name),
		setting("glyphs", glyphSets[m.glyphs].name),
		setting("keys", kbdLooks[m.look.kbd].name),
	).Gap(3)

	footer := bloom.Text(m.status).Style(t.Subtle())
	if p := m.ui.Pending(); p != "" {
		// Show the keys of the sequence pressed so far.
		footer = bloom.Text("keys: " + key.Format(p) + " …").Style(t.ToneText(style.Warning).Bold(true))
	}

	page := bloom.Box(t.Fill().Padding(1, 2), bloom.Column(
		bloom.Fixed(1, head),
		bloom.Fixed(1, nil),
		bloom.Fill(bloom.Row(
			bloom.Fixed(30, bloom.Column(m.filter, bloom.Fixed(1, nil), bloom.Fill(m.files))),
			bloom.Fill(m.help),
		).Gap(2)),
		bloom.Fixed(1, nil),
		bloom.Fixed(1, footer),
	))

	app := bloom.Overlay(m.dialog.Attach(page)).ID("app").Keys(m.handlers()...)
	return m.which.Attach(app)
}
