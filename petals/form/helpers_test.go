// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"strings"
	"testing"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// screen returns s without its styles, and without the spaces at the ends of its
// lines.
func screen(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// press returns the press of key k, for example "enter", "ctrl+s" or a letter.
func press(k string) tea.KeyPressMsg {
	codes := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "up": tea.KeyUp, "down": tea.KeyDown, "right": tea.KeyRight,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "backspace": tea.KeyBackspace, "tab": tea.KeyTab,
	}
	if k == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	if c, ok := codes[k]; ok {
		return tea.KeyPressMsg{Code: c}
	}
	if k == "shift+tab" {
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	}
	if c, ok := strings.CutPrefix(k, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: rune(c[0]), Mod: tea.ModCtrl}
	}
	r, _ := utf8.DecodeRuneInString(k)
	return tea.KeyPressMsg{Code: r, Text: k}
}

// rig is a form in a Root, which routes its keys, in a w×h screen.
type rig struct {
	t     *testing.T
	ui    *bloom.Root
	focus *bloom.Focus
	form  *Form
	w, h  int
	sent  []tea.Msg // the form's messages
	held  []tea.Cmd // what SubmitWith returned, while hold is set
	hold  bool
}

func newRig(t *testing.T, m *Form, w, h int) *rig {
	t.Helper()
	r := &rig{t: t, focus: &bloom.Focus{}, form: m, w: w, h: h}
	theme := style.New(style.Default().Palette(), style.WithMotion(anim.Off))
	r.ui = bloom.New(bloom.WithFocus(r.focus), bloom.WithTheme(theme))
	m.FocusFrom(r.focus)
	r.draw()
	r.do(m.Focus())
	return r
}

func (r *rig) draw() string {
	return screen(r.ui.Render(r.w, r.h, bloom.Column(bloom.Fill(r.form))))
}

// do runs cmd, gives what it sends to the form, and draws the screen. Messages
// that come from timers are dropped, because nothing here waits for them.
func (r *rig) do(cmd tea.Cmd) {
	r.run(cmd)
	r.send(nil)
	r.draw()
}

func (r *rig) send(msg tea.Msg) {
	cmd, _ := r.form.Update(msg, r.ui.Frame())
	r.run(cmd)
}

func (r *rig) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	switch msg := msg.(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			r.run(c)
		}
	case SubmitMsg, CancelMsg:
		r.sent = append(r.sent, msg)
	case submittedMsg:
		if r.hold {
			r.held = append(r.held, func() tea.Msg { return msg })
			return
		}
		r.send(msg)
	case input.ChangeMsg, control.ToggleMsg, control.ChoiceMsg[string], dropdown.ChangeMsg[string]:
		r.send(msg)
	}
}

// keys presses ks, routed by the Root. An item of more than one letter that isn't
// a key is typed.
func (r *rig) keys(ks ...string) *rig {
	r.t.Helper()
	for _, k := range ks {
		msgs := []tea.KeyPressMsg{press(k)}
		if msgs[0].Text != "" && msgs[0].Text != " " && len(k) > 1 {
			msgs = msgs[:0]
			for _, c := range k {
				msgs = append(msgs, press(string(c)))
			}
		}
		for _, msg := range msgs {
			cmd, _ := r.ui.Key(msg)
			r.run(cmd)
			r.send(msg)
			r.draw()
		}
	}
	return r
}

// shows checks that the screen has every one of ss.
func (r *rig) shows(ss ...string) *rig {
	r.t.Helper()
	got := r.draw()
	for _, s := range ss {
		if !strings.Contains(got, s) {
			r.t.Fatalf("the screen doesn't show %q:\n%s", s, got)
		}
	}
	return r
}

func (r *rig) hides(ss ...string) *rig {
	r.t.Helper()
	got := r.draw()
	for _, s := range ss {
		if strings.Contains(got, s) {
			r.t.Fatalf("the screen shows %q:\n%s", s, got)
		}
	}
	return r
}

// on checks that the row with the given label has the focus.
func (r *rig) on(label string) *rig {
	r.t.Helper()
	got := "nothing"
	if row := r.form.current(); row != nil {
		got = row.label
	}
	if got != label {
		r.t.Fatalf("the focus is on %q (%s), want %q:\n%s", got, r.focus.Current(), label, r.draw())
	}
	return r
}

// depths returns a scope for each color depth the frames are drawn in: true color
// with a theme of its own, the terminal's 16 colors, and no color.
func depths() map[string]*style.Theme {
	still := style.WithMotion(anim.Off)
	return map[string]*style.Theme{
		"truecolor": style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		}, style.DepthTrue), still),
		"16":      style.New(style.Default().Palette(), still),
		"nocolor": style.New(style.Derive(style.Colors{}, style.DepthNone), still),
	}
}
