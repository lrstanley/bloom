// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package blank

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

func sample(k Kind) *Slate {
	return New(k, "Couldn't load runs").Text("The server took more than ten seconds to answer.").
		Action("Retry", key.New("t.retry", "retry", "r"), nil).
		Action("Back", key.Binding{}, nil).
		Details("GET /runs: context deadline exceeded\nattempt 3 of 3")
}

// TestKinds draws every kind in both looks, with its first button focused in the
// compact one.
func TestKinds(t *testing.T) {
	t.Parallel()

	for depth, theme := range depths() {
		for _, k := range Kinds() {
			t.Run(fmt.Sprintf("%s-%s", depth, k), func(t *testing.T) {
				t.Parallel()
				focused := sample(k).Look(Compact)
				focused.Focus()
				snapshot.RequireEqual(t, bloom.New(bloom.WithTheme(theme)).Render(60, 15, bloom.Column(
					bloom.Fixed(12, sample(k)),
					bloom.Fixed(1, nil),
					sample(k).Look(Compact),
					focused,
				)))
			})
		}
	}
}

// TestDetails draws the details in panes of a few sizes.
func TestDetails(t *testing.T) {
	t.Parallel()

	for depth, theme := range depths() {
		for _, size := range []bloom.Size{{W: 60, H: 16}, {W: 60, H: 8}, {W: 30, H: 16}} {
			t.Run(fmt.Sprintf("%s-%s", depth, size), func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, bloom.New(bloom.WithTheme(theme)).Render(size.W, size.H, sample(Failed).SetOpen(true)))
			})
		}
	}
}
