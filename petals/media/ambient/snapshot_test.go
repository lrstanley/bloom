// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"getsteep.dev/steep/snapshot"
)

// depths returns a theme for each number of colors.
func depths() map[string]*style.Theme {
	return map[string]*style.Theme{
		"truecolor": truecolor(),
		"light":     themed("#eff1f5", "#4c4f69", style.DepthTrue),
		"256":       themed("#1a1b26", "#c0caf5", style.Depth256),
		"16":        style.New(style.Derive(style.Colors{}, style.Depth16)),
		"nocolor":   style.New(style.Derive(style.Colors{}, style.DepthNone)),
	}
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, th := range depths() {
		for _, s := range Scenes() {
			t.Run(name+"/"+s.String(), func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, bloom.New(bloom.WithTheme(th)).Render(48, 14, New(s)))
			})
		}
	}
}

// The tree as it grows.
func TestBlossomSnapshots(t *testing.T) {
	t.Parallel()
	for name, at := range map[string]time.Duration{"trunk": 2 * time.Second, "branches": 7 * time.Second, "buds": 10 * time.Second} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := New(Blossom)
			b.clock.at = at
			snapshot.RequireEqual(t, bloom.New(bloom.WithTheme(depths()["nocolor"])).Render(64, 20, b))
		})
	}
}
