// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal_test

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/petals/media/terminal"
	tea "charm.land/bubbletea/v2"
)

// child is a Bubble Tea program in a terminal.
type child struct {
	w, h   int
	keys   string
	clicks int
	paste  string
	env    string
	page   string // the background
}

func (child) Init() tea.Cmd { return tea.RequestTerminalVersion }

func (c child) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		c.w, c.h = msg.Width, msg.Height
	case tea.EnvMsg:
		c.env = msg.Getenv("TERM_PROGRAM")
	case tea.BackgroundColorMsg:
		c.page = msg.String()
	case tea.PasteMsg:
		c.paste = msg.Content
	case tea.MouseClickMsg:
		c.clicks += 10*msg.X + msg.Y
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q":
			return c, tea.Quit
		case "ctrl+c":
			return c, tea.Interrupt
		case "ctrl+z":
			return c, tea.Suspend
		case "!":
			panic("it broke")
		case "s":
			time.Sleep(time.Minute)
		}
		c.keys += msg.String() + " "
	}
	return c, nil
}

func (c child) View() tea.View {
	v := tea.NewView(strings.Join([]string{
		strconv.Itoa(c.w) + "x" + strconv.Itoa(c.h), "keys: " + c.keys, "clicks: " + strconv.Itoa(c.clicks),
		"paste: " + c.paste, "env: " + c.env, "page: " + c.page,
	}, "\n"))
	v.AltScreen, v.MouseMode, v.WindowTitle = true, tea.MouseModeCellMotion, "child"
	v.ProgressBar = tea.NewProgressBar(tea.ProgressBarDefault, c.clicks)
	return v
}

func newChild() tea.Model { return child{} }

func TestTea(t *testing.T) {
	t.Parallel()
	p := newPage(t, screens()["truecolor"], 40, 8, terminal.Tea(newChild))
	p.start()
	p.shows("40x8", "env: bloom")
	if m := last[terminal.TitleMsg](p); m.Title != "child" {
		t.Errorf("the title is %q", m.Title)
	}
	p.press("a", "up", "ctrl+z", "tab")
	p.shows("keys: a up tab")
	p.click(3, 2)
	p.shows("clicks: 32")
	if m := last[terminal.ProgressMsg](p); m.Progress.State != terminal.ProgressNormal {
		t.Errorf("the progress is %+v", m.Progress)
	}
	p.take(tea.PasteMsg{Content: "two words"})
	p.shows("paste: two words")
	p.w = 50
	p.draw()
	p.shows("50x8")

	p.ui.SetTheme(screens()["light"].theme)
	p.draw()
	p.shows("page: #fafafa")

	p.press("q")
	if m := last[terminal.ExitMsg](p); !m.OK() {
		t.Errorf("it ended with %+v", m.Exit)
	}
	p.press("enter")
	p.shows("50x8")
	p.press("ctrl+c")
	if m := last[terminal.ExitMsg](p); m.Code != 130 {
		t.Errorf("after ctrl+c, it ended with %+v", m.Exit)
	}
}

// A model that hangs doesn't hold up the program around it, also not when that's resized, or
// closes the view.
func TestTeaHangs(t *testing.T) {
	t.Parallel()
	p := newPage(t, screens()["nocolor"], 40, 8, terminal.Tea(newChild))
	p.start()
	p.shows("40x8")
	p.press("s")
	start := time.Now()
	for i := range 20 {
		p.w = 41 + i
		p.press("x")
		p.click(2, 2)
	}
	p.v.Close()
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("it took %v", d)
	}
}

// unix skips a test of processes where there's no shell for it.
func unix(t *testing.T, names ...string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("it's a test for Unix")
	}
	for _, name := range names {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip("there's no " + name)
		}
	}
}

func TestProcess(t *testing.T) {
	t.Parallel()
	unix(t, "sh", "stty")
	dir := t.TempDir()
	p := newPage(t, screens()["nocolor"], 50, 10, terminal.Exec("sh", "-c",
		"stty size; echo $TERM $EXTRA; pwd -P; read line; echo got $line; trap 'stty size; exit 4' WINCH; while :; do sleep 0.05; done").
		Dir(dir).Env("EXTRA=more"))
	p.start()
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	p.shows("10 50", "xterm-256color more", info.Name())
	p.press("h", "i", "enter")
	p.shows("got hi")
	p.w, p.h = 44, 12
	p.draw()
	p.shows("12 44")
	if m := last[terminal.ExitMsg](p); m.Code != 4 {
		t.Errorf("it ended with %+v", m.Exit)
	}
	p.shows("exit code 4")
}

// What a process wrote last is shown, also if it ended right after.
func TestProcessLastWords(t *testing.T) {
	t.Parallel()
	unix(t, "sh", "seq")
	p := newPage(t, screens()["nocolor"], 50, 10, terminal.Exec("sh", "-c", "seq 1 50000; echo the end"))
	p.start()
	last[terminal.ExitMsg](p)
	p.draw()
	p.shows("50000", "the end", "done")
}

// A shell is interactive: it has a prompt, a history and jobs.
func TestShell(t *testing.T) {
	t.Parallel()
	unix(t, "bash")
	p := newPage(t, screens()["nocolor"], 60, 12, terminal.Shell().
		Env("SHELL=/bin/bash", "HOME="+t.TempDir(), "HISTFILE="))
	p.start()
	p.shows("$")
	p.v.Send("PS1='ready> '; clear\r")
	p.shows("ready>")
	p.v.Send("echo sum=$((6*7)) $-\r")
	p.shows("sum=42")
	if !strings.Contains(strings.Join(p.rows(), "\n"), "im") {
		t.Errorf("it's not interactive, or has no jobs:\n%s", strings.Join(p.rows(), "\n"))
	}
	// One process both says so and waits, so that it's there to be interrupted.
	p.v.Send("sh -c 'echo sum=$((70+7)); exec sleep 100'\r")
	p.shows("sum=77")
	p.press("ctrl+c")
	p.v.Send("echo code $?\r")
	p.shows("code 130")
	p.press("up", "up")
	p.shows("> sh -c 'echo sum=$((70+7)); exec sleep 100'\n")
	p.press("ctrl+u", "ctrl+d")
	if m := last[terminal.ExitMsg](p); m.Code != 130 && m.Code != 0 {
		t.Errorf("it ended with %+v", m.Exit)
	}
}
