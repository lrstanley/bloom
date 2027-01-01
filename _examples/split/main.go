// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command split is a small code browser with three panes to resize, made of two
// nav.Split, one in a pane of the other.
//
// Drag a divider to resize the panes, and double click it to put it back. The files and
// the output collapse, by dragging the divider well past the smallest size that they can
// be. A click on the divider that stays brings the pane back at the size it had.
//
// Keys: tab goes to the files, the code and the dividers. On a divider, the arrows move
// it, home and end move it as far as it goes, enter puts it back, and space collapses a
// pane. t shows and hides the files and o the output, wherever the focus is. p puts the
// output beside the code or below it, v changes the look, and q quits.
package main

import (
	"fmt"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/collection/tree"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys.
var (
	files  = key.Register(key.New("app.files", "files", "t"))
	output = key.Register(key.New("app.output", "output", "o"))
	side   = key.Register(key.New("app.side", "beside", "p"))
	look   = key.Register(key.New("app.look", "look", "v"))
	quit   = key.Register(key.New("app.quit", "quit", "q", "ctrl+c"))
)

// first is the file that's open at the start.
const first = "main.go"

const mainGo = `package main

import (
	"log"
	"net/http"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health)
	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
`

const healthGo = `package main

import "net/http"

func health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
`

const goMod = `module example.com/hello

go 1.27
`

var texts = map[string]string{first: mainGo, "health.go": healthGo, "go.mod": goMod}

var log = strings.Join([]string{
	"$ go run .",
	"14:02:11 listening on :8080",
	"14:02:14 GET /healthz 204",
	"14:02:19 GET /healthz 204",
}, "\n")

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	bar   *help.Bar

	files  *tree.Model
	code   *code.View
	outer  *nav.Split // the files, and the rest
	inner  *nav.Split // the code and the output
	side   bool       // the output is beside the code
	look   int
	status string
}

func newModel() *model {
	m := &model{status: "drag a divider, or press tab to go to one"}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintCatppuccinMocha, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus),
	)
	m.bar = help.NewBar(m.ui)
	file := func(name string) tree.Item { return tree.Item{Key: name, Text: name} }
	m.files = tree.New(tree.Items{
		{Key: "cmd", Text: "cmd/", Children: tree.Items{file(first), file("health.go")}},
		file("go.mod"),
	}).HideCount(true).FocusFrom(&m.focus).OnMove(func(e tree.Event) tea.Cmd { m.open(e.Item.Key); return nil })
	m.files.SetExpanded("cmd", true)
	m.files.SetCursor(first)
	m.code = code.New("").FocusFrom(&m.focus)
	m.open(first)

	// A program that runs again would pass what it saved to SetRatio and SetCollapsed.
	m.inner = nav.NewSplit(m.code, bloom.LayoutFunc(m.output)).Stacked(true).
		Start(0.7).Min(4, 3).Collapsible(false, true).FocusFrom(&m.focus).OnChange(m.changed("code"))
	m.outer = nav.NewSplit(m.files, m.inner).
		Start(0.28).Min(14, 24).Collapsible(true, false).Keep(nav.SplitSecond).
		FocusFrom(&m.focus).OnChange(m.changed("file list"))
	return m
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.code.Init()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	inFiles, _ := m.files.Update(msg, m.ui.Frame())
	inCode, _ := m.code.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, inFiles, inCode)
}

// open shows a file. A directory has no text to show.
func (m *model) open(name string) {
	if text, ok := texts[name]; ok {
		m.code.Title(name).Highlighter(lang.For(name)).SetText(text)
	}
}

// changed returns what says how the panes of a split changed. name is its first pane.
func (m *model) changed(name string) func(nav.SplitMsg) tea.Cmd {
	return func(msg nav.SplitMsg) tea.Cmd {
		switch {
		case msg.Collapsed != nav.SplitNone:
			m.status = "collapsed the " + msg.Collapsed.String() + " pane"
		case msg.Done:
			m.status = fmt.Sprintf("the %s has %.0f%% of the room", name, 100*msg.Ratio)
		default:
			m.status = fmt.Sprintf("dragging: %.0f%%", 100*msg.Ratio)
		}
		return nil
	}
}

func (m *model) output(ctx bloom.Context) bloom.Child {
	return bloom.Box(lipgloss.NewStyle().Padding(0, 1), bloom.Text(log).Style(ctx.Theme().Muted()).NoWrap())
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	return bloom.Column(
		bloom.Fill(m.outer),
		bloom.Fixed(1, bloom.Text(m.status).Style(t.Subtle().Padding(0, 1)).Truncate()),
		bloom.Fixed(1, m.bar),
	).Keys(
		key.Do(files, func() tea.Cmd { return m.outer.Toggle(nav.SplitFirst) }),
		key.Do(output, func() tea.Cmd { return m.inner.Toggle(nav.SplitSecond) }),
		key.Do(side, func() tea.Cmd {
			m.side = !m.side
			m.inner.Stacked(!m.side)
			return nil
		}),
		key.Do(look, func() tea.Cmd {
			looks := nav.SplitLooks()
			m.look = (m.look + 1) % len(looks)
			m.outer.Look(looks[m.look])
			m.inner.Look(looks[m.look])
			m.status = "look: " + looks[m.look].String()
			return nil
		}),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
