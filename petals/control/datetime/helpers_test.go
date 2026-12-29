// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"strings"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The tests' today is November 28, 2026, a Saturday.
func clock() time.Time { return time.Date(2026, time.November, 28, 15, 0, 0, 0, time.UTC) }

func nov(day int) Date { return NewDate(2026, time.November, day) }
func dec(day int) Date { return NewDate(2026, time.December, day) }

// holidays are the dates that can't be picked in the tests.
func holidays(d Date) (string, bool) {
	switch d {
	case nov(26), nov(27):
		return "Thanksgiving", true
	case dec(24):
		return "", true
	}
	return "", false
}

func events(d Date) string {
	if d == nov(4) || d == dec(9) || d == nov(26) {
		return "2 meetings"
	}
	return ""
}

// screen returns s without its styles, and without the spaces at the ends of
// its lines.
func screen(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// press returns the press of key k, for example "enter" or a letter.
func press(k string) tea.KeyPressMsg {
	codes := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "left": tea.KeyLeft, "right": tea.KeyRight,
		"up": tea.KeyUp, "down": tea.KeyDown, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
		"home": tea.KeyHome, "end": tea.KeyEnd, "backspace": tea.KeyBackspace, "tab": tea.KeyTab,
	}
	if c, ok := codes[k]; ok {
		return tea.KeyPressMsg{Code: c}
	}
	r, _ := utf8.DecodeRuneInString(k)
	return tea.KeyPressMsg{Code: r, Text: k}
}

// run runs cmd and those in the batches it returns, and returns the ChangeMsgs
// among their messages. It gives every message to update, if that isn't nil.
func run(cmd tea.Cmd, update func(tea.Msg) tea.Cmd) []ChangeMsg {
	if cmd == nil {
		return nil
	}
	var out []ChangeMsg
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			out = append(out, run(c, update)...)
		}
	case ChangeMsg:
		out = append(out, msg)
	default:
		if update != nil {
			out = append(out, run(update(msg), update)...)
		}
	}
	return out
}

// keys gives the calendar the keys ks, and returns the changes it sent.
func keys(m *Calendar, ks ...string) []ChangeMsg {
	var out []ChangeMsg
	for _, k := range ks {
		cmd, _ := m.HandleKey(press(k), nil)
		out = append(out, run(cmd, nil)...)
	}
	return out
}

// still returns st with a popover that opens and closes at once, because no
// program runs here to draw the frames of a fade.
func still(st PickerStyles) PickerStyles {
	st.Float.Open, st.Float.Close = style.Transition{}, style.Transition{}
	return st
}

// rig is a picker in a Root, in a slot 34 cells wide on the second row of
// a 60×18 screen.
type rig struct {
	ui    *bloom.Root
	focus *bloom.Focus
	p     *Picker
	sent  []ChangeMsg
}

func newRig(p *Picker) *rig {
	r := &rig{focus: &bloom.Focus{}, p: p}
	r.ui = bloom.New(bloom.WithFocus(r.focus))
	p.SetID("date").FocusFrom(r.focus).Styles(still(p.styles.Get()))
	p.Focus()
	r.draw()
	return r
}

func (r *rig) draw() string {
	return r.ui.Render(60, 18, bloom.Column(
		bloom.Fixed(1, bloom.Text("other").ID("other").Focusable()),
		bloom.Auto(bloom.Row(bloom.Fixed(34, r.p))),
		bloom.Fill(nil),
	))
}

// do runs cmd, and draws the screen.
func (r *rig) do(cmd tea.Cmd) {
	update := func(msg tea.Msg) tea.Cmd { c, _ := r.p.Update(msg, r.ui.Frame()); return c }
	r.sent = append(r.sent, run(cmd, update)...)
	r.sent = append(r.sent, run(update(nil), update)...)
	r.draw()
}

// keys presses ks, routed by the Root.
func (r *rig) keys(ks ...string) *rig {
	for _, k := range ks {
		cmd, _ := r.ui.Key(press(k))
		r.do(cmd)
	}
	return r
}

// depths returns a scope for each color depth the frames are drawn in: true
// color with a theme of its own, the terminal's 16 colors, and no color.
func depths() map[string]style.Scope {
	return map[string]style.Scope{
		"truecolor": style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		}, style.DepthTrue)).On(style.Surface),
		"16":      style.Default().Scope,
		"nocolor": style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope,
	}
}
