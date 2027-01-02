// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, scale := range []Scale{Continuous(), Quantiles(4)} {
			for _, size := range [][2]int{{70, 12}, {40, 8}, {18, 8}} {
				for _, focused := range []bool{false, true} {
					widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						m := New(NewMatrix(
							Row{Label: heart + " first " + heart, Values: []float64{1, 2, 3, 4, 5}},
							Row{Label: "second", Values: []float64{5, 4, 3, 2, 1}},
							Row{Label: heart + heart, Values: []float64{2, 3, 9, 3, 2}},
						).Columns(heart, "b", heart+"c", "d", "e"+heart)).
							Look(look).Scale(scale).CellSize(5, 1).LegendText(heart+" low", "high "+heart).
							Caption(heart + " caption").Format(func(v float64) string { return feedback.Number(v) + heart }).
							Tip(func(c Cell) bloom.Child { return bloom.Text(c.Label) })
						if focused {
							m.Focus()
						}
						return func() bloom.Child { return m }, nil
					})
				}
			}
		}
	}
	// As high and as wide as it needs, which it says before it's laid out.
	widthtest.Check(t, 60, 10, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		m := New(NewMatrix(Row{Label: heart + heart + heart, Values: []float64{1, 2, 3}})).Legend(false).Readout(false)
		return func() bloom.Child { return bloom.Row(bloom.Auto(m), bloom.Auto(bloom.Text("beside it"))) }, nil
	})
	widthtest.Check(t, 30, 6, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		m := New(nil).EmptyText(heart + " no data " + heart)
		return func() bloom.Child { return bloom.Row(bloom.Auto(m), bloom.Auto(bloom.Text("beside it"))) }, nil
	})
}
