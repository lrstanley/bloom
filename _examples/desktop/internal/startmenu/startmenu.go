// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package startmenu is the start button on the desktop's taskbar, and the
// menu that opens above it. The menu lists the apps and logging out, beside a
// banner. An item hides the menu and sends a message for the desktop to
// handle, for example [apps.LaunchMsg].
package startmenu

import (
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/desktop/internal/apps"
	"bloomfx.dev/bloom/_examples/desktop/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// LogoutMsg asks the desktop to log out, which shuts it down.
type LogoutMsg struct{}

var (
	// startID is the ID of the start button, which the menu is anchored
	// above.
	startID = bloom.NewID("start")
	// menuID is the ID of the start menu. It makes a press on any part of the
	// menu, including its banner, count as on the menu and not on the desktop
	// beneath.
	menuID = bloom.NewID("start-menu")
)

// Menu is the start button and its menu.
type Menu struct {
	st   theme.Styles
	open anim.Presence // whether the menu shows, and its animation
}

// New returns the start button, with its menu closed.
func New() *Menu {
	return &Menu{open: anim.NewPresence(anim.Duration(150 * time.Millisecond))}
}

// SetStyles sets the styles the start menu is drawn with. The menu keeps its
// own copy, which a [theme.ChangeMsg] in Update replaces.
func (m *Menu) SetStyles(st theme.Styles) *Menu {
	m.st = st
	return m
}

// Update advances the menu's animation, and takes the styles of a new theme.
func (m *Menu) Update(msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(theme.ChangeMsg); ok {
		m.st = *msg.Styles
	}
	return m.open.Update(msg)
}

// Hide closes the menu.
func (m *Menu) Hide() tea.Cmd { return m.open.Hide() }

func (m *Menu) Layout(bloom.Context) bloom.Child {
	menu := bloom.Layer(m.panel()).ID(menuID).AnchorTo(startID, bloom.Top).Float().
		Presence(m.open, fx.Wipe{From: bloom.Bottom})

	st := m.st.Start
	if m.open.Shown() {
		st = m.st.StartOn
	}
	// The menu is declared inside the button's overlay. A click on the button
	// or the menu is therefore not outside it, and a click anywhere else
	// closes the menu.
	return bloom.Overlay(bloom.Text(" ❀ bloom ").Style(st).ID(startID).On(on.Click(m.open.Toggle)), menu).
		On(on.ClickOutside(func() tea.Cmd {
			if m.open.Shown() {
				return m.open.Hide()
			}
			return nil
		}))
}

// panel returns the contents of the menu: the banner, with the items beside
// it.
func (m *Menu) panel() bloom.Child {
	rows := make([]bloom.Child, 0, len(apps.All)+4)
	blank := bloom.Text(" ").Style(m.st.MenuItem)
	rows = append(rows, blank)
	for _, a := range apps.All {
		rows = append(rows, m.item(a.Glyph()+"  "+a.Name(), apps.LaunchMsg{App: a}))
	}
	rows = append(rows,
		bloom.Rule(lipgloss.NormalBorder()).Style(m.st.MenuRule),
		m.item("⏻  Log out", LogoutMsg{}),
		blank,
	)
	return bloom.Row(
		bloom.Fixed(3, bloom.Box(m.st.Banner, bloom.Column(bloom.Space(), bloom.Text("b\nl\no\no\nm\n").Style(m.st.BannerText)))),
		bloom.Auto(bloom.Column(rows...)),
	)
}

// item returns an item of the menu. A click on it closes the menu and sends
// msg.
func (m *Menu) item(label string, msg tea.Msg) bloom.Child {
	return bloom.Text(" " + label).Style(m.st.MenuItem).HoverStyle(m.st.MenuHover).
		On(on.Click(func() tea.Cmd { return tea.Batch(m.open.Hide(), func() tea.Msg { return msg }) }))
}
