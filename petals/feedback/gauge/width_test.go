// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

// checkWidth checks what build returns, which draws heart, at w×h.
func checkWidth(t *testing.T, w, h int, build func(heart string) bloom.Child) {
	t.Helper()
	widthtest.Check(t, w, h, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		c := build(heart)
		return func() bloom.Child { return c }, nil
	})
}

// hearts returns a format with heart around the value.
func hearts(heart string) Format {
	return func(v, _ float64) string { return fmt.Sprintf("%s%.0f%s", heart, v, heart) }
}

// heartLevels puts heart in the marks of l.
func heartLevels(l Levels, heart string) Levels {
	l.Warn.Mark, l.Danger.Mark = heart, heart+heart
	return l
}

func TestArcWidth(t *testing.T) {
	t.Parallel()
	for _, sweep := range []float64{180, 270} {
		for w := 5; w < 30; w++ {
			checkWidth(t, w, 9, func(heart string) bloom.Child {
				return NewArc(heart+" of "+heart).Sweep(sweep).Thresholds(0.5, 0.7).Max(100).Format(hearts(heart)).
					StylesFunc(func(sc style.Scope) ArcStyles {
						st := ArcStylesFor(sc)
						st.Levels = heartLevels(st.Levels, heart)
						return st
					}).Set(72)
			})
		}
	}
}

func TestMetersWidth(t *testing.T) {
	t.Parallel()
	for _, vertical := range []bool{false, true} {
		for w := 12; w < 50; w++ {
			checkWidth(t, w, 6, func(heart string) bloom.Child {
				return NewMeters(
					Meter{Label: heart + " disk " + heart, Value: 72, Max: 100},
					Meter{Label: "mem", Value: 41, Max: 100},
					Meter{Label: "sw" + heart, Value: 90, Max: 100},
				).Vertical(vertical).Thresholds(0.5, 0.8).Format(hearts(heart)).StylesFunc(func(sc style.Scope) MetersStyles {
					st := DefaultMetersStyles(sc)
					st.Levels = heartLevels(st.Levels, heart)
					return st
				})
			})
		}
	}
}

func TestSplitWidth(t *testing.T) {
	t.Parallel()
	for _, legend := range []Legend{LegendWrap, LegendList} {
		for _, w := range []int{60, 30, 12} {
			checkWidth(t, w, 8, func(heart string) bloom.Child {
				return NewSplit(
					Part{Label: heart + " used " + heart, Value: 40},
					Part{Label: "cached", Value: 9},
				).Total(100).Rest("free " + heart).Legend(legend).Format(func(v, most float64) string {
					if v < 10 {
						return "few"
					}
					return hearts(heart)(v, most)
				}).StylesFunc(func(sc style.Scope) SplitStyles {
					st := SplitStylesFor(sc)
					st.Parts = []Swatch{{Glyph: heart}, {Glyph: "▒"}}
					return st
				})
			})
		}
	}
}
