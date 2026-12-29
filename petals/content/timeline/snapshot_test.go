// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timeline

import (
	"errors"
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To rewrite them, run
// the tests with UPDATE_SNAPSHOTS=true. WithSpinners keeps the dots as they are,
// which steep takes for a spinner's.

// draw draws m at w×h in a Root with theme t. The pointer hovers the row at
// hoverY, unless hoverY is negative.
func draw(t *style.Theme, m *Model, w, h, hoverY int) string {
	r := bloom.New(bloom.WithTheme(t))
	r.Render(w, h, m)
	if hoverY >= 0 {
		r.Update(tea.MouseMotionMsg{X: w / 2, Y: hoverY})
	}
	return r.Render(w, h, m)
}

func themes() map[string]*style.Theme {
	colors := style.Colors{Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true}
	return map[string]*style.Theme{
		"16":        style.Default(), // the terminal's own colors
		"truecolor": style.New(style.Derive(colors, style.DepthTrue)),
		"nocolor":   style.New(style.Derive(style.Colors{}, style.DepthNone)),
	}
}

func TestLooks(t *testing.T) {
	t.Parallel()

	for name, theme := range themes() {
		for _, look := range []Look{Rail, Alternating, Brief} {
			for _, size := range [][2]int{{80, 18}, {30, 9}} {
				t.Run(fmt.Sprintf("%s-%s-%dx%d", name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					m := feed().Title("Activity").Info("acme/payments").Boxed(true).Look(look).
						SetExpanded(true, "ci").More("load 20 more")
					m.SetCursor("ci")
					snapshot.RequireEqual(t, draw(theme, m, size[0], size[1], 2), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestComfortable(t *testing.T) {
	t.Parallel()

	for _, look := range []Look{Rail, Alternating, Brief} {
		t.Run(look.String(), func(t *testing.T) {
			t.Parallel()
			m := feed().Look(look).Density(Comfortable).SetExpanded(true, "review").More("load 20 more")
			snapshot.RequireEqual(t, draw(style.Default(), m, 80, 28, -1), snapshot.WithSpinners(true))
		})
	}
}

func TestStates(t *testing.T) {
	t.Parallel()

	for name, build := range map[string]func() *Model{
		"filter":  func() *Model { return feed().Boxed(true).Title("Activity").OpenFilter().Filter("mar") },
		"nomatch": func() *Model { return feed().NoMatch("No events match").Filter("zzz") },
		"empty":   func() *Model { return at(New()).Empty("Nothing happened yet", "n makes something happen") },
		"failed":  func() *Model { return feed().More("load 20 more").LoadFailed(errors.New("connection refused")) },
		"exact":   func() *Model { return feed().ExactTimes(true) },
		"tones": func() *Model {
			return at(New(
				Event{Time: noon, Action: "neutral"},
				Event{Time: noon, Action: "primary", Tone: style.Primary},
				Event{Time: noon, Action: "secondary", Tone: style.Secondary},
				Event{Time: noon, Action: "info", Tone: style.Info},
				Event{Time: noon, Action: "success", Tone: style.Success},
				Event{Time: noon, Action: "warning", Tone: style.Warning},
				Event{Time: noon, Action: "danger", Tone: style.Danger},
				Event{Time: noon, Action: "a mark of its own", Mark: "✎", Tone: style.Info},
			))
		},
	} {
		for theme, th := range themes() {
			t.Run(name+"-"+theme, func(t *testing.T) {
				t.Parallel()
				m := build()
				if name != "filter" {
					m.Blur()
				}
				snapshot.RequireEqual(t, draw(th, m, 50, 15, -1), snapshot.WithSpinners(true))
			})
		}
	}
}
