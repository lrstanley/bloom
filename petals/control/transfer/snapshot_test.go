// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	"getsteep.dev/steep/snapshot"
)

// TestSnapshots draws items marked on both sides, with the focus on the
// available one.
func TestSnapshots(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		for name, size := range map[string][2]int{"beside": {72, 10}, "stacked": {36, 16}, "short": {60, 4}} {
			t.Run(depth+"-"+name, func(t *testing.T) {
				t.Parallel()
				m := New(tools()).SetValue([]string{"trim", "ruff"}).Titles("Available", "Enabled").
					StylesFunc(func(style.Scope) Styles { return DefaultStyles(sc) })
				r := newRig(t, m, size[0], size[1])
				r.keys("space", "down", "space")
				snapshot.RequireEqual(t, r.ui.Render(r.w, r.h, m))
			})
		}
	}
}

func TestLookSnapshots(t *testing.T) {
	t.Parallel()

	sc := depths()["truecolor"]
	for _, look := range []list.Look{list.Bar, list.Inverted, list.Arrow} {
		t.Run(look.String(), func(t *testing.T) {
			t.Parallel()
			m := New(groups()).SourceOrder(true).SetValue([]string{"Go", "CSS"}).
				Boxed(false).Look(look).Density(list.Comfortable)
			snapshot.RequireEqual(t, bloom.New(bloom.WithTheme(sc.Theme())).Render(64, 14, m))
		})
	}
}
