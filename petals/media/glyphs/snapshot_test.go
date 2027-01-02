// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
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

// draw draws m at w×h with theme t, once it has been on screen. If hover isn't
// negative, the pointer is in that column of the sixth line.
func draw(t *style.Theme, m *Model, w, h, hover int) string {
	r := bloom.New(bloom.WithTheme(t), bloom.WithWidthMethod(ansi.GraphemeWidth))
	r.Render(w, h, m)
	if hover >= 0 {
		r.Update(tea.MouseMotionMsg{X: hover, Y: 5})
	}
	return r.Render(w, h, m)
}

func TestLooks(t *testing.T) {
	t.Parallel()
	for _, th := range themes {
		for _, look := range Looks() {
			for _, size := range [][2]int{{76, 20}, {40, 10}, {20, 5}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", th.name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					m := New(Symbols()...).Look(look)
					m.SetCursor("┃")
					snapshot.RequireEqual(t, draw(th.theme, m, size[0], size[1], 16))
				})
			}
		}
	}
}

func TestStates(t *testing.T) {
	t.Parallel()
	symbols := func() *Model { return New(Symbols()...).Boxed(true).Title("Characters") }
	for _, th := range themes {
		if th.name == "light" {
			continue
		}
		for name, m := range map[string]func() *Model{
			"blurred":      func() *Model { m := symbols(); m.Blur(); return m },
			"searching":    func() *Model { return symbols().OpenFilter().Filter("double arrow") },
			"only-matches": func() *Model { return symbols().Look(Compact).OnlyMatches(true).OpenFilter().Filter("heart") },
			"names-found":  func() *Model { return symbols().Look(Named).Filter("double arrow") },
			"no-match":     func() *Model { return symbols().OpenFilter().Filter("zzq") },
			"none-shown":   func() *Model { return symbols().OnlyMatches(true).OpenFilter().Filter("zzq") },
			"copied":       func() *Model { m := symbols(); m.Copy(); return m },
			"wide":         func() *Model { m := symbols(); m.SetCursor("♈"); return m },
			"unseen": func() *Model {
				m := symbols()
				m.SetCursor("\u200b")
				return m
			},
			"one-set": func() *Model { return New(few()[1]).Look(Named).NameWidth(16).Info("2 icons").Title("Icons") },
			"emoji":   func() *Model { return New(Emoji()...).Boxed(true).SetTone(ToneMedium).OnlyMatches(true).Filter("hand") },
			"bare":    func() *Model { return symbols().HideTabs(true).HideDetails(true) },
		} {
			t.Run(name+"/"+th.name, func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, draw(th.theme, m(), 64, 16, -1))
			})
		}
	}
}
