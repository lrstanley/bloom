// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"image/color"
	"strings"
	"testing"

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

// fields are those of an issue tracker.
func fields() []Field {
	return []Field{
		{Name: "status", Detail: "open or closed", Strict: true, Values: []Value{
			{Text: "open", Tone: style.Success, Count: 212}, {Text: "closed", Count: 106},
		}},
		{Name: "label", Detail: "what it's about", Tone: style.Danger, Values: []Value{
			{Text: "bug", Count: 128},
			{Text: "build", Count: 34},
			{Text: "breaking", Count: 11},
			{Text: "docs", Tone: style.Info, Count: 96},
			{Text: "good first issue", Count: 7},
		}},
		{Name: "author", Detail: "who opened it", Tone: style.Info, Values: []Value{{Text: "ana"}, {Text: "bot"}}},
		{Name: "age", Detail: "since it was opened", Ordered: true, Hint: "a duration such as 7d", Validate: days},
	}
}

func days(s string) error {
	if n := strings.TrimSuffix(s, "d"); n == s || n == "" || strings.Trim(n, "0123456789") != "" {
		return errDays
	}
	return nil
}

type constError string

func (e constError) Error() string { return string(e) }

const errDays = constError("not a duration")

// app is a program with a field, and with side set, saved searches beside it.
type app struct {
	t     *testing.T
	ui    *bloom.Root
	focus bloom.Focus
	q     *Model
	side  *Saved
	w, h  int

	changes []Query
	submits []SubmitMsg
	saves   [][]Search
}

func newApp(t *testing.T) *app {
	t.Helper()
	a := &app{t: t, w: 72, h: 14, q: New(fields()...).SetID("q")}
	a.ui = bloom.New(bloom.WithFocus(&a.focus), bloom.WithTheme(terminals()["nocolor"].theme))
	a.q.Look(Boxed).FocusFrom(&a.focus).
		OnChange(func(m ChangeMsg) tea.Cmd { a.changes = append(a.changes, m.Query); return nil }).
		OnSubmit(func(m SubmitMsg) tea.Cmd { a.submits = append(a.submits, m); return nil })
	a.focus.Set("q")
	a.ui.Update(tea.WindowSizeMsg{Width: a.w, Height: a.h})
	a.draw()
	return a
}

// saved puts saved searches beside the field.
func (a *app) saved(searches ...Search) *app {
	a.side = NewSaved(a.q, searches...).SetID("side").FocusFrom(&a.focus).
		OnChange(func(m SavedMsg) tea.Cmd { a.saves = append(a.saves, m.Searches); return nil })
	a.draw()
	return a
}

func (a *app) view() tea.View {
	other := bloom.Text("other").ID("other").Focusable()
	field := bloom.Column(bloom.Auto(a.q), bloom.Space(), bloom.Auto(other))
	if a.side == nil {
		return a.ui.View(field)
	}
	return a.ui.View(bloom.Row(bloom.Fill(field), bloom.Fixed(26, a.side)))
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
		lines[i] = strings.TrimRight(strings.ReplaceAll(lines[i], nbsp, " "), " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// send gives msg to the program, runs what follows from it, and draws it.
func (a *app) send(msg tea.Msg) {
	a.t.Helper()
	// Nothing the field sends goes through the program here.
	a.ui.Update(msg)
	a.q.Update(msg, a.ui.Frame())
	if a.side != nil {
		a.side.Update(msg, a.ui.Frame())
	}
	a.draw()
}

// keys are those that press takes by name. Anything else is typed.
var keys = map[string]tea.KeyPressMsg{
	"tab": {Code: tea.KeyTab}, "enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "left": {Code: tea.KeyLeft}, "home": {Code: tea.KeyHome},
	"end": {Code: tea.KeyEnd}, "backspace": {Code: tea.KeyBackspace}, "delete": {Code: tea.KeyDelete},
	"shift+left": {Code: tea.KeyLeft, Mod: tea.ModShift},
	"ctrl+z":     {Code: 'z', Mod: tea.ModCtrl}, "ctrl+w": {Code: 'w', Mod: tea.ModCtrl},
	"ctrl+s": {Code: 's', Mod: tea.ModCtrl}, "ctrl+o": {Code: 'o', Mod: tea.ModCtrl},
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

// click clicks on the first s on screen, n times.
func (a *app) click(s string, n int) {
	a.t.Helper()
	for y, l := range strings.Split(strings.ReplaceAll(ansi.Strip(a.view().Content), nbsp, " "), "\n") {
		before, _, ok := strings.Cut(l, s)
		if !ok {
			continue
		}
		at := tea.Mouse{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft}
		a.send(tea.MouseMotionMsg{X: at.X, Y: at.Y})
		for range n {
			a.send(tea.MouseClickMsg(at))
			a.send(tea.MouseReleaseMsg(at))
		}
		return
	}
	a.t.Fatalf("there's no %q on screen:\n%s", s, a.draw())
}

// want fails the test unless the lines of got are those of want, which start with a line
// break.
func want(t *testing.T, got, want string) {
	t.Helper()
	if want = strings.Trim(want, "\n"); got != want {
		t.Errorf("drew:\n%s\nwant:\n%s", got, want)
	}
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
