// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Outlined, Filled, Compact} {
		for name, lanes := range map[string]bool{"columns": false, "lanes": true} {
			for _, w := range []int{100, 60, 30} {
				t.Run(look.String()+"/"+name, func(t *testing.T) {
					t.Parallel()
					widthtest.Check(t, w, 20, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						labels := []Label{{Text: heart + " bug", Tone: style.Danger}, {Text: heart}, {Text: "last " + heart}}
						m := New(
							Column{Key: "shut", Title: heart + " a" + heart},
							Column{Key: "todo", Title: heart + " to do", Limit: 1},
							Column{Key: "none", Title: heart + " none"},
							Column{Key: "done", Title: heart + " done"},
						).SetID("board").Look(look).EmptyText(heart+" empty").SetCollapsed("shut", true)
						if lanes {
							m.SetLanes(Lane{Key: "x", Title: heart + " team"}, Lane{Key: "y", Title: heart + " folded"}).SetFolded("y", true)
						}
						m.SetItems(
							Item{Key: "a", Column: "todo", Lane: "x", Title: heart + " a card with a long title " + heart, Labels: labels, Assignee: "Ann"},
							Item{Key: "b", Column: "todo", Lane: "x", Title: heart + " off", Disabled: true, Reason: heart + " locked"},
							Item{Key: "c", Column: "done", Lane: "x", Title: heart + " c", Labels: labels[:1], Assignee: "Bob"},
							Item{Key: "d", Column: "done", Lane: "y", Title: heart + " d"},
						)
						m.StylesFunc(func(sc style.Scope) Styles {
							s := StylesFor(sc, look)
							s.LabelMark, s.AssigneeOpen, s.AssigneeClose, s.Locked = heart, heart, heart, heart
							s.CountSep, s.OverMark, s.Expanded, s.Collapsed = heart, heart, heart, heart
							return s
						})
						return func() bloom.Child { return m }, nil
					})
				})
			}
		}
	}
}
