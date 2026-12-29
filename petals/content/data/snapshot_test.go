// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To rewrite them, run
// the tests with UPDATE_SNAPSHOTS=true.

// draw draws m at w×h with theme t. The pointer hovers the row at hoverY, unless
// hoverY is negative.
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

// explored returns an explorer with values of every type in sight.
func explored(t *testing.T) *Model {
	t.Helper()
	docs := parseDocs(t, pod)
	docs[0].Children[2].Note = "&spec"
	m := New(docs...).Boxed(true).Title("pod.json").Info("1.2 KB")
	m.Reveal(0, ".spec.containers[0].privileged")
	return m
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, theme := range themes() {
		for _, syntax := range []Syntax{JSON, YAML} {
			for _, size := range [][2]int{{64, 18}, {30, 9}} {
				t.Run(fmt.Sprintf("%s-%s-%dx%d", name, syntax, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					m := explored(t).Syntax(syntax)
					snapshot.RequireEqual(t, draw(theme, m, size[0], size[1], 2))
				})
			}
		}
		for _, look := range []Look{Inverted, Arrow} {
			t.Run(name+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				m := explored(t).Look(look).Guides(false)
				snapshot.RequireEqual(t, draw(theme, m, 56, 14, -1))
			})
		}
		t.Run(name+"-filter", func(t *testing.T) {
			t.Parallel()
			m := explored(t).OpenFilter()
			snapshot.RequireEqual(t, draw(theme, m, 56, 6, -1), snapshot.WithSuffix("placeholder"))
			m.Filter("api")
			snapshot.RequireEqual(t, draw(theme, m, 56, 10, -1), snapshot.WithSuffix("text"))
			m.Filter(".spec.containers[] | select(.privileged)")
			snapshot.RequireEqual(t, draw(theme, m, 56, 10, -1), snapshot.WithSuffix("expression"))
			m.Filter(".spec.containers[] | select(.privileged")
			snapshot.RequireEqual(t, draw(theme, m, 56, 10, -1), snapshot.WithSuffix("error"))
			m.Filter(".nope").Blur()
			snapshot.RequireEqual(t, draw(theme, m, 56, 6, -1), snapshot.WithSuffix("nothing"))
		})
	}
	t.Run("empty", func(t *testing.T) {
		t.Parallel()
		m := New().Empty("No file is open", "o opens one")
		snapshot.RequireEqual(t, draw(style.Default(), m, 30, 4, -1))
	})
}
