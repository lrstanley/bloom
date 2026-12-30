// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command minimap is a tour of the minimap petal, which shows a long text in a few
// columns beside it. The part in sight is marked on the map, and so are the lines
// with errors, warnings, and matches of the search.
//
// A click on the map goes there, and one on a mark goes to its line. The part in
// sight can also be dragged. There are two texts: a source file, whose functions can
// be recognized on the map, and a log of 100,000 lines.
//
// The controls change what the map is drawn with, and whether it has all of the text
// on it, or a line to each row of dots. It then scrolls along with the text.
//
// Keys: tab and shift+tab move between the map and the controls. On the map, up and
// down, pgup and pgdown, and home and end scroll, and n and N go from mark to mark.
// ctrl+c quits.
package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/media/minimap"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

const (
	paneText = "text" // the ID of the text's viewport

	fileSource, fileLog = "server.go", "server.log"
)

// keys are the app's bindings.
type keys struct {
	Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Quit: key.New("app.quit", "quit", "ctrl+c").WithPriority().WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	buf *bloom.Buffer
	pos bloom.ViewportPos
	at  int // the line of the mark last gone to, or -1

	errors, warnings []int
	search           *regexp.Regexp // what's searched for, or nil

	overview *minimap.Map
	file     *control.Choice[string]
	look     *control.Choice[minimap.Look]
	whole    *control.Toggle
	query    *input.Text
	bar      *help.Bar // the keys that work now
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), buf: &bloom.Buffer{}}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	// The map reads m.pos and sets it, so there's nothing more to do to scroll.
	m.overview = minimap.New(m.buf, paneText, &m.pos).FocusFrom(&m.focus).
		OnMark(func(msg minimap.MarkMsg) tea.Cmd { m.at = msg.Line; return nil })

	m.query = input.NewText().FocusFrom(&m.focus).Look(input.Inline).Prefix("/").Placeholder("search").
		OnChange(func(input.ChangeMsg) tea.Cmd { m.find(); return nil }).
		OnSubmit(func(input.SubmitMsg) tea.Cmd { return m.overview.Next(m.ui.Frame(), "matches") })
	m.file = control.NewChoice(
		control.Option[string]{Value: fileSource, Label: fileSource},
		control.Option[string]{Value: fileLog, Label: fileLog},
	).Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(msg control.ChoiceMsg[string]) tea.Cmd { m.open(msg.Value); return nil })

	looks := make([]control.Option[minimap.Look], 0, len(minimap.Looks()))
	for _, l := range minimap.Looks() {
		looks = append(looks, control.Option[minimap.Look]{Value: l, Label: l.String()})
	}
	m.look = control.NewChoice(looks...).Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(msg control.ChoiceMsg[minimap.Look]) tea.Cmd { m.overview.Look(msg.Value); return nil })
	m.whole = control.NewSwitch("All of it").FocusFrom(&m.focus).SetChecked(true).
		OnChange(func(msg control.ToggleMsg) tea.Cmd {
			m.overview.LinesPerDot(1)
			if msg.State == control.Checked {
				m.overview.LinesPerDot(0)
			}
			return nil
		})

	m.bar = help.NewBar(m.ui)
	m.focus.Set(m.overview.ID())
	m.open(fileSource)
	return m
}

// open shows the text called name.
func (m *model) open(name string) {
	if name == fileSource {
		m.buf.SetContent(source())
	} else {
		m.buf.SetLines(logLines(100_000)...)
	}
	m.pos = bloom.ViewportPos{}
	m.errors = m.lines("ERROR", "panic(")
	m.warnings = m.lines("WARN", "TODO")
	m.find()
}

// find marks the matches of the search, along with the rest.
func (m *model) find() {
	m.at, m.search = -1, nil
	var matches []int
	if q := m.query.Value(); q != "" {
		m.search = regexp.MustCompile(regexp.QuoteMeta(q))
		matches = m.lines(q)
	}
	m.overview.SetMarks(
		minimap.Marks{Name: "matches", Tone: style.Primary, Lines: matches},
		minimap.Marks{Name: "warnings", Tone: style.Warning, Lines: m.warnings},
		minimap.Marks{Name: "errors", Tone: style.Danger, Lines: m.errors},
	)
}

// lines returns the lines with any of words in them.
func (m *model) lines(words ...string) (found []int) {
	for i := range m.buf.Len() {
		for _, w := range words {
			if strings.Contains(m.buf.Line(i), w) {
				found = append(found, i)
				break
			}
		}
	}
	return found
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	cmd, _ := m.query.Update(msg, m.ui.Frame())
	cmds = append(cmds, cmd)
	// The controls need the frames of what slides in them.
	for _, c := range []interface {
		Update(msg tea.Msg) (tea.Cmd, bool)
	}{m.file, m.look, m.whole} {
		cmd, _ = c.Update(msg)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

// lineStyle colors the lines that are marked for what's in them.
func (m *model) lineStyle(line int) lipgloss.Style {
	var st lipgloss.Style
	if _, failed := slices.BinarySearch(m.errors, line); failed {
		st = m.theme.ToneText(style.Danger)
	} else if _, warned := slices.BinarySearch(m.warnings, line); warned {
		st = m.theme.ToneText(style.Warning)
	}
	if line == m.at {
		st = st.Inherit(m.theme.Row(style.Selected))
	}
	return st
}

func (m *model) layout() bloom.Child {
	t := m.theme
	name, _ := m.file.Value()
	edge := func(s string) bloom.Child { return bloom.Text(" " + s + " ").Style(t.Muted()) }

	text := bloom.Viewport(m.buf).ID(paneText).At(m.pos).LineNumbers(t.Subtle()).Marks(bloom.MarkMatches(m.search, t.Tone(style.Primary, style.Soft, style.Idle))).
		LineStyle(m.lineStyle).
		OnScroll(func(p bloom.ViewportPos) tea.Cmd { m.pos = p; return nil })
	pane := bloom.Box(t.Box(style.Idle), text).
		Edge(bloom.Top, bloom.Start, bloom.Text(" "+name+" ").Style(t.Heading())).
		Edge(bloom.Bottom, bloom.Start, edge(fmt.Sprintf("%d lines", m.buf.Len())))

	st := t.Box(style.Idle)
	if m.overview.Focused() {
		st = t.Box(style.Focus)
	}
	side := bloom.Box(st, m.overview).
		Edge(bloom.Bottom, bloom.Start, m.overview.Legend())
	if look, _ := m.look.Value(); look != minimap.MarksOnly {
		side = side.Edge(bloom.Top, bloom.Start, edge("map"))
	}

	return bloom.Column(
		bloom.Fixed(1, bloom.Row(bloom.Fixed(1, nil), m.file, m.look, m.whole, bloom.Fill(m.query)).Gap(2)),
		bloom.Fill(bloom.Row(bloom.Fill(pane), bloom.Auto(side))),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().PaddingLeft(1), m.bar)),
	).Keys(key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
