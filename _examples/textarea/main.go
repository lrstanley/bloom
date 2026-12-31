// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command textarea is a tour of the text area petal, in three of its looks:
//
//   - A commit message has its label, counter, and scrollbar on its border.
//     It grows from 4 rows to 6, and then scrolls. Up from its first row brings
//     back the messages submitted before. The part of the first line that's
//     past 50 characters is marked as it's typed.
//   - Notes have a placeholder in a filled well, which grows from 1 row
//     to 4. A paste of more than 4 lines or 200 characters becomes a chip,
//     and so does a file attached with ctrl+t. The caret steps over a chip as
//     one character.
//   - A hosts file has line numbers, and its lines scroll sideways rather
//     than wrap. It is drawn without a frame, inside a box of the app's that
//     has its scrollbars.
//
// Every area shares the model's focus, so tab and a click move between them,
// and Root.Update routes keys to the focused one. Text pasted in the
// terminal goes to the focused area through its Update.
//
// The line under the areas shows what they last sent, beside the help
// petal's bar of the keys that work now. A list of every key opens with ? or
// f1. An area types "?", so while one has focus, the bar offers f1 instead.
//
// Keys: tab and shift+tab move the focus; f1, or ? outside an area,
// opens every key; enter starts a line, and alt+enter submits; the
// arrows, home and end, and pgup and pgdown move the caret; up from the first
// row and down from the last go through the earlier messages; shift with a
// move selects; ctrl+z and ctrl+y undo and redo; in the notes, ctrl+t attaches
// a file, and ctrl+o opens the pasted text beside the caret; and ctrl+c quits. A
// click places the caret, a drag selects, the wheel scrolls, and the
// scrollbar can be dragged.
package main

