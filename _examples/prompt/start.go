// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input/prompt"
	"bloomfx.dev/petals/media/fig"
	tea "charm.land/bubbletea/v2"
)

// ideas are what the start of a conversation suggests to say.
var ideas = []struct{ say, shows string }{
	{"TestClose fails now and then. Why?", "tools and a diff"},
	{"How fast is Top now?", "a picture"},
	{"/resume", "a million lines"},
}

// start is what shows before anything was said: a title, and a few things to say, each of which
// is sent by a click, or with tab and enter.
type start struct {
	title *fig.Display
	says  []*control.Button
}

func (m *model) newStart() *start {
	s := &start{title: fig.NewDisplay("bloom").Tone(style.Primary, style.Info)}
	for _, idea := range ideas {
		s.says = append(s.says, control.NewButton(idea.say).Glyph("›").Variant(style.Ghost).Tone(style.Primary).FocusFrom(&m.focus).
			OnPress(func() tea.Cmd {
				m.prompt.Focus()
				m.prompt.SetMessage(prompt.Message{Text: idea.say})
				return m.prompt.Submit()
			}))
	}
	return s
}

// Layout implements [bloom.Child].
func (s *start) Layout(ctx bloom.Context) bloom.Child {
	sc := ctx.Theme()
	rows := make([]bloom.Child, len(s.says))
	for i, b := range s.says {
		rows[i] = bloom.Row(
			bloom.Fixed(40, bloom.Row(bloom.Auto(b), bloom.Fill(nil))), bloom.Fill(bloom.Text(ideas[i].shows).Style(sc.Subtle()).Truncate()).Collapsible(1).Min(8),
		)
	}
	w := min(ctx.Width(), 64)
	return bloom.Centered(bloom.Fixed(w, bloom.Column(
		bloom.Auto(bloom.Centered(s.title)).Collapsible(1),
		bloom.Fixed(1, nil).Collapsible(1),
		bloom.Fixed(1, bloom.Centered(bloom.Text("A made-up agent. Ask it anything, or try one of these:").Style(sc.Muted()).Truncate())),
		bloom.Fixed(1, nil).Collapsible(1),
		bloom.Auto(bloom.Column(rows...)),
	)))
}
