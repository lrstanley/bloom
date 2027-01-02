// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	for _, look := range Looks() {
		for _, plain := range []bool{false, true} {
			for _, size := range [][2]int{{110, 20}, {70, 12}, {36, 9}} {
				widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					spans := []Span{
						{Key: "get", Lane: heart + " api", Name: "GET " + heart + heart, Duration: 200 * ms},
						{Key: "cart", Parent: "get", Lane: "db" + heart + heart, Name: heart + " SELECT cart " + heart, Start: 10 * ms, Duration: 50 * ms, Tone: style.Danger},
						{Key: "render", Parent: "get", Lane: heart + " api", Name: "render" + heart, Start: 160 * ms, Duration: 35 * ms},
					}
					for i := range 40 {
						spans = append(spans, Span{
							Parent: "get", Lane: "db" + heart + heart, Name: heart + " item", Start: 70*ms + time.Duration(i)*2*ms, Duration: 2 * ms,
						})
					}
					m := New(spans...).Look(look)
					m.now = func() time.Time { return now }
					m.StylesFunc(func(sc style.Scope) Styles {
						if plain {
							sc = style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
						}
						st := StylesFor(sc, look)
						for i := range st.Lanes {
							st.Lanes[i].Mark = heart
						}
						for t, b := range st.Tones {
							b.Mark = heart
							st.Tones[t] = b
						}
						return st
					})
					m.Focus()
					return func() bloom.Child { return m }, nil
				})
			}
		}
	}
	widthtest.Check(t, 30, 6, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		m := New().EmptyText(heart + " no spans " + heart)
		return func() bloom.Child { return m }, nil
	})
}
