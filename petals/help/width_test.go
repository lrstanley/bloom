// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package help

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

// heartHints marks what is denied with heart in st.
func heartHints(st feedback.Styles, heart string) feedback.Styles {
	st.Denied.Prefix = heart
	return st
}

func TestBarWidth(t *testing.T) {
	t.Parallel()
	for _, look := range looks {
		for _, more := range []bool{false, true} {
			t.Run(look.name, func(t *testing.T) {
				t.Parallel()
				for w := 14; w < 120; w += 3 {
					widthtest.Check(t, w, 1, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						a := newTestApp(depths()["truecolor"], look.look)
						a.files.Up, a.files.Down = a.files.Up.WithGroup("move "+heart), a.files.Down.WithGroup("move "+heart)
						a.files.Open.Help, a.files.Delete.Label = heart, "delete "+heart
						st := BarStylesFor(depths()["truecolor"], look.look)
						st.Hints = heartHints(st.Hints, heart)
						st.Sep, st.KeyJoin, st.Arrow, st.More, st.MoreMark = " "+heart+" ", heart, heart, heart+heart, heart
						a.bar.Styles(st).Annotate(denyDelete)
						if !more {
							a.bar.More("")
						}
						a.render(200, 5) // the bar reads the bindings of the app's own root
						return func() bloom.Child { return bloom.Row(bloom.Auto(a.bar), bloom.Text("|")) }, nil
					})
				}
			})
		}
	}
}

func TestOverlayWidth(t *testing.T) {
	t.Parallel()
	for _, filter := range []string{"", "de", "zz"} {
		for w := 20; w < 80; w += 7 {
			widthtest.Check(t, w, 20, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				sc := style.Default().Scope
				a := newTestApp(sc, Dots)
				a.files.Open.Help, a.files.Delete.Label = heart+heart, "delete the selected file "+heart
				st := DefaultOverlayStyles(sc)
				st.Hints, st.Title, st.Open = heartHints(st.Hints, heart), heart+" Keys", style.Transition{}
				a.keys.Styles(st).Annotate(denyDelete).ScopeName(func(s bloom.KeyScope) string {
					if s.ID == "app" {
						return heart + " all over the app " + heart
					}
					return "Files"
				})
				a.render(80, 20)
				a.keys.Open()
				a.keys.filter.SetValue(filter)
				return func() bloom.Child { return bloom.Overlay(nil, a.keys.Layer()) }, nil
			})
		}
	}
}

func TestWhichKeyWidth(t *testing.T) {
	t.Parallel()
	for _, shape := range []Shape{Sheet, Popup, Columns} {
		for _, keys := range [][]string{{"space"}, {"space", "g"}, {"g"}} {
			for w := 20; w < 90; w += 5 {
				widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					sc := style.Default().Scope
					a := newWhichApp(sc, shape)
					for i := range a.keys {
						if i%2 == 0 {
							a.keys[i].Label += " " + heart
						}
					}
					a.buf[2].Label += " " + heart
					st := WhichKeyStylesFor(sc, shape)
					st.Open, st.Close = style.Transition{}, style.Transition{}
					st.Hints = heartHints(st.Hints, heart)
					st.Arrow, st.Sep, st.CrumbSep, st.GroupMark = " "+heart+" ", " "+heart+" ", heart, heart
					a.which.Styles(st).Near(nil).Group("space g", "git "+heart).
						Icon(func(e Entry) string {
							if e.Key == "f" {
								return heart
							}
							return ""
						}).
						Annotate(func(h *Hint) {
							if h.ID == "git.push" {
								h.Status = feedback.Denied
							}
						})
					a.press(80, 20, keys...)
					if !a.which.IsOpen() {
						t.Fatal("the which-key isn't open")
					}
					return func() bloom.Child { return bloom.Overlay(nil, a.which.Layer()) }, nil
				})
			}
		}
	}
}
