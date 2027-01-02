// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/datetime"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	day := func(d int) datetime.Date { return datetime.NewDate(2026, time.March, d) }
	for _, look := range Looks() {
		for _, scale := range Scales() {
			for _, size := range [][2]int{{110, 14}, {60, 14}, {34, 8}} {
				widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					m := New(
						Task{Text: heart + " plan " + heart, Start: day(20), End: day(27), Progress: 0.5},
						Task{Text: "build " + heart + heart, Group: heart + " group", Start: day(24), End: day(31), Tone: style.Danger, After: []string{heart + " plan " + heart}},
						Task{Text: heart + heart + " a much longer name of a task", Group: heart + " group", Start: day(30), End: day(31)},
						Task{Text: "ship " + heart, Group: heart + " group", Start: day(31), Milestone: true},
					).Title(heart + " the title").SetScale(scale).
						Clock(func() time.Time { return time.Date(2026, time.March, 29, 12, 0, 0, 0, time.UTC) })
					m.StylesFunc(func(sc style.Scope) Styles {
						st := StylesFor(sc, look, style.Primary)
						st.Rows.Lead, st.Rows.LeadTail = heart, " "
						for t, b := range st.Bars {
							b.Mark = heart
							st.Bars[t] = b
						}
						return st
					})
					m.Focus()
					m.SetCursor("build " + heart + heart)
					return func() bloom.Child { return m }, nil
				})
			}
		}
	}
	widthtest.Check(t, 30, 6, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		m := New().EmptyText(heart + " no tasks " + heart)
		return func() bloom.Child { return m }, nil
	})
}
