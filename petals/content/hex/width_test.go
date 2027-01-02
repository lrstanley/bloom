// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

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
		"plain":   func(v *View) *View { return v },
		"colored": func(v *View) *View { return v.Look(Colored).Boxed(true).Format(Binary) },
		"inspect": func(v *View) *View { return v.Inspect(true) },
		"find":    func(v *View) *View { return v.OpenFind() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{100, 60, 30} {
				widthtest.Check(t, w, 16, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					v := with(New([]byte("some bytes to look at, in a few rows of them")).SetID("hex").
						Title(heart + " data.bin").Info(heart + " info").
						Ranges(Range{From: 0, To: 8, Label: heart + " the header " + heart}).
						StylesFunc(func(sc style.Scope) Styles {
							st := DefaultStyles(sc)
							st.FindSign = heart + " "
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