import (
	"fmt"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/textedit"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's own bindings, which go on the outermost node.
type keys struct {
	Quit, Attach key.Binding
}

func defaultKeys() keys {
	return keys{
		// This is a priority binding, so it quits from inside an area too.
		// The help bar lists it last, and leaves it out last when there is
		// little room.
		Quit: key.New("app.quit", "quit", "ctrl+c").WithPriority().WithOrder(1).WithWeight(1),
		// This one is on the notes, so it works only while they have focus. The
		// bar leaves it to the list of every key.
		Attach: key.New("app.attach", "attach a file", "ctrl+t").WithSecondary(),
	}
}

var _ = key.Register(defaultKeys())

// The IDs of the areas, which the model's focus moves between.
const (
	fieldMessage bloom.ID = "message"
	fieldNotes   bloom.ID = "notes"
	fieldHosts   bloom.ID = "hosts"
)

// maxSubject is how long the first line of a commit message can be.
const maxSubject = 50

const hosts = `127.0.0.1   localhost
::1         localhost ip6-localhost ip6-loopback
10.0.4.12   api.internal.example.com api
10.0.4.13   db.internal.example.com db`

// messages are the commit messages from before, oldest first, as if saved from
// the last run.
var messages = []string{
	"docs: explain how routes are matched",
	"feat(router): match a trailing wildcard\n\nRoutes such as /static/* now match every path under them.",
}

// attachment is a file attached to the notes. A chip in the text holds it.
type attachment struct {
	name string
	size int // in KB
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	message, notes, hosts *input.Area
	areas                 []*input.Area
	last                  string
	bar                   *help.Bar     // lists the keys that work now, under the areas
	help                  *help.Overlay // lists every key, on ? or f1
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "-"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	area := func(id bloom.ID, look input.Look) *input.Area {
		return input.NewArea().SetID(id).FocusFrom(&m.focus).Look(look)
	}
	m.message = area(fieldMessage, input.Boxed).Label("Commit message").Rows(4, 6).
		Limit(500).Counter(true).Required(true).
		History(input.NewHistory(messages...)).
		Marks(func(sc style.Scope) func(int, string) []bloom.Mark {
			over := sc.ToneText(style.Danger).Underline(true)
			return func(line int, text string) []bloom.Mark {
				if line > 0 || len(text) <= maxSubject {
					return nil
				}
				return []bloom.Mark{{Start: maxSubject, End: len(text), Style: over}}
			}
		}).
		Validate(func(v string) error {
			if subject, _, _ := strings.Cut(v, "\n"); len(subject) > maxSubject {
				return fmt.Errorf("keep the subject to %d characters", maxSubject)
			}
			return nil
		})
	m.notes = area(fieldNotes, input.Inset).Label("Notes").Rows(1, 4).
		Placeholder("Anything the reviewer should know…").
		FoldPastes(4, 200).Keys(key.Do(m.keys.Attach, m.attach))
	m.hosts = area(fieldHosts, input.Inline).Rows(3, 5).HideScrollbar(true).
		LineNumbers(true).Wrap(bloom.WrapNone).SetValue(hosts)
	m.areas = []*input.Area{m.message, m.notes, m.hosts}
	m.focus.Set(fieldMessage)
	m.bar = help.NewBar(m.ui)
	hk := help.DefaultKeyMap()
	hk.Toggle = hk.Toggle.WithKeys("?", "f1")
	m.help = help.NewOverlay(m.ui).KeyMap(hk)
	return m
}

// attach puts a file in the notes, as if the user had picked it.
func (m *model) attach() tea.Cmd {
	file := attachment{name: "trace.json", size: 48}
	cmd, _ := m.notes.InsertChip(textedit.Chip{Label: file.name, Data: file}, m.ui.Frame())
	return cmd
}

// attached returns the size of the files attached to the notes, in KB.
func (m *model) attached() int {
	size := 0
	for _, c := range m.notes.Editor().Chips() {
		if file, ok := c.Data.(attachment); ok {
			size += file.size
		}
	}
	return size
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	switch msg := msg.(type) {
	case input.ChangeMsg:
		m.last = fmt.Sprintf("%s: %d lines", msg.ID, strings.Count(msg.Value, "\n")+1)
	case input.SubmitMsg:
		m.last = fmt.Sprintf("%s: submitted", msg.ID)
		if size := m.attached(); msg.ID == fieldNotes && size > 0 {
			m.last = fmt.Sprintf("%s: %d KB attached", msg.ID, size)
		}
	}
	// Pass every message to the areas and the list of every key too. Pasted
	// text goes to the focused area, or to the list's filter while the list
	// is open.
	for _, a := range m.areas {
		if acmd, used := a.Update(msg, m.ui.Frame()); used {
			cmd = tea.Batch(cmd, acmd)
		}
	}
	hcmd, _ := m.help.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, hcmd)
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

func (m *model) layout() bloom.Child {
	caption := func(s string) bloom.Child {
		return bloom.Text(s).Style(m.theme.Subtle().Italic(true)).Truncate()
	}
	// On a short screen, a column shrinks its last child first, down to its
	// minimum, then the one above it. Each area's minimum leaves room for
	// its frame and one row of text, which scrolls.
	areas := bloom.Column(
		caption("boxed · grows from 4 rows to 6 · counter · history (↑)"),
		bloom.Auto(m.message).Min(3),
		bloom.Fixed(1, nil),
		caption("inset · 1 row to 4 · folds pastes over 4 lines or 200 chars"),
		bloom.Auto(m.notes).Min(2),
		bloom.Fixed(1, nil),
		caption("line numbers · lines scroll sideways · in the app's own box"),
		bloom.Auto(m.hostsBox()).Min(3),
	)
	return m.help.Attach(bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), bloom.Row(bloom.Fill(areas).Max(60)))),
		// The line has what the areas last sent, then the keys, from the
		// bindings. The first part is cut short before any of the keys are.
		bloom.Fixed(1, bloom.Row(
			bloom.Fill(bloom.Text(" "+m.last).Style(m.theme.Muted()).Truncate()),
			bloom.Auto(m.bar),
		).Gap(2)),
	).Keys(key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit })))
}

// hostsBox returns the hosts area in a box of the app's. The box's border
// lights up while the area has focus. It also holds the area's title, and
// scrollbars that follow the area's text.
func (m *model) hostsBox() bloom.Child {
	state := style.Idle
	if m.hosts.Focused() {
		state = style.Focus
	}
	sc := m.theme.Scope
	box := sc.Frame(style.Neutral, state).Padding(0, 1)
	// The thumb uses the border's color, so that it shows the focus as the
	// border does.
	bars := bloom.ScrollbarStyle{ThumbStyle: lipgloss.NewStyle().Foreground(box.GetBorderTopForeground())}
	return bloom.Box(box, m.hosts).
		Edge(bloom.Top, bloom.Start, bloom.Text(" /etc/hosts ").Style(sc.Filled(sc.Text()))).
		Edge(bloom.Right, bloom.Stretch, bloom.ScrollbarOf(m.hosts.TextID()).Style(bars)).
		Edge(bloom.Bottom, bloom.Stretch, bloom.ScrollbarOf(m.hosts.TextID()).Horizontal().Style(bars))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
