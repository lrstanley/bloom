// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"regexp"
	"strings"
	"testing"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// plain returns s without its styles, and without the spaces at the ends of its lines.
func plain(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// press returns the press of key k, for example "enter" or a letter.
func press(k string) tea.KeyPressMsg {
	switch k {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	}
	if c, ok := strings.CutPrefix(k, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: rune(c[0]), Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: rune(k[0]), Text: k}
}

// depths returns a theme for each depth of color, all without motion.
func depths() map[string]*style.Theme {
	still := style.WithMotion(anim.Off)
	return map[string]*style.Theme{
		"truecolor": style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"),
		}, style.DepthTrue), still),
		"16":      style.New(style.Default().Palette(), still),
		"nocolor": style.New(style.Derive(style.Colors{}, style.DepthNone), still),
	}
}

// drawn returns a session that draws as if in a terminal, without one.
func drawn() *Session {
	s := New().Output(&strings.Builder{}).Theme(depths()["16"])
	s.tty, s.colors = true, colorprofile.TrueColor
	return s
}

// rig is a screen in its program, without a terminal.
type rig struct {
	t *testing.T
	p *program
}

func newRig(t *testing.T, s *Session, sc screen, w, h int) *rig {
	t.Helper()
	r := &rig{t, newProgram(s, sc)}
	r.p.Init()
	r.send(tea.WindowSizeMsg{Width: w, Height: h})
	r.p.View() // the hints are those of the frame before
	return r
}

// asks returns a rig that asks q.
func asks[T any](t *testing.T, q *Question[T]) (*rig, *asking[T]) {
	t.Helper()
	a := newAsking(q, q.s.st())
	return newRig(t, q.s, a, 72, 20), a
}

func (r *rig) send(msgs ...tea.Msg) *rig {
	for _, msg := range msgs {
		r.p.Update(msg)
		r.p.View()
	}
	return r
}

func (r *rig) keys(ks ...string) *rig {
	for _, k := range ks {
		r.send(press(k))
	}
	return r
}

func (r *rig) view() string { return r.p.View().Content }

// shows fails the test unless the screen has want on it.
func (r *rig) shows(want string) *rig {
	r.t.Helper()
	if got := plain(r.view()); !strings.Contains(got, want) {
		r.t.Errorf("no %q in:\n%s", want, got)
	}
	return r
}

var took = regexp.MustCompile(`\d+\.\ds`)

// timeless returns s with each time that work took replaced.
func timeless(s string) string { return took.ReplaceAllString(s, "0.0s") }
