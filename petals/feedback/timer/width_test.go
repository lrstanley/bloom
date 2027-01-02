// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

// heartStyles returns the styles of a timer with heart for its glyphs.
func heartStyles(heart string) func(sc style.Scope) Styles {
	return func(sc style.Scope) Styles {
		st := StylesFor(sc, feedback.BlockBar, style.Success)
		st.Running.Glyph, st.Paused.Glyph, st.Done.Glyph = heart, heart, heart
		return st
	}
}

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Inline, Digits, Ring} {
		for _, boxed := range []bool{false, true} {
			t.Run(look.String(), func(t *testing.T) {
				inTime(t, func(t *testing.T) {
					for w := 12; w < 70; w++ {
						widthtest.Check(t, w, 14, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
							km := DefaultKeyMap()
							km.Toggle.Help, km.Reset.Label = heart, "reset "+heart
							tm := New(time.Minute).Look(look).Title(heart + " session " + heart).Boxed(boxed).
								Controls(true).KeyMap(km).StylesFunc(heartStyles(heart))
							if look != Inline && w%3 == 0 { // drawn in plain text, as large digits have no heart
								tm.Format(Format{Text: func(d time.Duration) string { return heart + clockText(d) }})
							}
							if look == Inline {
								tm.Format(Format{Width: 8, Text: func(d time.Duration) string { return heart + clockText(d) }}).
									StylesFunc(func(sc style.Scope) Styles {
										st := heartStyles(heart)(sc)
										st.Calm.Mark, st.Warn.Mark, st.Danger.Mark = heart, heart+"!", heart+heart
										return st
									})
							}
							if w%2 == 0 {
								tm.Thresholds(2*time.Minute, 0).Focus()
							}
							tm.Start()
							return func() bloom.Child { return tm }, nil
						})
					}
				})
			})
		}
	}
}

func TestLapWidth(t *testing.T) {
	inTime(t, func(t *testing.T) {
		for _, w := range []int{60, 40, 24} {
			widthtest.Check(t, w, 14, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				km := DefaultKeyMap()
				km.Lap.Label = "lap " + heart
				s := NewStopwatch().Look(Digits).Controls(true).KeyMap(km)
				s.Start()
				s.laps = []Lap{{Time: time.Minute, Total: time.Minute}, {Time: time.Hour, Total: time.Hour + time.Minute, Delta: time.Second, Best: true}}
				s.Format(Format{Text: func(d time.Duration) string {
					if d == time.Minute {
						return heart + " a minute"
					}
					return clockText(d)
				}})
				return func() bloom.Child { return s }, nil
			})
		}
	})
}
