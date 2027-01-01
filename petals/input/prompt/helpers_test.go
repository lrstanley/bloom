// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

type terminal struct {
	theme   *style.Theme
	profile colorprofile.Profile
}

// still turns motion off, so that the menu is there at once.
var still = style.WithMotion(anim.Off)

// terminals returns a terminal with true color, one with 16 colors, and one
// without any.
func terminals() map[string]terminal {
	return map[string]terminal{
		"truecolor": {style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
			ANSI: [16]color.Color{
				style.Red: lipgloss.Color("#f7768e"), style.Green: lipgloss.Color("#9ece6a"),
				style.Yellow: lipgloss.Color("#e0af68"), style.Blue: lipgloss.Color("#7aa2f7"),
				style.Magenta: lipgloss.Color("#bb9af7"), style.Cyan: lipgloss.Color("#7dcfff"),
			},
		}, style.DepthTrue), still), colorprofile.TrueColor},
		"16":      {style.New(style.Derive(style.Colors{}, style.Depth16), still), colorprofile.ANSI},
		"nocolor": {style.New(style.Derive(style.Colors{}, style.DepthNone), still), colorprofile.ASCII},
	}
}

// sources are those of a coding agent.
func sources() []Source {
	return []Source{
		Commands(
			Item{Name: "compact", Detail: "summarize and free context", Args: []Arg{{Name: "focus", Optional: true}}},
			Item{Name: "clear", Detail: "start a new conversation"},
			Item{Name: "model", Detail: "switch model", Args: []Arg{{Name: "name"}}},
			Item{Name: "review", Detail: "review the pending diff"},
		),
		Files(tree),
	}
}

// tree is a project.
var tree = fstest.MapFS{
	"go.mod":                     {},
	"README.md":                  {},
	"cmd/serve/main.go":          {},
	"internal/router/router.go":  {},
	"internal/router/match.go":   {},
	"internal/store/my notes.md": {},
	"node_modules/x/index.js":    {},
	".gitignore":                 {Data: []byte("node_modules/\n")},
	".git/config":                {},
}

// app is a program with a composer at the bottom.
type app struct {
	t     *testing.T
	ui    *bloom.Root
	focus bloom.Focus
	p     *Model
	w, h  int

	sent    []SubmitMsg
	stops   int
	changes []string
	modes   []string
}

func newApp(t *testing.T) *app {
	t.Helper()
	a := &app{t: t, w: 60, h: 16, p: New().SetID("p")}
	a.ui = bloom.New(bloom.WithFocus(&a.focus), bloom.WithTheme(terminals()["nocolor"].theme))
	a.p.FocusFrom(&a.focus).Sources(sources()...).
		OnChange(func(m ChangeMsg) tea.Cmd { a.changes = append(a.changes, m.Text); return nil }).
		OnSubmit(func(m SubmitMsg) tea.Cmd { a.sent = append(a.sent, m); return nil }).
		OnMode(func(m ModeMsg) tea.Cmd { a.modes = append(a.modes, m.Mode); return nil }).
		OnStop(func(StopMsg) tea.Cmd { a.stops++; return nil })
	a.focus.Set("p")
	a.ui.Update(tea.WindowSizeMsg{Width: a.w, Height: a.h})
	a.draw()
	return a
}

func (a *app) view() tea.View {
	return a.ui.View(bloom.Column(bloom.Fill(bloom.Text("transcript").ID("log").Focusable()), bloom.Auto(a.p)))
}

// draw draws the program, and returns what's on screen, with the cursor as _.
func (a *app) draw() string {
	v := a.view()
	lines := strings.Split(ansi.Strip(v.Content), "\n")
	if c := v.Cursor; c != nil && c.Y < len(lines) {
		l := lines[c.Y]
		lines[c.Y] = ansi.Cut(l, 0, c.X) + "_" + ansi.Cut(l, c.X+1, ansi.StringWidth(l))
	}
	for i := range lines {
		lines[i] = strings.TrimRight(strings.ReplaceAll(lines[i], "\u00a0", " "), " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// send gives msg to the program, and what comes of it, and draws it.
func (a *app) send(msg tea.Msg) {
	a.t.Helper()
	a.run(a.ui.Update(msg))
	cmd, _ := a.p.Update(msg, a.ui.Frame())
	a.run(cmd)
	a.draw()
}

// run runs cmd, and gives the program what it returns. It doesn't wait for a command that
// only comes back later, such as the next frame of a spinner.
func (a *app) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	got := make(chan tea.Msg, 1)
	go func() { got <- cmd() }()
	select {
	case msg := <-got:
		if cmds, ok := msg.(tea.BatchMsg); ok {
			for _, c := range cmds {
				a.run(c)
			}
		} else if name := fmt.Sprintf("%T", msg); strings.HasPrefix(name, "finder.") || strings.HasPrefix(name, "prompt.found") {
			a.send(msg)
		}
	case <-time.After(500 * time.Millisecond):
	}
}

// paste pastes s.
func (a *app) paste(s string) { a.t.Helper(); a.send(tea.PasteMsg{Content: s}) }

// keys are those that press takes by name. Anything else is typed.
var keys = map[string]tea.KeyPressMsg{
	"tab": {Code: tea.KeyTab}, "enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
	"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift}, "alt+enter": {Code: tea.KeyEnter, Mod: tea.ModAlt},
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
	"home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd}, "backspace": {Code: tea.KeyBackspace},
	"ctrl+z": {Code: 'z', Mod: tea.ModCtrl}, "ctrl+j": {Code: 'j', Mod: tea.ModCtrl},
	"alt+p": {Code: 'p', Mod: tea.ModAlt},
}

// press presses keys, or types them.
func (a *app) press(ks ...string) {
	a.t.Helper()
	for _, k := range ks {
		if msg, ok := keys[k]; ok {
			a.send(msg)
			continue
		}
		for _, r := range k {
			a.send(press(r))
		}
	}
}

// click clicks on the first s on screen.
func (a *app) click(s string) {
	a.t.Helper()
	for y, l := range strings.Split(strings.ReplaceAll(ansi.Strip(a.view().Content), "\u00a0", " "), "\n") {
		before, _, ok := strings.Cut(l, s)
		if !ok {
			continue
		}
		at := tea.Mouse{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft}
		a.send(tea.MouseMotionMsg{X: at.X, Y: at.Y})
		a.send(tea.MouseClickMsg(at))
		a.send(tea.MouseReleaseMsg(at))
		return
	}
	a.t.Fatalf("there's no %q on screen:\n%s", s, a.draw())
}

// eq fails the test unless got is want.
func eq[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

// render draws c on tm, w×h.
func (tm terminal) render(w, h int, c bloom.Child) string {
	ui := bloom.New(bloom.WithTheme(tm.theme))
	ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	return ui.Render(w, h, c)
}

// press returns the key press that types r.
func press(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }
