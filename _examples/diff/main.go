// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command diff reviews changes with the diff petal.
//
//	diff [patch]
//	diff before after
//
// Without arguments, it shows what changed in a small server. With one, it reads a patch, for
// example of git diff, and with two, it compares two files. Staging and reverting only
// change what's on screen, and never a file.
//
// Keys: n and N go from hunk to hunk, s stages one, r reverts it, and ctrl+z brings it back.
// v puts the texts side by side or in one column, o draws bars in place of the fills, e shows
// the lines around a hunk, and enter folds it. The mouse does all of it too. ? lists every
// key, and q quits.
package main

import (
	"fmt"
	"os"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys.
var (
	look = key.Register(key.New("app.look", "bars", "o"))
	undo = key.Register(key.New("app.undo", "undo", "ctrl+z").WithSecondary())
	quit = key.Register(key.New("app.quit", "quit", "q", "ctrl+c").WithPriority().WithOrder(1))
)

// hunk tells the hunks apart: it's the file, and the first line before the change, which
// stays the same as others are reverted.
type hunk struct {
	file string
	line int
}

// revert is what was shown before a hunk was reverted.
type revert struct {
	files []diff.File
	at    diff.At
}

type model struct {
	ui     *bloom.Root
	focus  bloom.Focus
	bar    *help.Bar
	help   *help.Overlay
	view   *diff.View
	look   diff.Look
	undo   []revert
	staged map[hunk]bool
}

func newModel(files []diff.File) *model {
	m := &model{staged: map[hunk]bool{}}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus), bloom.WithClipboard(clip.Write), bloom.WithTooltips(bloom.Tooltips{}),
	)
	m.bar, m.help = help.NewBar(m.ui), help.NewOverlay(m.ui)
	stage := diff.Stage()
	stage.Label = func(at diff.At) string {
		if m.staged[m.id(at)] {
			return "unstage"
		}
		return "stage"
	}
	m.view = diff.New(files...).Boxed(true).Highlighter(lang.For).Actions(stage, diff.Revert()).
		Badge(m.badge).FocusFrom(&m.focus)
	m.focus.Set(m.view.ID())
	m.count()
	return m
}

func (m *model) id(at diff.At) hunk {
	f, h, _ := m.view.Hunk(at)
	return hunk{f.Name(), h.Old}
}

// badge marks the hunks that are staged.
func (m *model) badge(at diff.At) bloom.Child {
	if at.Hunk < 0 || !m.staged[m.id(at)] {
		return nil
	}
	return feedback.NewBadge("staged").Tone(style.Success)
}

// count says how many hunks are staged.
func (m *model) count() {
	staged, all := 0, 0
	for i, f := range m.view.Files() {
		for h := range f.Hunks {
			all++
			if m.staged[m.id(diff.At{File: i, Hunk: h})] {
				staged++
			}
		}
	}
	m.view.Title("Changes").Info(fmt.Sprintf("%d of %d hunks staged", staged, all))
}

// act does what a button of a hunk says.
func (m *model) act(msg diff.ActionMsg) {
	switch msg.Action {
	case "diff.stage":
		id := m.id(msg.At)
		m.staged[id] = !m.staged[id]
	case "diff.revert":
		files := m.view.Files()
		m.undo = append(m.undo, revert{slices.Clone(files), msg.At})
		files[msg.At.File] = files[msg.At.File].Revert(msg.At.Hunk)
		if len(files[msg.At.File].Hunks) == 0 {
			files = slices.Delete(files, msg.At.File, msg.At.File+1)
		}
		m.view.SetFiles(files...)
	}
	m.count()
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.view.Init()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	if msg, ok := msg.(diff.ActionMsg); ok {
		m.act(msg)
	}
	more, _ := m.view.Update(msg)
	return m, tea.Batch(cmd, more)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	return m.help.Attach(bloom.Box(t.Fill().Padding(0, 1), bloom.Column(
		bloom.Fill(m.view),
		bloom.Fixed(1, m.bar),
	)).Keys(
		key.Do(look, func() tea.Cmd {
			m.look = diff.Bars - m.look
			m.view.Look(m.look)
			return nil
		}),
		key.Do(undo, func() tea.Cmd {
			last := m.undo[len(m.undo)-1]
			m.undo = m.undo[:len(m.undo)-1]
			m.view.SetFiles(last.files...).Go(last.at)
			m.count()
			return nil
		}).When(func() bool { return len(m.undo) > 0 }),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	))
}

// open returns what the arguments name.
func open(args []string) ([]diff.File, error) {
	if len(args) == 0 {
		return samples(), nil
	}
	var texts []string
	for _, name := range args {
		data, err := os.ReadFile(name) //nolint:gosec // the user names the files
		if err != nil {
			return nil, err
		}
		texts = append(texts, string(data))
	}
	if len(args) == 1 {
		return diff.Parse(texts[0])
	}
	return []diff.File{diff.Compare(args[0], args[1], texts[0], texts[1])}, nil
}

func main() {
	files, err := open(os.Args[1:])
	if err == nil {
		_, err = tea.NewProgram(newModel(files)).Run()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
