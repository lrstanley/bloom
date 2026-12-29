// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command selection demonstrates selecting text with the mouse, and copying
// it, in six kinds of node:
//
//   - The log is a selectable viewport. A selection there includes lines
//     scrolled out of sight, and moves with the text as the wheel scrolls it.
//     Dragging past the top or bottom scrolls the log.
//   - The requests, shown in the log's place, are a selectable list of ten
//     thousand rows. The list builds only the rows in sight. A selection
//     there keeps its first and last rows even when the wheel scrolls them
//     away. Copying takes every row it covers, one line to a row, with a
//     space between the cells of a row.
//   - The request is one selectable column of fields. A selection runs across
//     the fields, with each value beside its label, and leaves out the pane's
//     border. A value cut to fit is copied whole. The request's error is
//     styled text that wraps to the pane's width. A selection across the
//     wrapped rows is copied as one line.
//   - The dialog is a selectable layer that holds several nodes. A selection
//     there runs across them and stays inside the dialog, and doesn't reach
//     the log beneath. The dialog's token is a component that shows the token
//     masked. It implements bloom.TextSource, so that selecting it copies the
//     real token.
//   - The notes are a component that wraps and scrolls its own text, beside a
//     gutter of line numbers. It implements bloom.TextMap, so that a
//     selection stays on its text as the wheel scrolls it, and leaves out the
//     gutter.
//   - The note is a one-line input that implements bloom.Editable, so it
//     keeps its own selection. The mouse sets that selection, and so does
//     shift with the arrows. Typing replaces the selected text. However it
//     was made, it is the program's selection, and ctrl+c copies it.
//
// A drag selects a run of text, as a terminal does. Holding alt as the drag
// starts selects a rectangle. A double click selects a word, and a triple
// click a line. A click clears the selection. Copying sweeps a band across
// the copied text.
//
// Keys: ctrl+c copies the selection, or quits when there is none; ctrl+a
// selects all of the log, or of the requests; l switches between the log and
// the requests; a turns copy-on-select on and off; d opens the dialog; i
// types in the note, until esc; esc closes the dialog, or clears the
// selection; q quits.
//
// The styles are made from a bloom/style theme in styles.go. The app's key
// bindings are in keys.go. The note has bindings of its own, in its own file
// and on its own node. The dialog is the overlay petal's.
package main

import (
	"fmt"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// IDs of the nodes that the model needs to find. It uses the IDs of the log
// and the requests to select all of either, and the ID of the notes to find
// their size. The note's ID names it in the messages about its selection.
const (
	logText      = "log"
	requestsList = "requests"
	notesText    = "notes"
	noteText     = "note"
)

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys

	log      logpane     // shows the log, or the requests in its place
	request  requestPane // shows the request's fields
	notes    *reader
	note     *input
	dialog   *overlay.Dialog // shows an API token that was just created
	bar      *help.Bar       // the key hints, under the panes
	autoCopy bool
	status   string
}

