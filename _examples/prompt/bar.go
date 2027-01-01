// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
)

// app is the node with the keys of the program, and choices the one with those that go from one
// setting to another.
const (
	app     = bloom.ID("app")
	choices = bloom.ID("settings")
)

// newBar makes what tells the user about the keys: the hints in the bar at the bottom, and the
// dialog that lists all of them.
func (m *model) newBar() {
	km := help.DefaultKeyMap()
	km.Toggle = km.Toggle.WithKeys("f1", "?").WithHelp("f1")
	m.help = help.NewOverlay(m.ui).KeyMap(km).Annotate(m.hint).ScopeName(func(s bloom.KeyScope) string {
		switch s.ID {
		case app:
			return "Anywhere"
		case m.prompt.ID():
			return "Message"
		case m.chat.ID():
			return "Conversation"
		case choices:
			return "Settings"
		case m.form.ID():
			return "Field"
		case m.panel.ID():
			return "Panel"
		}
		return ""
	})
	m.hints = help.NewBar(m.ui).Annotate(m.hint)
	m.status = nav.NewStatusBar()
}

// hint leaves out of the bar what the composer has on its own line already, or the settings on
// their buttons, and out of the list what the settings have no use for.
func (m *model) hint(h *help.Hint) {
	switch h.ID {
	case "form.advance", "form.cancel":
		h.Binding = h.WithSecondary()
	case "form.discard", "form.next-page", "form.prev-page":
		h.Binding = h.WithHidden()
	case m.keys.Settings.ID:
		if m.panel.IsOpen() {
			h.Binding = h.WithSecondary()
		}
	}
	stops := strings.HasPrefix(h.ID, "focus.") && m.chat.Len() > 0 // there are only some at the start
	if h.Scope == m.prompt.ID() || stops {
		h.Binding = h.WithSecondary()
	}
}

// bar returns the line at the bottom: where this is, what a key did, and the keys.
func (m *model) bar() bloom.Child {
	return m.status.Left(
		nav.Segment{Text: "~/code/bloom", Weight: 2},
		nav.Segment{Text: "⎇ main", Weight: 1},
		nav.Segment{Text: m.told, Tone: style.Info, Weight: 3, Hidden: m.told == ""},
	).Right(
		nav.Segment{Child: m.hints, MinWidth: 12, Weight: 4},
	)
}

// tell has the bar say what a key did, for a while.
func (m *model) tell(s string) tea.Cmd {
	m.tells++
	m.told = s
	n := m.tells
	return tea.Tick(m.telling, func(time.Time) tea.Msg { return toldMsg{n} })
}
