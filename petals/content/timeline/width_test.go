// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timeline

import (
	"errors"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 14, 15, 0, 0, 0, time.UTC)
	// marked puts a heart in the glyphs.
	marked := func(heart string, look Look, density Density) func(sc style.Scope) Styles {
		return func(sc style.Scope) Styles {
			st := StylesFor(sc, look, density)
			st.Rows.Lead, st.Rows.LeadTail = heart, heart
			st.Rows.Expanded, st.Rows.Collapsed = heart, heart
			st.Line, st.LineStart, st.MoreMark, st.FailedMark = heart, heart, heart, heart
			dot := func(style.Tone) Dot { return Dot{Glyph: heart} }
			st.Dot, st.CursorDot = dot, dot
			return st
		}
	}
	for name, with := range map[string]func(m *Model, heart string, look Look, density Density) *Model{
		"plain": func(m *Model, _ string, _ Look, _ Density) *Model { return m },
		"marked": func(m *Model, heart string, look Look, density Density) *Model {
			return m.StylesFunc(marked(heart, look, density)).LoadFailed(errors.New(heart + " is gone"))
		},
		"times": func(m *Model, heart string, _ Look, _ Density) *Model {
			return m.Boxed(true).
				TimeFormat(func(t, _ time.Time) string { return heart + t.Format("15:04:05.000") }).
				DayFormat(func(time.Time, time.Time) string { return heart + " a day" })
		},
		"filter": func(m *Model, heart string, _ Look, _ Density) *Model { return m.Filterable(true).Filter(heart) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, look := range []Look{Rail, Alternating, Brief} {
				for _, density := range []Density{Compact, Comfortable} {
					for _, w := range []int{80, 41, 24, 14} {
						widthtest.Check(t, w, 24, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
							m := New(
								Event{Key: "a", Time: now.Add(-time.Hour), Actor: heart + " ana", Action: "merged " + heart, Target: heart + "#412", Note: heart + " into main", Mark: heart, Body: heart + " a first line that says what it is\nand " + heart + " more"},
								Event{Key: "b", Time: now.Add(-2 * time.Hour), Actor: "bo" + heart, Action: "pushed", Body: heart + " one line, that fits if it's wide"},
								Event{Key: "c", Time: now.Add(-30 * time.Hour), Target: heart + " deployed", Body: "one " + heart},
							).SetID("tl").Title(heart+" events").Info(heart+" info").Look(look).Density(density).
								Clock(func() time.Time { return now }).Zone(time.UTC).SetExpanded(true, "a").More(heart + " more")
							m = with(m, heart, look, density)
							return func() bloom.Child { return m }, func(msg tea.Msg) tea.Cmd {
								cmd, _ := m.Update(msg, nil)
								return cmd
							}
						})
					}
				}
			}
		})
	}
}
