// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sheet

import (
	"strings"
	"testing"

	"bloomfx.dev/petals/internal/widthtest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// TestWidth has a size for the sheets on the left and the right. Without one, it's from
// [bloom.Measure], which always takes an emoji for two cells.
func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for name, set := range map[string]func(s *Sheet, heart string){
			"right":   func(s *Sheet, _ string) { s.Start(30) },
			"left":    func(s *Sheet, _ string) { s.Side(bloom.Left).Start(20) },
			"natural": func(*Sheet, string) {},
			"top":     func(s *Sheet, _ string) { s.Side(bloom.Top) },
			"bottom":  func(s *Sheet, _ string) { s.Side(bloom.Bottom).Resizable(false) },
			"scroll":  func(s *Sheet, _ string) { s.Start(30).Scroll(true) },
			"actions": func(s *Sheet, heart string) { s.Start(36).Actions(bloom.Text(heart + " edit")) },
			"stack": func(s *Sheet, heart string) {
				first := New(heart + " first " + heart).SetID("first").Look(look)
				second := New("second " + heart).SetID("second").Look(look).Over(first)
				first.Open()
				second.Open()
				s.Start(34).Over(second)
			},
		} {
			t.Run(look.String()+"/"+name, func(t *testing.T) {
				t.Parallel()
				for _, w := range []int{60, 26} {
					widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						st := StylesFor(style.Default().Scope, look, style.Primary)
						st.Open, st.Hide = style.Transition{}, style.Transition{}
						st.Then, st.CloseGlyph = heart, heart
						s := New(heart + " a title " + heart).SetID("s").Styles(st)
						set(s, heart)
						s.Open()
						return func() bloom.Child {
							return s.Attach(bloom.Text("page"), bloom.Text(strings.Repeat(heart+" text ", 6)+heart))
						}, nil
					})
				}
			})
		}
	}
}
