// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package kv

import (
	"fmt"
	"image/color"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To rewrite them, run
// the tests with UPDATE_SNAPSHOTS=true. They keep glyphs that steep takes for a
// spinner's, such as the mark of a status.

// themes returns a theme in 24-bit color, one in the terminal's own 16 colors,
// and one without colors.
func themes() map[string]*style.Theme {
	var ansi [16]color.Color
	for i, hex := range []string{
		"#15161e", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#a9b1d6",
		"#414868", "#ff899d", "#9fe044", "#faba4a", "#8db0ff", "#c7a9ff", "#a4daff", "#c0caf5",
	} {
		ansi[i] = lipgloss.Color(hex)
	}
	return map[string]*style.Theme{
		"truecolor": style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), ANSI: ansi, Paint: true,
		}, style.DepthTrue)),
		"16":      style.Default(),
		"nocolor": style.New(style.Derive(style.Colors{}, style.DepthNone)),
	}
}

// details returns items with everything that an item can have.
func details() []Item {
	return []Item{
		Heading("Deployment"),
		{Label: "status", Value: "running", Mark: "●", Tone: style.Success, Note: "since 3d ago"},
		{Label: "image", Value: "ghcr.io/acme/api-gateway:2.4.1@sha256:9f3a2b7c55d1", Wide: true},
		{Label: "replicas", Value: "3 / 3"},
		{Label: "endpoint", Value: "https://api.acme.dev", Tone: style.Info},
		{Label: "cpu", Child: bloom.Text("██████░░░░")},
		{Label: "owner"},
		Heading("Access"),
		{Label: "db url", Value: "postgres://gateway@db/prod", Secret: true},
		{Label: "api key", Value: token, Secret: true},
		{Label: "labels", Wide: true, Badges: []Badge{
			{Text: "team:core", Tone: style.Danger}, {Text: "tier:edge", Tone: style.Info}, {Text: "pci"},
		}},
	}
}

// draw draws m at w×h with theme t. The pointer is over the row at hoverY, unless
// that's negative.
func draw(t *style.Theme, m *Model, w, h, hoverY int) string {
	clock := time.Unix(1000, 0)
	m.now = func() time.Time { return clock }
	m.Reveal("api key")
	r := bloom.New(bloom.WithTheme(t))
	r.Render(w, h, m)
	if hoverY >= 0 {
		r.Update(tea.MouseMotionMsg{X: 1, Y: hoverY})
	}
	return r.Render(w, h, m)
}

// TestLooks draws each look in one column and in two, in a pane that's too
// narrow for its values, and wrapped. The cursor is on the status, and the
// pointer over the row under it.
func TestLooks(t *testing.T) {
	t.Parallel()
	for name, theme := range themes() {
		for _, look := range []Look{LabelsLeft, LabelsRight} {
			for _, tt := range []struct {
				name       string
				cols, w, h int
				wrap       bool
			}{
				{"60x11", 1, 60, 11, false},
				{"two-columns-76x9", 2, 76, 9, false},
				{"narrow-26x11", 2, 26, 11, false},
				{"wrap-36x14", 1, 36, 14, true},
			} {
				t.Run(fmt.Sprintf("%s-%s-%s", name, look, tt.name), func(t *testing.T) {
					t.Parallel()
					m := New(details()...).Look(look).Columns(tt.cols).Wrap(tt.wrap)
					m.Focus()
					snapshot.RequireEqual(t, draw(theme, m, tt.w, tt.h, 2), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

// TestStates draws the cursor's row in its other states, in each depth of color.
func TestStates(t *testing.T) {
	t.Parallel()
	for name, theme := range themes() {
		for _, tt := range []struct {
			name, cursor string
			set          func(m *Model)
		}{
			{"blurred", "status", (*Model).Blur},
			{"copied", "status", func(m *Model) { m.Copy("status") }},
			{"copied-cut", "image", func(m *Model) { m.Copy("image") }},
			{"badges", "labels", func(*Model) {}},
			{"revealed", "api key", func(*Model) {}},
			{"hidden", "db url", func(*Model) {}},
		} {
			t.Run(name+"-"+tt.name, func(t *testing.T) {
				t.Parallel()
				m := New(details()...)
				m.now = func() time.Time { return time.Unix(1000, 0) }
				m.Focus()
				m.SetCursor(tt.cursor)
				tt.set(m)
				snapshot.RequireEqual(t, draw(theme, m, 48, 11, -1), snapshot.WithSpinners(true))
			})
		}
	}
}