func newModel() *model {
	m := &model{
		st:     newStyles(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		keys:   defaultKeys(),
		status: "drag over any text to select it",
	}
	m.ui = bloom.New(
		bloom.WithTheme(m.st.theme),
		// The style sets only a background, which keeps the colors of the
		// log's levels. The dim timestamps would be hard to read on it, so
		// while they are selected bloom draws them in the theme's foreground
		// instead.
		bloom.WithSelectionStyle(m.st.selection),
		bloom.WithClipboard(clip.Write),
	)
	m.log = newLogpane()
	m.log.setStyles(m.st)
	m.request = requestPane{st: m.st}
	m.notes = &reader{lines: notesLines, numStyle: m.st.label}
	m.note = &input{st: m.st, keys: defaultInputKeys(), id: noteText, text: "refund 1042 retried by hand"}
	// The whole dialog is selectable, so a selection runs across the nodes
	// inside it.
	m.dialog = overlay.NewDialog(m.ui, "API token created").SetID("dialog").
		Body(bloom.Column(
			secret{value: "blm_live_9Qk2Xv7rLp4TzW8nB3sHc6Yd", head: 9, tail: 4, style: m.st.token},
			bloom.Fixed(1, nil),
			bloom.Text("Drag over the token, then ctrl+c: the whole token is copied. It is not shown again.").Style(m.st.dialogText),
		)).
		Max(44, 0).
		Decorate(bloom.LayerNode.Selectable)
	m.bar = help.NewBar(m.ui)
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	dcmd, _ := m.dialog.Update(msg, m.ui.Frame())
	cmd = tea.Batch(cmd, dcmd)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// The notes wrap to the width they are given, and show as many rows
		// as fit. Solve the new layout to find that size.
		if r, ok := bloom.Solve(msg.Width, msg.Height, m.layout()).Rect(notesText); ok {
			m.notes.w, m.notes.h = r.Dx(), r.Dy()
			m.notes.scroll(0)
		}
	case bloom.SelectionMsg:
		if m.autoCopy {
			return m, tea.Batch(cmd, m.ui.CopySelection())
		}
		m.status = fmt.Sprintf("selected %q in %v; %s copies", preview(msg.Text), msg.ID, m.keys.Copy.HelpKey())
	case bloom.CopyMsg:
		m.status = fmt.Sprintf("copied %q", preview(msg.Text))
		if n := strings.Count(msg.Text, "\n") + 1; n > 1 {
			m.status += fmt.Sprintf(", %d lines", n)
		}
		if msg.Err != nil {
			m.status += " with OSC 52 only: " + msg.Err.Error()
		}
	case noteEditedMsg:
		// A selection that the note makes itself becomes the program's
		// selection at once, without a SelectionMsg.
		if text, ok := m.ui.Selection(); ok {
			m.status = fmt.Sprintf("selected %q in the note; %s copies", preview(text), m.keys.Copy.HelpKey())
		} else {
			m.status = m.typingStatus()
		}
	case noteDoneMsg:
		m.status = "stopped typing"
	}
	return m, cmd
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

// typingStatus returns the status line for while the note is being typed in.
func (m *model) typingStatus() string {
	return "typing in the note; shift+arrows select, " + m.note.keys.Done.HelpKey() + " stops"
}

// selected reports whether anything is selected. The copy binding works only
// while it returns true.
func (m *model) selected() bool {
	_, ok := m.ui.Selection()
	return ok
}

func (m *model) selectAll() tea.Cmd {
	switch {
	case m.log.listed && m.ui.SelectAll(requestsList):
		// Selecting all the rows builds none of them. They are built when the
		// selected text is read, for example to copy it.
		m.status = fmt.Sprintf("selected all %d requests; %s copies", requests, m.keys.Copy.HelpKey())
	case !m.log.listed && m.ui.SelectAll(logText):
		text, _ := m.ui.Selection()
		m.status = fmt.Sprintf("selected all %d lines of the log; %s copies", strings.Count(text, "\n")+1, m.keys.Copy.HelpKey())
	}
	return nil
}

// handlers returns the app's key handlers, for the outermost node.
func (m *model) handlers() []key.Handler {
	km := m.keys
	return []key.Handler{
		key.Do(km.Copy, m.ui.CopySelection).When(m.selected),
		key.Do(km.SelectAll, m.selectAll),
		key.Do(km.List, func() tea.Cmd {
			m.log.listed = !m.log.listed
			m.status = "showing the log"
			if m.log.listed {
				m.status = fmt.Sprintf("showing %d requests", requests)
			}
			return nil
		}),
		key.Do(km.AutoCopy, func() tea.Cmd {
			m.autoCopy = !m.autoCopy
			m.status = fmt.Sprintf("copy on select: %v", m.autoCopy)
			return nil
		}),
		key.Do(km.Dialog, m.dialog.Open),
		key.Do(km.Type, func() tea.Cmd {
			m.note.typing = true
			m.status = m.typingStatus()
			return nil
		}),
		key.Do(km.Clear, func() tea.Cmd {
			m.ui.ClearSelection()
			m.status = "selection cleared"
			return nil
		}),
		// Quit comes after copy, so that copy takes ctrl+c first while there
		// is a selection.
		key.Do(km.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

// preview returns s on one line, cut short enough for the status line.
func preview(s string) string {
	s = strings.ReplaceAll(s, "\n", "⏎")
	if r := []rune(s); len(r) > 40 {
		return string(r[:39]) + "…"
	}
	return s
}

// layout places the panes, with the status line and the key hints under them,
// and the dialog over everything while it is open. The app's bindings go on
// the outermost node, and the help bar makes its hints from them.
func (m *model) layout() bloom.Child {
	// The notes scroll their own text with the wheel. They implement
	// bloom.TextMap, which makes them selectable without calling Selectable.
	// They draw their own cells, so they are placed with bloom.View.
	notesPane := m.st.pane("notes", bloom.Column(bloom.Fill(bloom.View(m.notes)).ID(notesText).
		On(on.Scroll(func(_, dy int) tea.Cmd { m.notes.scroll(dy); return nil }))))

	// The note implements bloom.Editable, so it keeps its own selection. It
	// is placed by pointer, so that bloom sets the selection on the model's
	// copy. A click on it starts typing.
	notePane := m.st.pane("note", m.note)

	// Show what the mouse does, then the keys that work now, which the help
	// bar takes from the bindings.
	mouse := bloom.Text(" 2×/3× word/line · alt block · ").Style(m.st.status)
	base := bloom.Column(
		bloom.Fill(bloom.Row(
			bloom.Fill(&m.log).Min(30),
			bloom.Fixed(44, bloom.Column(&m.request, bloom.Fill(notesPane))).Collapsible(1),
		)),
		notePane,
		bloom.Text(" "+m.status).Style(m.st.message).Truncate(),
		bloom.Fixed(1, bloom.Row(mouse, bloom.Fill(m.bar))),
	)

	return bloom.Overlay(m.dialog.Attach(base)).Keys(m.handlers()...)
}

func main() {
	p := tea.NewProgram(newModel())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
