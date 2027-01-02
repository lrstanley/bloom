// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{100, 30}, {60, 20}, {30, 10}} {
		for _, flow := range Flows() {
			for _, look := range Looks() {
				for _, folded := range []bool{false, true} {
					widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						m := New([]Node{
							{Key: "a", Text: heart + " build " + heart, Detail: heart + " 3s", Status: OK},
							{Key: "b", Text: heart + " a name that's much too long for it " + heart, Detail: "x", Group: "g"},
							{Key: "c", Text: "deploy " + heart, Group: "g"},
						}, []Edge{{"a", "b"}, {"b", "c"}, {"a", "c"}}).SetID("graph").
							SetGroups(Group{Key: "g", Text: heart + " tests", Detail: "2 " + heart}).
							Flow(flow).Look(look).SetFolded("g", folded).Legend(true)
						m.Focus()
						m.SetCursor("b")
						m.keyed = true // with the box beside it
						return func() bloom.Child { return m }, nil
					})
				}
			}
		}
	}
}
