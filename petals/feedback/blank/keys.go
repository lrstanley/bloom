// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package blank

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// KeyMap holds the keys of a [Slate] that has [Slate.Details]. They work
// wherever the focus is, unless what has the focus uses them. The actions have
// keys of their own (see [Slate.Action]).
type KeyMap struct {
	// Details shows and hides the details. Explain does so in a [Denied]
	// slate. The button has the binding's label.
	Details, Explain key.Binding
	// Up, Down, PageUp and PageDown scroll the details, while they show and
	// don't all fit.
	Up, Down, PageUp, PageDown key.Binding
}

// DefaultKeyMap returns d for the details, ? to explain a denial, and the
// arrows and page keys to scroll.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Details:  key.New("blank.details", "details", "d"),
		Explain:  key.New("blank.explain", "explain", "?"),
		Up:       key.New("blank.up", "scroll up", "up").WithGroup("scroll"),
		Down:     key.New("blank.down", "scroll down", "down").WithGroup("scroll"),
		PageUp:   key.New("blank.page-up", "scroll up a page", "pgup").WithHidden(),
		PageDown: key.New("blank.page-down", "scroll down a page", "pgdown").WithHidden(),
	}
}

// Registered so that a [key.Map] knows the IDs of the slate's bindings.
var _ = key.Register(DefaultKeyMap())

// handlers returns the bindings that scroll the details.
func (s *Slate) handlers() []key.Handler {
	if !s.IsOpen() {
		return nil
	}
	view := func() bloom.ViewportView {
		if s.frame == nil {
			return bloom.ViewportView{}
		}
		v, _ := s.frame().Viewport(s.detailsID())
		return v
	}
	scrolls := func() bool { v := view(); return v.TotalRows > v.Rows }
	do := func(b key.Binding, to func(bloom.ViewportView) bloom.ViewportPos) key.Handler {
		return key.Do(b, func() tea.Cmd { return s.scrollTo(to(view())) }).When(scrolls)
	}
	km := s.keys.Get()
	return []key.Handler{
		do(km.Up, func(v bloom.ViewportView) bloom.ViewportPos { return v.Up(1) }),
		do(km.Down, func(v bloom.ViewportView) bloom.ViewportPos { return v.Down(1) }),
		do(km.PageUp, bloom.ViewportView.PageUp),
		do(km.PageDown, bloom.ViewportView.PageDown),
	}
}

// detailsID returns the ID of the viewport the details are in.
func (s *Slate) detailsID() bloom.ID { return s.id.Sub("details") }

func (s *Slate) scrollTo(pos bloom.ViewportPos) tea.Cmd { s.pos = pos; return nil }
