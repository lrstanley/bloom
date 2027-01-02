// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"fmt"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"rows", "record", "ask", "type"} {
		for _, w := range []int{100, 60, 34} {
			t.Run(fmt.Sprintf("%s-%d", state, w), func(t *testing.T) {
				t.Parallel()
				widthtest.Check(t, w, 30, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					// The registry is shared, so each heart has a widget of its own.
					prefix := fmt.Sprintf("width%s-%s-%d", heart, state, w)
					key.Register([]key.Binding{
						key.New(prefix+".a", heart+" one "+heart, "a", heart),
						key.New(prefix+".b", heart+" two", "b", heart+" x"),
					})
					km, _ := key.NewMap(map[string][]string{prefix + ".a": {"b", heart}}) //nolint:errcheck // one conflicts
					m := New(km).SetID("rebind").Title(heart+" title").Group(prefix, heart+" widget").
						Only(func(b key.Binding) bool { return strings.HasPrefix(b.ID, prefix+".") })
					m.StylesFunc(func(sc style.Scope) Styles {
						s := DefaultStyles(sc)
						s.Lead, s.Modified, s.Clash, s.Slow, s.Invalid, s.Reset, s.Add = heart, heart, heart, heart, heart, heart, heart
						s.Folded, s.Unfolded = heart, heart
						return s
					})
					m.SetCursor(prefix + ".b")
					switch state {
					case "record":
						pressed(m, "enter", "b")
					case "ask":
						pressed(m, "right", "enter", "a", "enter")
						pressed(m, "a", "b", "enter")
					case "type":
						pressed(m, "e", "x", "y", "enter")
					}
					return func() bloom.Child { return m }, nil
				})
			})
		}
	}
}
