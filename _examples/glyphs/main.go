// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command glyphs is a tour of the glyph picker petal, in its three looks:
//
//   - Characters has the symbols of Unicode in their blocks, with the name, the code
//     point and the width of the one under the cursor.
//   - Icons is a set of the program's own, with a name beside each. They're found by
//     keywords too, such as "bug" for the one of an error.
//   - The button at the end of the message opens the emoji in a popover, ready to
//     search. It closes with the pick. t goes to the next skin tone.
//
// Each of them inserts what's picked into the message, where the caret is.
//
// Keys: tab and shift+tab move the focus, the arrows (or h, j, k and l) move over the
// glyphs, [ and ] go from block to block, / searches by name, enter inserts, y copies,
// and ctrl+c quits. A click inserts too.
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
	"bloomfx.dev/petals/media/glyphs"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// quit is a priority binding on a chord, which works while typing.
var quit = key.Register(key.New("app.quit", "quit", "ctrl+c").WithPriority())

// icons are the program's own glyphs.
var icons = glyphs.Set{Name: "Icons", Glyphs: []glyphs.Glyph{
	{Text: "✓", Name: "check", Keywords: "done ok success"},
	{Text: "✗", Name: "cross", Keywords: "error bug failed"},
	{Text: "▲", Name: "warning", Keywords: "alert degraded"},
	{Text: "●", Name: "online", Keywords: "dot running"},
	{Text: "○", Name: "offline", Keywords: "circle stopped"},
	{Text: "◌", Name: "pending", Keywords: "wait restarting"},
	{Text: "★", Name: "star", Keywords: "favorite"},
	{Text: "⚑", Name: "flag", Keywords: "report milestone"},
	{Text: "⌕", Name: "search", Keywords: "find"},
	{Text: "⚙", Name: "settings", Keywords: "gear preferences"},
	{Text: "↻", Name: "refresh", Keywords: "reload retry"},
	{Text: "⏎", Name: "enter", Keywords: "return key"},
}}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme

	message           *input.Text
	characters, icons *glyphs.Model
	emoji             *glyphs.Model // in the popover
	popover           *overlay.Popover
	open              *control.Button
	bar               *help.Bar
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t}
	m.ui = bloom.New(
		bloom.WithTheme(t), bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	m.message = input.NewText().SetID("message").Look(input.Boxed).Label("Message").
		SetValue("deploy ").FocusFrom(&m.focus)

	km := glyphs.DefaultRowKeyMap()
	km.Activate.Label = "insert"
	picker := func(id bloom.ID, sets ...glyphs.Set) *glyphs.Model {
		return glyphs.New(sets...).SetID(id).RowKeyMap(km).FocusFrom(&m.focus).
			OnMove(func(glyphs.Event) tea.Cmd { return nil }).
			OnTone(func(glyphs.Tone) tea.Cmd { return nil }) // a program would save it
	}
	m.characters = picker("characters", glyphs.Symbols()...).Title("Characters").Boxed(true).OnPick(m.insert)
	m.icons = picker("icons", icons).Title("Icons").Boxed(true).Look(glyphs.Named).NameWidth(14).OnPick(m.insert)
	m.emoji = picker("emoji", glyphs.Emoji()...).Look(glyphs.Compact).OnlyMatches(true).
		OnPick(func(e glyphs.Event) tea.Cmd {
			// Closing gives the focus back to the message.
			return tea.Sequence(m.popover.Close(), glyphs.Insert(e.Glyph))
		})
	m.popover = overlay.NewPopover().Focus(&m.focus).Side(bloom.Bottom, bloom.End).
		OnOpen(func() tea.Cmd { m.emoji.ClearFilter().OpenFilter(); return nil })
	m.open = control.NewButton("☺").Variant(style.Soft).FocusFrom(&m.focus).OnPress(func() tea.Cmd {
		m.message.Focus() // it gets the focus back from the popover
		return m.popover.Toggle()
	})
	m.bar = help.NewBar(m.ui)
	m.characters.Focus()
	return m
}

// insert inserts a glyph into the message, and leaves the focus there.
func (m *model) insert(e glyphs.Event) tea.Cmd {
	return tea.Batch(m.message.Focus(), glyphs.Insert(e.Glyph))
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, p := range []interface {
		Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
	}{m.message, m.characters, m.icons, m.emoji, m.popover} {
		cmd, _ := p.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "glyphs"
	return v
}

func (m *model) layout() bloom.Child {
	emoji := bloom.Column(bloom.Fixed(12, bloom.Row(bloom.Fixed(50, m.emoji))))
	return bloom.Box(m.theme.Fill(), bloom.Column(
		bloom.Auto(bloom.Row(
			bloom.Fill(m.message),
			bloom.Auto(m.popover.Attach(m.open, emoji)).Align(bloom.Center),
		).Gap(1)),
		bloom.Fill(bloom.Row(bloom.Fill(m.characters).Min(24), bloom.Fixed(36, m.icons).Collapsible(1))),
		bloom.Fixed(1, m.bar),
	)).ID("app").Keys(key.Do(quit, func() tea.Cmd { return tea.Quit }))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
