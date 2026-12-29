// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To rewrite them, run
// the tests with UPDATE_SNAPSHOTS=true.

func TestLooks(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Miller, Tree, Single} {
		for _, size := range [][2]int{{110, 14}, {64, 12}, {40, 9}, {24, 4}} {
			t.Run(fmt.Sprintf("%v-%dx%d", look, size[0], size[1]), func(t *testing.T) {
				t.Parallel()
				m := New(project()).At("code/bloom").Look(look).Multiple(true).Boxed(size[0] == 64)
				browse(t, size[0], size[1], m, func(d *desk) {
					if look == Tree {
						d.press("right", "down", "down", "down", "right", "down")
					} else {
						d.press("down", "down", "space")
					}
					snapshot.RequireEqual(t, d.draw())
				})
			})
		}
	}
}

func tinted() *style.Theme {
	return style.New(style.Derive(style.Colors{
		Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
	}, style.DepthTrue), style.WithMotion(anim.Off))
}

func TestStates(t *testing.T) {
	t.Parallel()
	tint := tinted()
	none := style.New(style.Derive(style.Colors{}, style.DepthNone), style.WithMotion(anim.Off))
	for _, tt := range []struct {
		name  string
		theme *style.Theme
		keys  []string
	}{
		{"truecolor", tint, []string{"down", "down", "space"}},
		{"image", tint, []string{"down", "down", "down"}},
		{"no-color", none, []string{"down", "down", "space"}},
		{"filter", nil, []string{"/", "g", "o"}},
		{"concealed", nil, []string{".", "down", "down"}},
		{"jump", nil, []string{"z", "l", "a", "y"}},
		{"bookmarks", nil, []string{"b"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			run := browse
			if tt.theme != nil {
				run = func(t *testing.T, w, h int, m *Model, fn func(d *desk)) {
					t.Helper()
					browseIn(t, tt.theme, w, h, m, fn)
				}
			}
			m := New(project()).At("code/bloom").Multiple(true).Bookmarks(Bookmark{Path: "code/steep", Label: "Steep"})
			run(t, 90, 12, m, func(d *desk) {
				d.press(tt.keys...)
				snapshot.RequireEqual(t, d.draw())
			})
		})
	}
}
