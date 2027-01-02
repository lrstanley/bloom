// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"errors"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestPickerWidth(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, w := range []int{70, 32} {
			widthtest.Check(t, w, 20, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				m := NewPicker().Look(look).Palette(RGB{R: 255}, RGB{G: 255}).SetValue(RGB{R: 255}).
					StylesFunc(func(sc style.Scope) PickerStyles {
						st := DefaultPickerStyles(sc)
						st.Thumb, st.Check = heart, heart
						return st
					})
				return func() bloom.Child { return m }, nil
			})
		}
	}
}

func TestFieldWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []input.Look{input.Inset, input.Boxed, input.Underline, input.Inline} {
		for _, w := range []int{40, 20} {
			widthtest.Check(t, w, 5, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				m := NewField(nil).Look(look).Label(heart + " Color").SetValue(RGB{R: 255}).
					Validate(func(RGB) error { return errors.New("too " + heart + " red") })
				_ = m.Check()
				return func() bloom.Child { return m }, nil
			})
		}
	}
}
