// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"errors"
	"testing"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

var widthLooks = []Look{Inset, Boxed, Underline, Inline}

// heartOptions returns options with heart in each of their texts.
func heartOptions(heart string) []Option[string] {
	return []Option[string]{
		{Value: "a", Label: heart + " Alpha " + heart, Detail: "the " + heart + " first", Group: heart + " Greek", Hint: "hint " + heart + " of it"},
		{Value: "b", Label: "Beta", Detail: "the second", Group: heart + " Greek"},
		{Value: "c", Label: "Gamma", Disabled: true, Why: heart + " retired", Group: "Others"},
		{Value: "d", Label: "Delta is long " + heart + heart, Group: "Others"},
	}
}

// checkWidth checks what build returns, as wide as it wants to be, in a wide and in a
// tight terminal.
func checkWidth(t *testing.T, build func(heart string) bloom.Child) {
	t.Helper()
	for _, w := range []int{80, 30} {
		widthtest.Check(t, w, 16, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			c := build(heart)
			return func() bloom.Child { return bloom.Row(bloom.Auto(c), bloom.Text("|").NoWrap()) }, nil
		})
	}
}

// hearten puts heart in the glyphs of a menu.
func hearten(st *MenuStyles, heart string) {
	st.Float.Open, st.Float.Close = style.Transition{}, style.Transition{}
	rs := &st.List.Rows
	rs.Lead, rs.Chosen, rs.Locked = heart+" ", heart, heart+" locked: "
	rs.Check, rs.Uncheck = heart+"x", "-"
}

func TestSelectWidth(t *testing.T) {
	t.Parallel()
	for _, look := range widthLooks {
		for name, set := range map[string]func(m *Select[string], heart string){
			"empty":  func(*Select[string], string) {},
			"picked": func(m *Select[string], _ string) { m.SetValue("a") },
			"denied": func(m *Select[string], heart string) { m.Status(feedback.Denied, heart) },
			"open":   func(m *Select[string], _ string) { m.Open() },
		} {
			t.Run(look.String()+"-"+name, func(t *testing.T) {
				t.Parallel()
				checkWidth(t, func(heart string) bloom.Child {
					m := New(heartOptions(heart)...).Label(heart + " Letter").Placeholder("Pick " + heart + " one").
						Clearable(true).StylesFunc(func(sc style.Scope) SelectStyles {
						st := SelectStylesFor(sc, look)
						st.Clear, st.Arrow, st.ArrowOpen = heart+"x", heart, heart+heart
						hearten(&st.MenuStyles, heart)
						return st
					})
					set(m, heart)
					return m
				})
			})
		}
	}
}

func TestMultiSelectWidth(t *testing.T) {
	t.Parallel()
	for _, look := range widthLooks {
		for name, set := range map[string]func(m *MultiSelect[string]){
			"empty":   func(m *MultiSelect[string]) { m.SetValue(nil) },
			"chips":   func(*MultiSelect[string]) {},
			"list":    func(m *MultiSelect[string]) { m.Display(List) },
			"ordered": func(m *MultiSelect[string]) { m.Ordered(true) },
			"hidden":  func(m *MultiSelect[string]) { m.HidePicked(true).Ordered(true) },
			"open":    func(m *MultiSelect[string]) { m.Open() },
			"limited": func(m *MultiSelect[string]) { m.Ordered(true).Max(2).Open() },
			"apart":   func(m *MultiSelect[string]) { m.HidePicked(true).Open() },
		} {
			t.Run(look.String()+"-"+name, func(t *testing.T) {
				t.Parallel()
				checkWidth(t, func(heart string) bloom.Child {
					m := NewMultiSelect(heartOptions(heart)...).Label(heart + " Letters").Placeholder("Pick " + heart + " some").
						SetValue([]string{"d", "a"}).StylesFunc(func(sc style.Scope) MultiSelectStyles {
						st := MultiSelectStylesFor(sc, look)
						st.Arrow, st.ArrowOpen, st.SearchMark = heart, heart+heart, heart
						st.More.Open, st.More.Close = heart, heart
						st.Tag.Mark = heart
						hearten(&st.MenuStyles, heart)
						return st
					})
					set(m)
					return m
				})
			})
		}
	}
}

func TestComboWidth(t *testing.T) {
	t.Parallel()
	for _, look := range widthLooks {
		for name, set := range map[string]func(m *Combo[string], heart string){
			"closed": func(m *Combo[string], heart string) { m.SetText(heart + " typed") },
			"open":   func(m *Combo[string], _ string) { m.Open() },
			"create": func(m *Combo[string], heart string) {
				m.Creatable(true).SetText("Delta " + heart + heart + heart)
				m.Open()
				m.filtering = true
				m.rebuild()
			},
			"failed": func(m *Combo[string], heart string) {
				m.Open()
				m.loadErr = errors.New(heart + heart + " the registry of letters is unreachable")
				m.rebuild()
			},
			"none": func(m *Combo[string], heart string) {
				m.SetOptions().Empty("nothing " + heart + " here")
				m.Open()
			},
		} {
			t.Run(look.String()+"-"+name, func(t *testing.T) {
				t.Parallel()
				checkWidth(t, func(heart string) bloom.Child {
					m := NewCombo(heartOptions(heart)...).Label(heart + " Letter").Placeholder(heart + " type").
						StylesFunc(func(sc style.Scope) ComboStyles {
							st := ComboStylesFor(sc, look)
							st.CreateMark = heart
							hearten(&st.MenuStyles, heart)
							return st
						})
					set(m, heart)
					return m
				})
			})
		}
	}
}

func TestTagsWidth(t *testing.T) {
	t.Parallel()
	for _, look := range widthLooks {
		for name, set := range map[string]func(m *Tags, heart string){
			"tags":   func(*Tags, string) {},
			"typing": func(m *Tags, heart string) { m.Combo().SetText(heart + " more") },
			"open":   func(m *Tags, _ string) { m.Combo().Open() },
		} {
			t.Run(look.String()+"-"+name, func(t *testing.T) {
				t.Parallel()
				checkWidth(t, func(heart string) bloom.Child {
					m := NewTags(heartOptions(heart)...).Label(heart + " Topics").Counter(true).
						SetValue([]string{heart + " one", "two", heart + heart}).
						StylesFunc(func(sc style.Scope) TagsStyles {
							st := TagsStylesFor(sc, look)
							st.Tag.Mark = heart
							hearten(&st.MenuStyles, heart)
							return st
						})
					set(m, heart)
					return m
				})
			})
		}
	}
}
