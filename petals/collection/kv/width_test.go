// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package kv

import (
	"testing"
	"testing/synctest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for name, setup := range map[string]func(m *Model){
		"plain":    func(*Model) {},
		"right":    func(m *Model) { m.Look(LabelsRight) },
		"wrapped":  func(m *Model) { m.Wrap(true) },
		"columns":  func(m *Model) { m.Columns(2).ColumnWidth(20) },
		"copied":   func(m *Model) { m.Copy("a") },
		"secret":   func(m *Model) { m.SetCursor("c") },
		"revealed": func(m *Model) { m.SetCursor("c"); m.Reveal("c") },
	} {
		for _, w := range []int{70, 30, 16} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					widthtest.Check(t, w, 16, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						m := New(
							Heading(heart+" group"),
							Item{Key: "a", Label: heart + " label", Value: heart + " value " + heart, Mark: heart, Badges: Tags(heart+" tag", heart), Note: heart + " note"},
							Item{Key: "b", Label: heart, Value: "first " + heart + " line\n" + heart + " second"},
							Item{Key: "c", Label: heart + " key", Value: heart + " secret", Secret: true},
							Item{Key: "d", Label: "none"},
						).OnCopy(func(_, _ string) tea.Cmd { return nil })
						m.StylesFunc(func(sc style.Scope) Styles {
							s := StylesFor(sc, m.look)
							s.BadgeOpen, s.BadgeClose, s.Empty, s.Mask = heart, heart, heart, heart+heart
							s.CopyHint, s.Copied, s.Show, s.Hide, s.Countdown = heart+" copy", heart+" copied", heart+" show", heart+" hide", heart
							return s
						})
						m.Focus()
						setup(m)
						return func() bloom.Child { return m }, nil
					})
				})
			})
		}
	}
}
