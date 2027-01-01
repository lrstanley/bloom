// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"fmt"
	"image"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To rewrite them, run the
// tests with UPDATE_SNAPSHOTS=true.

var themes = []struct {
	name  string
	theme *style.Theme
}{
	{"truecolor", style.New(style.Derive(style.Colors{Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true}, style.DepthTrue))},
	{"light", style.New(style.Derive(style.Colors{Bg: lipgloss.Color("#fafafa"), Fg: lipgloss.Color("#2a2a2a"), Paint: true}, style.DepthTrue))},
	{"16", style.Default()},
	{"nocolor", style.New(style.Derive(style.Colors{}, style.DepthNone))},
}

// draw draws m at w×h with theme t, after doing each of do to it on screen.
func draw(t *style.Theme, m *Model, w, h int, do ...func(r *bloom.Root)) string {
	r := bloom.New(bloom.WithTheme(t))
	r.Render(w, h, m)
	for _, fn := range do {
		r.Render(w, h, m)
		fn(r)
	}
	r.Render(w, h, m)
	return r.Render(w, h, m)
}

// hover moves the pointer over the card with key k.
func hover(m *Model, k string) func(r *bloom.Root) {
	return func(r *bloom.Root) {
		at, _ := r.Frame().Visible(m.cardID(k))
		r.Update(tea.MouseMotionMsg{X: at.Min.X + 2, Y: at.Min.Y})
	}
}

// dragTo drags the card with key k onto the one with key to, and holds it there.
func dragTo(m *Model, k, to string) func(r *bloom.Root) {
	return func(r *bloom.Root) {
		from, _ := r.Frame().Visible(m.cardID(k))
		at, _ := r.Frame().Visible(m.cardID(to))
		r.Update(down(from.Min.Add(image.Pt(2, 0))))
		r.Update(move(at.Min.Add(image.Pt(2, 0))))
	}
}

func TestLooks(t *testing.T) {
	t.Parallel()
	for _, th := range themes {
		for _, look := range []Look{Outlined, Filled, Compact} {
			for _, size := range [][2]int{{110, 20}, {60, 12}, {18, 9}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", th.name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					m := sample().Look(look)
					snapshot.RequireEqual(t, draw(th.theme, m, size[0], size[1], hover(m, "login")))
				})
			}
		}
	}
}

func TestStates(t *testing.T) {
	t.Parallel()
	type shown struct {
		m  *Model
		do []func(r *bloom.Root)
	}
	for _, th := range themes {
		if th.name == "light" {
			continue
		}
		for name, state := range map[string]func() shown{
			"blurred":   func() shown { m := sample(); m.Blur(); return shown{m: m} },
			"collapsed": func() shown { return shown{m: sample().SetCollapsed("doing", true).SetCollapsed("done", true)} },
			"on-spine": func() shown {
				m := sample()
				m.SetCursor("tls")
				return shown{m: m.SetCollapsed("done", true)}
			},
			"lanes": func() shown { return shown{m: sample().SetLanes(lanes()...).SetCollapsed("done", true)} },
			"folded": func() shown {
				m := sample().SetLanes(lanes()...)
				m.SetCursor("guide")
				return shown{m: m.SetFolded("docs", true)}
			},
			"compact-lanes": func() shown {
				return shown{m: sample().Look(Compact).SetLanes(lanes()...).SetCollapsed("done", true)}
			},
			"dragged": func() shown {
				m := sample()
				return shown{m, []func(*bloom.Root){dragTo(m, "rate", "retry")}}
			},
			"dragged-compact": func() shown {
				m := sample().Look(Compact)
				return shown{m, []func(*bloom.Root){dragTo(m, "rate", "retry")}}
			},
			"empty": func() shown { return shown{m: New(columns()...).EmptyText("nothing here")} },
			"disabled": func() shown {
				m := sample()
				m.SetCursor("deploy")
				return shown{m: m}
			},
			"titles": func() shown { return shown{m: sample().TitleLines(2).ColumnWidth(16, 18)} },
			"scrolled": func() shown {
				m := sample().SetLanes(lanes()...)
				m.SetCursor("leak")
				return shown{m: m}
			},
		} {
			t.Run(name+"/"+th.name, func(t *testing.T) {
				t.Parallel()
				s, h := state(), 20
				if name == "scrolled" {
					h = 9
				}
				snapshot.RequireEqual(t, draw(th.theme, s.m, 110, h, s.do...))
			})
		}
	}
}
