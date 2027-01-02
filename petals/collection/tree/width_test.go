// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tree

import (
	"errors"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, guides := range []Guides{Square, Rounded, ArrowsOnly, IndentOnly} {
		for _, look := range []Look{Bar, Inverted, Arrow} {
			for _, w := range []int{60, 30, 16} {
				t.Run(look.String(), func(t *testing.T) {
					t.Parallel()
					widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						m := New(Items{
							{Key: "a", Text: heart + " one " + heart, Icon: heart, Detail: heart + " detail", Hint: heart + " 2h", Children: Items{
								{Key: "b", Text: heart + " two", Icon: heart, Children: Items{{Key: "c", Text: heart + " three"}}},
								{Key: "d", Text: heart + " off", Disabled: true, Reason: heart + " locked"},
							}},
							{Key: "e", Text: heart + " four", Lazy: true},
						}).Title(heart + " title").Guides(guides).Look(look).Selection(SelectMultiple).SetSelected("c")
						m.SetExpanded("a", true).SetExpanded("e", true).Loaded("e", errors.New(heart+" is gone"))
						return func() bloom.Child { return m }, nil
					})
				})
			}
		}
	}
}
