// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To rewrite them, run the
// tests with UPDATE_SNAPSHOTS=true.

// draw draws m at w×h, with theme t. If over isn't empty, the pointer is over the
// card of the item with that key.
func draw(t *style.Theme, m *Model, w, h int, over string) string {
	r := bloom.New(bloom.WithTheme(t))
	r.Render(w, h, m)
	if over != "" {
		was := cursorKey(m)
		m.SetCursor(over)
		r.Render(w, h, m)
		at, _ := m.Collection().CursorRect(r.Frame())
		m.SetCursor(was)
		r.Render(w, h, m)
		r.Update(tea.MouseMotionMsg{X: at.Min.X + 2, Y: at.Min.Y + 1})
	}
	return r.Render(w, h, m)
}

var themes = []struct {
	name  string
	theme *style.Theme
}{
	{"truecolor", style.New(style.Derive(style.Colors{Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true}, style.DepthTrue))},
	{"light", style.New(style.Derive(style.Colors{Bg: lipgloss.Color("#fafafa"), Fg: lipgloss.Color("#2a2a2a"), Paint: true}, style.DepthTrue))},
	{"16", style.Default()},
	{"nocolor", style.New(style.Derive(style.Colors{}, style.DepthNone))},
}

func TestLooks(t *testing.T) {
	t.Parallel()
	for _, th := range themes {
		for _, look := range []Look{Outlined, Filled, Compact} {
			for _, size := range [][2]int{{84, 20}, {54, 20}, {22, 9}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", th.name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					m := New(services()).Look(look).Actions(action("edit", "e"))
					snapshot.RequireEqual(t, draw(th.theme, m, size[0], size[1], "auth"))
				})
			}
		}
	}
}

func TestStates(t *testing.T) {
	t.Parallel()
	for _, th := range themes {
		if th.name == "light" {
			continue
		}
		for name, m := range map[string]func() *Model{
			"blurred": func() *Model { m := New(services()); m.Blur(); return m },
			"marked": func() *Model {
				return New(services()).Selection(SelectMultiple).SetSelected("gw", "auth", "web").Title("Services").Boxed(true)
			},
			"chosen":    func() *Model { return New(services()).Selection(SelectSingle).SetSelected("auth") },
			"filtering": func() *Model { return New(services()).Boxed(true).Title("Services").OpenFilter().Filter("ap") },
			"no-match":  func() *Model { return New(services()).NoMatch("No services match").Filter("zzq") },
			"meta":      func() *Model { m := New(services()).MetaLines(2); m.SetCursor("billing"); return m },
			"fixed":     func() *Model { return New(services()).CardWidth(24, 24).Info("6 services").Title("Services") },
			"danger":    func() *Model { m := New(services()[5:]); m.SetCursor("drop"); return m },
			"scrolled": func() *Model {
				m := New(services()).CardWidth(40, 0).Sticky(true).Boxed(true)
				m.SetCursor("mock")
				return m
			},
			"on-raised": func() *Model { return New(services()).Look(Filled) },
		} {
			t.Run(name+"/"+th.name, func(t *testing.T) {
				t.Parallel()
				if name == "on-raised" {
					raised := th.theme.On(style.Raised)
					r := bloom.New(bloom.WithTheme(th.theme))
					snapshot.RequireEqual(t, r.Render(84, 14, bloom.Box(raised.Fill().Padding(1, 2), m()).Theme(raised)))
					return
				}
				snapshot.RequireEqual(t, draw(th.theme, m(), 84, 14, ""))
			})
		}
	}
}
