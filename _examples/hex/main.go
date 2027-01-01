// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command hex looks into a file with the hex petal.
//
//	hex [file]
//
// Without a file, it shows a small program for Linux. The parts of a program stand out.
//
// Keys: the arrows move the cursor, and with shift they select. tab goes to the characters. /
// finds bytes or text, ] and [ go from part to part, and i shows what the bytes at the cursor
// are as numbers, with e for their order. w groups the bytes, b writes them in binary, and o
// colors them by kind. The mouse moves the cursor and selects too. ? lists every key, and q
// quits.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/content/hex"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys.
var (
	look = key.Register(key.New("app.look", "colors", "o"))
	quit = key.Register(key.New("app.quit", "quit", "q", "ctrl+c").WithPriority().WithOrder(1))
)

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	bar   *help.Bar
	help  *help.Overlay
	view  *hex.View
	look  hex.Look
}

func newModel(name string, data []byte, parts []hex.Range) *model {
	m := &model{}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus), bloom.WithClipboard(clip.Write), bloom.WithTooltips(bloom.Tooltips{}),
	)
	m.bar, m.help = help.NewBar(m.ui), help.NewOverlay(m.ui)
	m.view = hex.New(data).Title(name).Ranges(parts...).
		Boxed(true).Ruler(true).Inspect(true).FocusFrom(&m.focus)
	m.focus.Set(m.view.ID())
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	more, _ := m.view.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, more)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	return m.help.Attach(bloom.Box(m.ui.Theme().Fill().Padding(0, 1), bloom.Column(
		bloom.Fill(m.view),
		bloom.Fixed(1, m.bar),
	)).Keys(
		key.Do(look, func() tea.Cmd {
			m.look = hex.Colored - m.look
			m.view.Look(m.look)
			return nil
		}),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	))
}

func main() {
	name := "hello"
	data, parts := sample()
	if len(os.Args) > 1 {
		var err error
		if data, err = os.ReadFile(os.Args[1]); err != nil { //nolint:gosec // the user names the file
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		name, parts = filepath.Base(os.Args[1]), sections(data)
	}
	if _, err := tea.NewProgram(newModel(name, data, parts)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
