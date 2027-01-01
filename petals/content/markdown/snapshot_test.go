// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To rewrite them, run the tests
// with UPDATE_SNAPSHOTS=true.

// draw draws v at w×h in a Root with theme t, after what do does to it.
func draw(t *style.Theme, v *View, w, h int, do func(r *bloom.Root)) string {
	r := bloom.New(bloom.WithTheme(t))
	r.Render(w, h, v)
	if do != nil {
		do(r)
	}
	return r.Render(w, h, v)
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
		for look, looks := range map[Look]string{Rich: "rich", Plain: "plain"} {
			for _, size := range [][2]int{{90, 104}, {34, 24}} {
				t.Run(fmt.Sprintf("%s-%s-%dx%d", name, looks, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					v := New(guide(t)).Title("guide.md").Boxed(true).Sidebar(Left).Look(look)
					snapshot.RequireEqual(t, draw(theme, v, size[0], size[1], nil))
				})
			}
		}
	}
}

func TestStates(t *testing.T) {
	t.Parallel()

	type state struct {
		view func() *View
		do   func(v *View, r *bloom.Root)
	}
	for name, s := range map[string]state{
		"find": {
			func() *View { return New(guide(t)).Boxed(true) },
			func(v *View, _ *bloom.Root) {
				v.OpenFind()
				_ = v.Find(code.Query{Text: "row"})
			},
		},
		"link": {
			func() *View { return New(guide(t)) },
			func(v *View, _ *bloom.Root) { v.stepTarget(true); v.stepTarget(true) },
		},
		"code": {
			func() *View { return New(guide(t)) },
			func(v *View, _ *bloom.Root) {
				for range 4 {
					v.stepTarget(true)
				}
			},
		},
		"hover": {
			func() *View { return New(guide(t)) },
			func(_ *View, r *bloom.Root) { r.Update(tea.MouseMotionMsg{X: 3, Y: 4}) },
		},
		"title": {
			func() *View {
				return New(guide(t)).Title("guide.md").Foot(bloom.Text("/ search  t contents"), bloom.Text("y copy"))
			},
			func(v *View, _ *bloom.Root) { v.GoTo("layout") },
		},
		"right": {func() *View { return New(guide(t)).Sidebar(Right).MaxWidth(30) }, nil},
		"blurred": {
			func() *View { v := New(guide(t)).Boxed(true).Sidebar(Left); v.Blur(); return v }, nil,
		},
	} {
		for theme, th := range themes() {
			t.Run(name+"-"+theme, func(t *testing.T) {
				t.Parallel()
				v := s.view()
				snapshot.RequireEqual(t, draw(th, v, 64, 16, func(r *bloom.Root) {
					if s.do != nil {
						s.do(v, r)
					}
				}))
			})
		}
	}
}

func TestDrawer(t *testing.T) {
	t.Parallel()

	for name, theme := range themes() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := New(guide(t)).Boxed(true).Sidebar(Left)
			snapshot.RequireEqual(t, draw(theme, v, 46, 14, func(*bloom.Root) { v.toContents() }))
		})
	}
}
