// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer

import (
	"image/color"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"bloomfx.dev/bloom"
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
		}, style.DepthTrue)), colorprofile.TrueColor},
		"16":      {style.New(style.Derive(style.Colors{}, style.Depth16)), colorprofile.ANSI},
		"nocolor": {style.New(style.Derive(style.Colors{}, style.DepthNone)), colorprofile.ASCII},
	}
}

func (tm terminal) render(w, h int, c bloom.Child) string {
	ui := bloom.New(bloom.WithTheme(tm.theme))
	ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	return ui.Render(w, h, c)
}

// plain draws c without styles, and without the spaces at the ends of lines.
func plain(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// want fails the test unless got is the lines of want, which start with a line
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

// inTime runs fn where time only moves while everything waits.
func inTime(t *testing.T, fn func(t *testing.T)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, fn)
}

// play runs cmd and what follows from it, one after another, until at least d has
// passed. It returns how often the timer changed by then, and the messages that
// weren't its own.
func play(tm *Timer, cmd tea.Cmd, d time.Duration) (ticks int, others []tea.Msg) {
	end := time.Now().Add(d)
	for cmd != nil {
		msg := cmd()
		if time.Now().After(end) {
			break
		}
		next, ok := tm.Update(msg)
		if ok {
			ticks++
		} else {
			others = append(others, msg)
		}
		cmd = next
	}
	return ticks, others
}
