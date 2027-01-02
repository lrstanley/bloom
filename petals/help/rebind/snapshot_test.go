// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

// The expected frames are steep snapshots in testdata. To rewrite them, run
// the tests with UPDATE_SNAPSHOTS=true. They keep glyphs that steep takes for a
// spinner's, such as the mark of a binding.

// themes returns a theme for each depth of color, and a light one.
func themes() map[string]*style.Theme {
	var dark, light [16]color.Color
	for i, hex := range []string{
		"#15161e", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#a9b1d6",
		"#414868", "#ff899d", "#9fe044", "#faba4a", "#8db0ff", "#c7a9ff", "#a4daff", "#c0caf5",
	} {
		dark[i] = lipgloss.Color(hex)
	}
	for i, hex := range []string{
		"#b4b5b9", "#f52a65", "#587539", "#8c6c3e", "#2e7de9", "#9854f1", "#007197", "#6172b0",
		"#a1a6c5", "#ff4774", "#5c8524", "#a27629", "#358aff", "#a463ff", "#007ea8", "#3760bf",
	} {
		light[i] = lipgloss.Color(hex)
	}
	night := style.Colors{Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), ANSI: dark, Paint: true}
	day := style.Colors{Bg: lipgloss.Color("#e1e2e7"), Fg: lipgloss.Color("#3760bf"), ANSI: light, Paint: true}
	still := style.WithMotion(anim.Off)
	return map[string]*style.Theme{
		"truecolor": style.New(style.Derive(night, style.DepthTrue), still),
		"light":     style.New(style.Derive(day, style.DepthTrue), still),
		"256":       style.New(style.Derive(night, style.Depth256), still),
		"16":        style.New(style.Default().Palette(), still),
		"nocolor":   style.New(style.Derive(style.Colors{}, style.DepthNone), still),
	}
}

// marked returns an editor with everything that a binding can have. The cursor is on one that
// has a conflict.
func marked() *Model {
	m := editor(map[string][]string{
		"files.delete": {"k", "ctrl+d"}, "files.down": {"down", "j"}, "files.open": {}, "app.quit": {"ctrl+q"},
	}).Title("Keys").Boxed(true)
	m.SetCursor("files.delete")
	return m
}

// draw draws m at w×h with theme t. The pointer is on the line that has hover in it, unless
// that's empty.
func draw(t *style.Theme, m *Model, w, h int, hover string) string {
	r := bloom.New(bloom.WithTheme(t))
	out := r.Render(w, h, m)
	if hover == "" {
		return out
	}
	for y, line := range strings.Split(ansi.Strip(out), "\n") {
		if strings.Contains(line, hover) {
			r.Update(tea.MouseMotionMsg{X: 5, Y: y})
			break
		}
	}
	return r.Render(w, h, m)
}

func show(c bloom.Child, w, h int) string { return ansi.Strip(bloom.Render(w, h, c)) }

// TestThemes draws the editor in each theme, at rest and while it asks about a key. The
// pointer is over another binding.
func TestThemes(t *testing.T) {
	t.Parallel()
	for name, theme := range themes() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, draw(theme, marked(), 90, 20, "down"), snapshot.WithSpinners(true))
		})
		t.Run(name+"-asked", func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, draw(theme, pressed(marked(), "right", "enter", "j", "enter"), 90, 20, "down"), snapshot.WithSpinners(true))
		})
	}
}

// TestPanes draws the editor in panes of a few sizes.
func TestPanes(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{120, 24}, {60, 20}, {34, 24}, {24, 9}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, draw(themes()["truecolor"], marked(), size[0], size[1], ""), snapshot.WithSpinners(true))
		})
	}
}

// pressed presses keys on m.
func pressed(m *Model, keys ...string) *Model {
	for _, k := range keys {
		m.HandleKey(press(k), nil)
	}
	return m
}

// TestStates draws the editor in its other states.
func TestStates(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"truecolor", "nocolor"} {
		for _, tt := range []struct {
			name, hover string
			keys        []string
			set         func(m *Model)
		}{
			{name: "blurred", set: func(m *Model) { m.Blur() }},
			{name: "add", keys: []string{"right", "right"}},
			{name: "widget", keys: []string{"["}},
			{name: "widget-hovered", hover: "Files"},
			{name: "record", keys: []string{"enter"}},
			{name: "record-sequence", keys: []string{"a", "g", "g"}},
			{name: "record-waits", keys: []string{"a", "g"}},
			{name: "waits", keys: []string{"enter", "g", "enter"}},
			{name: "type", keys: []string{"e", "x", "y"}},
			{name: "type-error", keys: []string{"e", "x", "y", "enter"}},
			{name: "find", keys: []string{"f", "g"}},
			{name: "found", keys: []string{"f", "g", "enter"}},
			{name: "search", keys: []string{"/", "d", "e"}},
			{name: "nothing", set: func(m *Model) { m.Search("zzz") }},
			{name: "modified", keys: []string{"m"}},
			{name: "failed", set: func(m *Model) { m.why = errors.New("the disk is full") }},
		} {
			t.Run(name+"-"+tt.name, func(t *testing.T) {
				t.Parallel()
				m := pressed(marked(), tt.keys...)
				if tt.set != nil {
					tt.set(m)
				}
				snapshot.RequireEqual(t, draw(themes()[name], m, 76, 20, tt.hover), snapshot.WithSpinners(true))
			})
		}
	}
}
