// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command mouse is a file browser that shows mouse handlers put on the nodes
// they are about, with no IDs needed to tell events apart.
//
// Files light up under the pointer with a hover style, which keeps no state
// in the model. A click selects a file, and a double click opens it. The
// wheel scrolls the open file. The one-cell divider between the panes can be
// dragged, and keeps following the drag after the pointer leaves it.
//
// The file's text is selectable. Dragging over it selects text only inside
// the reader, including lines scrolled out of sight, and ctrl+c copies the
// selection. Wheel and motion events are throttled with bloom.ThrottleMouse.
//
// The styles are made from a bloom/style theme in styles.go. The keys are
// bindings in keys.go. They go on the outermost node, and Root.Update routes
// keys to them.
//
// Keys: ctrl+c copies the selection, or quits when there is none; esc clears
// the selection; q quits. Everything else is the mouse.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

var files = []string{"main.go", "model.go", "view.go", "update.go", "styles.go", "keys.go"}

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys

	reader   reader
	split    int // the sidebar's width, set by dragging the divider
	selected int
	status   string
}

func newModel() *model {
	m := &model{
		st:     newStyles(theme.New(tint.TintCatppuccinMocha, colorprofile.TrueColor)),
		keys:   defaultKeys(),
		split:  22,
		status: "hover, click, or double click a file; drag the divider or over the text",
	}
	m.ui = bloom.New(bloom.WithTheme(m.st.theme), bloom.WithClipboard(clip.Write))
	m.reader = reader{st: m.st, buf: bloom.NewBuffer("double click a file to open it")}
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	switch msg := msg.(type) {
	case bloom.SelectionMsg:
		m.status = fmt.Sprintf("selected %d lines; %s to %s", strings.Count(msg.Text, "\n")+1, m.keys.Copy.HelpKey(), m.keys.Copy.Label)
	case bloom.CopyMsg:
		m.status = fmt.Sprintf("copied %d characters", len(msg.Text))
		if msg.Err != nil {
			m.status = "copied with OSC 52 only: " + msg.Err.Error()
		}
	}
	return m, cmd
}

// hasSelection reports whether any text is selected. Some bindings work only
// while it is.
func (m *model) hasSelection() bool {
	_, ok := m.ui.Selection()
	return ok
}

// handlers returns the handlers of the app's bindings. Copy and Quit
// share ctrl+c. Copy comes first, and takes the key only while there is
// a selection.
func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(m.keys.Copy, m.ui.CopySelection).When(m.hasSelection),
		key.Do(m.keys.Clear, func() tea.Cmd { m.ui.ClearSelection(); return nil }).When(m.hasSelection),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

func (m *model) View() tea.View {
	// Place the file list, the divider, and the reader side by side, above
	// the status line.
	return m.ui.View(bloom.Column(
		bloom.Fill(bloom.Row(
			bloom.Fixed(m.split, bloom.Box(m.st.panel, m.fileList())),
			bloom.Fixed(1, m.divider()),
			bloom.Fill(bloom.Box(m.st.panel, &m.reader)),
		)),
		bloom.Text(" "+m.status).Style(m.st.status).Truncate(),
	).Keys(m.handlers()...))
}

// fileList returns a row for each file. The row under the pointer lights up.
func (m *model) fileList() bloom.Child {
	rows := make([]bloom.Child, 0, len(files)+1)
	for i, f := range files {
		st, hover := m.st.item, m.st.hovered
		if i == m.selected {
			st, hover = m.st.selected, m.st.selHover
		}
		rows = append(rows, bloom.Text(f).Style(st).HoverStyle(hover).On(
			on.Click(func() tea.Cmd {
				m.selected, m.status = i, "selected "+f
				return nil
			}),
			on.DoubleClick(func() tea.Cmd {
				m.reader.open(f)
				m.status = "opened " + f
				return nil
			}),
		))
	}
	rows = append(rows, bloom.Space())
	return bloom.Column(rows...)
}

// divider returns the line between the panes. Dragging it sets the
// sidebar's width.
func (m *model) divider() bloom.Child {
	return bloom.Rule(lipgloss.ThickBorder()).Vertical().Style(m.st.divider).HoverStyle(m.st.grabbed).On(on.Drag(func(e on.Event) tea.Cmd {
		m.split = min(max(e.Screen.X, 12), max(m.ui.Size().W-20, 12))
		m.status = fmt.Sprintf("dragging: the sidebar is %d cells", m.split)
		if e.Done {
			m.status = fmt.Sprintf("the sidebar is %d cells", m.split)
		}
		return nil
	}))
}

func main() {
	p := tea.NewProgram(newModel(), tea.WithFilter(bloom.ThrottleMouse(15*time.Millisecond)))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
