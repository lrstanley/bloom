// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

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
// spinner's, such as the mark of a setting.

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

// marked returns settings with everything that one can have.
func marked() *Model {
	m := editor(new(config)).Title("Settings").Boxed(true)
	m.byKey["save"].Overridden("$SAVE")
	m.byKey["spaces"].Tag("restart")
	m.byKey["contrast"].Locked("managed by ACME")
	m.measure() // the tag makes the labels wider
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

// TestLooks draws each look. The cursor is on the first setting, and the pointer over another.
func TestLooks(t *testing.T) {
	t.Parallel()
	for name, theme := range themes() {
		for _, look := range Looks() {
			t.Run(fmt.Sprintf("%s-%s", name, look), func(t *testing.T) {
				t.Parallel()
				out := draw(theme, marked().Look(look), 76, 26, "Word wrap")
				snapshot.RequireEqual(t, out, snapshot.WithSpinners(true))
			})
		}
	}
}

// TestArrangements draws each arrangement, in a wide and in a narrow pane.
func TestArrangements(t *testing.T) {
	t.Parallel()
	for _, a := range Arrangements() {
		for _, look := range Looks() {
			for _, w := range []int{84, 32} {
				t.Run(fmt.Sprintf("%s-%s-%d", a, look, w), func(t *testing.T) {
					t.Parallel()
					out := draw(themes()["truecolor"], marked().Arrange(a).Look(look), w, 20, "")
					snapshot.RequireEqual(t, out, snapshot.WithSpinners(true))
				})
			}
		}
	}
}

// TestAlign draws the labels and the controls at each place in their columns.
func TestAlign(t *testing.T) {
	t.Parallel()
	at := map[string]lipgloss.Position{"left": lipgloss.Left, "center": lipgloss.Center, "right": lipgloss.Right}
	for _, look := range []Look{Lines, Grid} {
		for _, tt := range [][2]string{{"right", "left"}, {"left", "center"}, {"left", "right"}, {"center", "center"}} {
			t.Run(fmt.Sprintf("%s-%s-%s", look, tt[0], tt[1]), func(t *testing.T) {
				t.Parallel()
				m := marked().Look(look).Align(at[tt[0]], at[tt[1]])
				snapshot.RequireEqual(t, draw(themes()["truecolor"], m, 76, 20, "Word wrap"), snapshot.WithSpinners(true))
			})
		}
	}
}

// TestStates draws the inspector in its other states.
func TestStates(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"truecolor", "nocolor"} {
		for _, tt := range []struct {
			name, hover string
			set         func(m *Model)
		}{
			{"blurred", "", func(m *Model) { m.Blur() }},
			{"category", "", func(m *Model) { m.Fold("Files", true).Show("Editor") }},
			{"category-hovered", "Editor", func(*Model) {}},
			{"edit", "", func(m *Model) {
				m.SetCursor("exclude")
				m.Change()
			}},
			{"search", "", func(m *Model) {
				m.OpenSearch()
				m.Search("s e")
			}},
			{"search-split", "", func(m *Model) { m.Arrange(Split).Search("the") }},
			{"nothing", "", func(m *Model) { m.Search("zzz") }},
			{"modified", "", func(m *Model) { m.OnlyModified(true) }},
			{"categories", "", func(m *Model) {
				m.Arrange(Split)
				m.setPart(pagesPart)
			}},
			{"errors", "", func(m *Model) {
				m.SetErr(errors.Join(At("lang", errors.New("there's no such command")), errors.New("the disk is full")))
				m.byKey["lang"].failed = true
			}},
			{"locked", "", func(m *Model) {
				now := time.Unix(1000, 0)
				m.now = func() time.Time { return now }
				m.SetCursor("contrast")
				m.Change()
			}},
		} {
			t.Run(name+"-"+tt.name, func(t *testing.T) {
				t.Parallel()
				m := marked()
				tt.set(m)
				snapshot.RequireEqual(t, draw(themes()[name], m, 76, 24, tt.hover), snapshot.WithSpinners(true))
			})
		}
	}
}
