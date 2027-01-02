// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	for _, look := range Looks() {
		for _, size := range [][2]int{{70, 16}, {40, 10}, {24, 8}} {
			for _, pointed := range []bool{false, true} {
				widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					unit := func(v float64) string { return feedback.Number(v) + heart }
					m := New(
						Ridge{Label: heart + " first " + heart, Values: []float64{1, 2, 3, 2, 1}},
						Ridge{Label: "second", Values: []float64{1, 5, 3, 8, 1}},
						Ridge{Label: heart + heart, Values: []float64{1, 2, 9, 2, 1}},
					).Look(look).Axis(chart.Linear().Range(0, 100).Format(unit)).Format(unit).
						Highlight(50, 100, style.Danger)
					m.now = func() time.Time { return now }
					m.Focus()
					return func() bloom.Child { return m }, func(tea.Msg) tea.Cmd {
						if pointed {
							m.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnd})
						}
						return nil
					}
				})
			}
		}
	}
	widthtest.Check(t, 30, 6, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		m := New().EmptyText(heart + " no data " + heart)
		return func() bloom.Child { return m }, nil
	})
}
