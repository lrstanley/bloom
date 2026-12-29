// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package alert

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again,
// run the tests with UPDATE_SNAPSHOTS=true.

// depths returns the themes that frames are drawn in: a true color one with its
// own colors, the terminal's 16 colors, and no color.
func depths() map[string]*style.Theme {
	return map[string]*style.Theme{
		"truecolor": style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		}, style.DepthTrue)),
		"16":      style.New(style.Derive(style.Colors{}, style.Depth16)),
		"nocolor": style.New(style.Derive(style.Colors{}, style.DepthNone)),
	}
}

// TestLooks draws each look with everything an alert can have, focused, with
// only a text, and with only a title.
func TestLooks(t *testing.T) {
	t.Parallel()

	for depth, theme := range depths() {
		for _, look := range Looks() {
			for _, w := range []int{72, 36} {
				t.Run(fmt.Sprintf("%s-%s-%d", depth, look, w), func(t *testing.T) {
					t.Parallel()
					full := func() *Alert {
						return New("Token expires in 2 days").Text("Rotate it before CI starts failing.").
							Tone(style.Warning).Look(look).Dismissible(true).
							Action("Rotate", key.New("t.rotate", "rotate", "r"), nil).
							Action("Later", key.Binding{}, nil)
					}
					focused := full()
					focused.Focus()
					ui := bloom.New(bloom.WithTheme(theme))
					snapshot.RequireEqual(t, ui.Render(w, 24, bloom.Column(
						full(),
						focused,
						New("").Text("Image pull backoff on web-api-7d9f.").Tone(style.Danger).Look(look),
						New("Nothing to report").Tone(style.Neutral).Look(look),
					).Gap(1)))
				})
			}
		}
	}
}

func TestDensity(t *testing.T) {
	t.Parallel()

	for depth, theme := range depths() {
		t.Run(depth, func(t *testing.T) {
			t.Parallel()
			var rows []bloom.Child
			for _, look := range []Look{Soft, Filled, Bar, Bordered, Titled} {
				rows = append(rows, New("Token expires in 2 days").Text("Rotate it before CI starts failing.").
					Tone(style.Warning).Look(look).Density(Comfortable).Dismissible(true).
					Action("Rotate", key.New("t.rotate", "rotate", "r"), nil))
			}
			snapshot.RequireEqual(t, bloom.New(bloom.WithTheme(theme)).Render(48, 38, bloom.Column(rows...).Gap(1)))
		})
	}
}

func TestTones(t *testing.T) {
	t.Parallel()

	for depth, theme := range depths() {
		t.Run(depth, func(t *testing.T) {
			t.Parallel()
			var rows []bloom.Child
			for _, look := range []Look{Soft, Banner, Line} {
				for _, tone := range style.Tones() {
					rows = append(rows, New(tone.String()).Text("what it says").Tone(tone).Look(look).Dismissible(true))
				}
			}
			snapshot.RequireEqual(t, bloom.New(bloom.WithTheme(theme)).Render(40, 28, bloom.Column(rows...)))
		})
	}
}
