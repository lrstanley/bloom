// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toast

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

// heartStack returns a stack drawn as v with heart in the glyphs of its styles.
func heartStack(v Variant, heart string) *Stack {
	st := StylesFor(still(style.Depth16), v)
	st.Close, st.Spinner.Still, st.MinWidth = heart, heart+heart, 0
	st.Spinner.Spin = feedback.NewSpin(time.Second, heart+".", "."+heart)
	for tone := range st.Tones {
		lk := st.Tones[tone]
		lk.Glyph = heart
		st.Tones[tone] = lk
	}
	c := &clock{t: time.Unix(1_700_000_000, 0)}
	s := New(bloom.New()).Styles(st).SetID("toasts").Max(0)
	s.now = c.now
	return s
}

func TestWidth(t *testing.T) {
	t.Parallel()
	for name, show := range map[string]func(s *Stack, heart string){
		// The stack is as wide as the widest of its toasts, so each part has to be
		// the widest once.
		"title":   func(s *Stack, heart string) { s.Show(Info(heart + " deployed " + heart)) },
		"glyph":   func(s *Stack, heart string) { s.Show(Info("deployed").Glyph(heart + heart)) },
		"detail":  func(s *Stack, heart string) { s.Show(Info("lost").Detail(heart + " all but one of them " + heart)) },
		"loading": func(s *Stack, heart string) { s.Show(Loading(heart + " publishing")) },
		"buttons": func(s *Stack, heart string) {
			s.Show(Info("moved").Action(heart+" Undo "+heart, key.Binding{}, nil).Action("Show "+heart, key.Binding{}, nil))
		},
		"all": func(s *Stack, heart string) {
			s.Show(Success(heart + " deployed to staging").Detail("3 replicas healthy " + heart + heart))
			for range 2 {
				s.Show(Error("lost " + heart).Detail(heart + " again, and with a much longer detail this time " + heart))
			}
			s.Show(Loading(heart + " publishing " + heart))
			s.Show(Neutral("3 files moved "+heart).Action("Undo", key.New("t.undo", "undo", "u"), nil))
			s.items[0].hovered = true
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, v := range []Variant{Card, Bar, Pill} {
				for _, w := range []int{70, 30, 18} {
					widthtest.Check(t, w, 30, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						s := heartStack(v, heart)
						show(s, heart)
						return func() bloom.Child { return s.Attach(nil) }, nil
					})
					widthtest.Check(t, w, 30, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						s := heartStack(v, heart)
						show(s, heart)
						return func() bloom.Child { return bloom.Overlay(nil, s.Layer()) }, nil
					})
				}
			}
		})
	}
}
