// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal_test

import (
	"fmt"
	"os"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/media/terminal/ghostty"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show does what Bubble Tea does for a program, until the view has text in it, and then prints
// the view.
func show(v *terminal.View, w, h int, text string) {
	ui, msgs := bloom.New(), make(chan tea.Msg, 100)
	run := func(cmd tea.Cmd) {
		if cmd != nil {
			go func() { msgs <- cmd() }()
		}
	}
	defer v.Close()
	run(v.Start())
	for {
		screen := ansi.Strip(ui.Render(w, h, v))
		if strings.Contains(screen, text) {
			for line := range strings.Lines(screen) {
				fmt.Fprintln(os.Stdout, strings.TrimRight(line, " \n"))
			}
			return
		}
		select {
		case msg := <-msgs:
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, cmd := range batch {
					run(cmd)
				}
				continue
			}
			cmd, _ := v.Update(msg, ui.Frame())
			run(cmd)
		case <-time.After(10 * time.Second):
			fmt.Fprintln(os.Stdout, "nothing came")
			return
		}
	}
}

// greeter is a Bubble Tea program like any other.
type greeter struct{ w, h int }

func (greeter) Init() tea.Cmd { return nil }

func (g greeter) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		g.w, g.h = size.Width, size.Height
	}
	return g, nil
}

func (g greeter) View() tea.View {
	v := tea.NewView(fmt.Sprintf("Hello from %d by %d cells!", g.w, g.h))
	v.AltScreen, v.WindowTitle = true, "greeter"
	return v
}

func ExampleTea() {
	v := terminal.New(ghostty.New, terminal.Tea(func() tea.Model { return greeter{} })).
		Look(terminal.Bordered).HideHints(true)
	show(v, 40, 5, "─ greeter ─")
	// Output:
	// ╭─ greeter ────────────────────────────╮
	// │Hello from 38 by 3 cells!             │
	// │                                      │
	// │                                      │
	// ╰──────────────────────────────────────╯
}

// Any program can be one in a terminal, such as one that's on another host. This one only
// says something, and ends.
func ExampleProgramFunc() {
	hello := terminal.ProgramFunc(func(cols, rows int) (terminal.Session, error) {
		return greeting{strings.NewReader(fmt.Sprintf("\x1b[1mHello\x1b[m, %d by %d!", cols, rows))}, nil
	})
	v := terminal.New(ghostty.New, hello).HideHints(true)
	show(v, 40, 3, "done")
	// Output:
	// Hello, 40 by 3!
	//
	//  done                     enter restart
}

type greeting struct{ *strings.Reader }

func (greeting) Write(p []byte) (int, error) { return len(p), nil }
func (greeting) Resize(int, int) error       { return nil }
func (greeting) Wait() terminal.Exit         { return terminal.Exit{} }
func (greeting) Close() error                { return nil }

func ExampleShell() { //nolint:testableexamples // It's the user's shell.
	m := struct {
		focus bloom.Focus
		shell *terminal.View
	}{}
	m.shell = terminal.New(ghostty.New, terminal.Shell().Dir("/tmp").Env("EDITOR=vim")).
		Look(terminal.Bordered).
		FPS(120). // and tea.WithFPS(120) for the program
		FocusFrom(&m.focus)

	_ = m.shell.Start() // is part of the model's Init
	m.shell.Close()     // when the program doesn't need it anymore
}
