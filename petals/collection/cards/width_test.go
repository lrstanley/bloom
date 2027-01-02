// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Outlined, Filled, Compact} {
		for _, w := range []int{70, 30, 16} {
			t.Run(look.String(), func(t *testing.T) {
				t.Parallel()
				widthtest.Check(t, w, 24, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					run := func(Event) tea.Cmd { return nil }
					badges := []Badge{{Text: heart + " new", Tone: style.Success}, {Text: heart}, {Text: "last " + heart}}
					m := New(Items{
						Heading(heart + " group"),
						{Key: "a", Title: heart + " one " + heart, Meta: heart + " some words " + heart + " that wrap", Badges: badges},
						{Key: "b", Title: heart + " off", Disabled: true, Reason: heart + " locked", Badges: badges},
						{Key: "c", Title: heart + " a longer title " + heart, Badges: badges},
					}).Title(heart+" title").Info(heart+" info").Look(look).MetaLines(2).
						Actions(
							Action{Key: key.New("", heart+" act", "a"), Run: run},
							Action{Key: key.New("", heart+" b", "b"), Run: run},
							Action{Key: key.New("", heart+" c", "c"), Run: run},
						).
						Selection(SelectMultiple).SetSelected("c").
						StylesFunc(func(sc style.Scope) Styles {
							s := StylesFor(sc, look)
							s.Check, s.Uncheck, s.Locked = heart, heart, heart+" "
							return s
						})
					return func() bloom.Child { return m }, nil
				})
			})
		}
	}
}
