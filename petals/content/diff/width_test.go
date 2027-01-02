// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

// hearts returns changes with a heart in the texts and the names.
func hearts(heart string) []File {
	before := heart + " first\nsame " + heart + "\n\tgone " + heart + " with a line that is long enough to wrap " + heart + "\n" +
		strings.Repeat("same\n", 12) + "last " + heart
	after := heart + " first\nsame " + heart + "\n\tnew " + heart + heart + " with a line that is long enough to wrap " + heart + "\nand more " + heart + "\n" +
		strings.Repeat("same\n", 12) + "the last " + heart
	return []File{
		Compare(heart+"/some/old/"+heart+".go", "a/longer/way/to/"+heart+"/"+heart+".go", before, after),
		Compare("b.go", "b.go", heart+"\n", heart+heart+"\n"),
	}
}

// glyphs puts a heart in the glyphs.
func glyphs(heart string) func(sc style.Scope) Styles {
	return func(sc style.Scope) Styles {
		st := DefaultStyles(sc)
		st.Marker, st.Hatch, st.GapSign = heart, heart, heart
		st.FoldOpen, st.FoldClosed = heart, heart
		for _, s := range []*SideStyles{&st.Removed, &st.Added} {
			s.Sign = heart
		}
		return st
	}
}

func TestWidth(t *testing.T) {
	t.Parallel()
	for name, with := range map[string]func(v *View, heart string) *View{
		"plain":  func(v *View, _ string) *View { return v },
		"bars":   func(v *View, _ string) *View { return v.Look(Bars).Numbers(false) },
		"marked": func(v *View, heart string) *View { return v.StylesFunc(glyphs(heart)) },
		"folded": func(v *View, _ string) *View { return v.FoldFile(1, true) },
		"actions": func(v *View, heart string) *View {
			return v.Actions(Action{Label: func(At) string { return heart + " do it" }}).
				Badge(func(At) bloom.Child { return bloom.Text(heart + " a badge") })
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, mode := range []Mode{Unified, Split} {
				for _, wrap := range []bool{false, true} {
					for _, w := range []int{100, 50, 31, 20} {
						widthtest.Check(t, w, 30, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
							v := with(New(hearts(heart)...).SetID("diff").Title(heart+" diff").Info(heart+" info").Mode(mode).Wrap(wrap), heart)
							return func() bloom.Child { return v }, func(msg tea.Msg) tea.Cmd {
								cmd, _ := v.Update(msg)
								return cmd
							}
						})
					}
				}
			}
		})
	}
}

func TestFlowWidth(t *testing.T) {
	t.Parallel()
	for _, mode := range []Mode{Unified, Split} {
		for _, w := range []int{100, 50, 31, 20} {
			widthtest.Check(t, w, 40, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				f := New().Mode(mode).Wrap(true).StylesFunc(glyphs(heart)).Flow().SetFiles(hearts(heart)...)
				return func() bloom.Child {
					return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
						f.Part(0, 0).Layout(ctx) // it knows how to measure once it's laid out
						return bloom.Column(f.Part(0, f.Rows(w)))
					})
				}, nil
			})
		}
	}
}
