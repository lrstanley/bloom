// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"errors"
	"testing"

	"bloomfx.dev/petals/internal/widthtest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// hearts are fields with heart in everything there is to say about them.
func hearts(heart string) []Field {
	return []Field{
		{Name: "label", Detail: heart + " what it's about", Hint: heart + " any label", Values: []Value{
			{Text: heart + "bug", Detail: heart + " a bug", Count: 128}, {Text: "docs", Detail: "a text", Count: 7},
		}},
		{Name: "state", Detail: heart, Validate: func(string) error { return errors.New(heart + " isn't a state") }},
	}
}

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Inset, Boxed, Underline, Inline} {
		for name, set := range map[string]func(m *Model, heart string){
			"empty":  func(m *Model, heart string) { m.Placeholder(heart + " a placeholder that's too long for it " + heart) },
			"fields": func(m *Model, _ string) { m.Open() },
			"values": func(m *Model, heart string) {
				m.SetText(heart + heart + " ")
				for _, r := range "label:" {
					m.HandleKey(press(r), nil)
				}
			},
			"invalid": func(m *Model, heart string) { m.SetText(heart + " state:open and more than fits " + heart) },
		} {
			t.Run(look.String()+"/"+name, func(t *testing.T) {
				t.Parallel()
				for _, w := range []int{70, 36, 24} {
					widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						s := StylesFor(style.Default().Scope, look)
						s.Float.Open = style.Transition{}
						s.Mark, s.Input.Clear, s.Input.Mark, s.List.Rows.Lead = heart, heart, heart, heart+" "
						m := New(hearts(heart)...).SetID("q").Styles(s).Label(heart+"Issues").Count(42, 318)
						set(m, heart)
						view := func() bloom.Child { return bloom.Column(bloom.Auto(m), bloom.Fill(nil)) }
						return view, func(msg tea.Msg) tea.Cmd { cmd, _ := m.Update(msg, nil); return cmd }
					})
				}
			})
		}
	}
}

func TestSavedWidth(t *testing.T) {
	t.Parallel()
	widthtest.Check(t, 26, 8, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		m := New(hearts(heart)...).SetID("q")
		s := NewSaved(m, Search{heart + " my bugs", "label:docs", 42}, Search{"needs triage", "state:open", 17}).SetID("saved")
		return func() bloom.Child { return s }, nil
	})
}
