// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for name, with := range map[string]func(v *View) *View{
		"ruled":      func(v *View) *View { return v },
		"boxed":      func(v *View) *View { return v.Boxed(true).Look(Zebra).Freeze(1, 1) },
		"borderless": func(v *View) *View { return v.Look(Borderless).Select(Range{At("A1"), At("B2")}) },
		"editing":    func(v *View) *View { v.Edit(); return v },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{100, 60, 30} {
				widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					v := with(New(NewSheet([]string{heart + " one", "a " + heart, "3"}, []string{heart + heart + heart + " a long text " + heart, `="` + heart + `"&A1`})).
						SetID("sheet").Title(heart + " title").Info(heart + " info").
						Format(func(_ Ref, n float64) string { return heart + number(n, shownDigits) }).
						StylesFunc(func(sc style.Scope) Styles {
							st := DefaultStyles(sc)
							st.SignText = heart
							return st
						}))
					return func() bloom.Child { return v }, func(msg tea.Msg) tea.Cmd {
						cmd, _ := v.Update(msg, nil)
						return cmd
					}
				})
			}
		})
	}
}
