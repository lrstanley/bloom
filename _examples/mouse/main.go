// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command mouse is a file browser that shows mouse handlers put on the nodes
// they are about, with no IDs needed to tell events apart.
//
// Files light up under the pointer with a hover style, which keeps no state
// in the model. A click selects a file, and a double click opens it. The
// wheel scrolls the open file. The divider between the panes is that of a
// nav.Split. It can be dragged, and a double click puts it back.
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
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

var files = []string{"main.go", "model.go", "view.go", "update.go", "styles.go", "keys.go"}

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys

	reader   reader
	split    *nav.Split // the file list and the reader
	selected int
	status   string
}

func newModel() *model {
	m := &model{
		st:     newStyles(theme.New(tint.TintCatppuccinMocha, colorprofile.TrueColor)),
		keys:   defaultKeys(),
		split:  nav.NewSplit(nil, nil).Start(0.35).Min(12, 20).Look(nav.SplitThick),
		status: "hover, click, or double click a file; drag the divider or over the text",
	}
	m.ui = bloom.New(bloom.WithTheme(m.st.theme), bloom.WithClipboard(clip.Write))
	m.split.OnChange(func(c nav.SplitMsg) tea.Cmd {
		m.status = fmt.Sprintf("the sidebar has %.0f%% of the room", 100*c.Ratio)
		if !c.Done {
			m.status = "dragging: " + m.status
		}
		return nil
	})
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
	// Place the file list and the reader side by side, above the status line.
	return m.ui.View(bloom.Column(
		bloom.Fill(m.split.SetPanes(
			bloom.Box(m.st.panel, m.fileList()),
			bloom.Box(m.st.panel, &m.reader),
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

func main() {
	p := tea.NewProgram(newModel(), tea.WithFilter(bloom.ThrottleMouse(15*time.Millisecond)))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
