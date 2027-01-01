// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/nav/sidebar"
	tea "charm.land/bubbletea/v2"
)

// restartFrames is how many ticks a service takes to restart.
const restartFrames = 90

// fleet is the list of services, as the sidebar petal. Its value is the index of the
// selected service, which the other parts of the screen show too.
type fleet struct {
	*sidebar.Sidebar[int]

	restart    func() tea.Cmd // asks whether to restart the selected service
	restarting map[int]int    // the ticks left of the services that are restarting
}

func newFleet(st *styles, focus *bloom.Focus, restart func() tea.Cmd) *fleet {
	f := &fleet{restart: restart, restarting: map[int]int{}}
	f.Sidebar = sidebar.New[int]().
		SetID(paneSidebar).
		FocusFrom(focus).
		KeyMap(fleetKeys()).
		Start(24).
		StylesFunc(func(sc style.Scope) sidebar.Styles {
			s := sidebar.StylesFor(sc, sidebar.Filled, sidebar.Boxed, style.Primary)
			if focus.Is(paneSidebar) {
				s.Box = st.focused
				s.Edge.Idle.Line = s.Edge.Idle.Line.Foreground(s.Box.GetBorderRightForeground())
			}
			// It goes a little too far, and springs back.
			s.Edge.Glide = style.Transition{Duration: 400 * time.Millisecond, Ease: anim.OutBack, Move: true}
			return s
		})
	f.fill()
	f.SetValue(0)
	return f
}

// fleetKeys returns the sidebar's keys. The whole screen shows the selection, so the arrows
// select a service whichever pane has focus, rather than move over the items while the
// sidebar has it. Enter restarts the selected one, and the numbers show toasts, so the
// sidebar leaves those to the app.
func fleetKeys() sidebar.KeyMap {
	km := sidebar.DefaultKeyMap()
	km.Prev = km.Prev.WithKeys("up").WithHelp("↑").WithGroup("select").WithWeight(1)
	km.Next = km.Next.WithKeys("down").WithHelp("↓").WithGroup("select")
	km.Prev.Secondary, km.Next.Secondary = false, false // help shows them
	km.Up, km.Down, km.Go = km.Up.WithDisabled(true), km.Down.WithDisabled(true), km.Go.WithDisabled(true)
	for i := range km.Jump {
		km.Jump[i] = km.Jump[i].WithDisabled(true)
	}
	return km
}

// fill gives the sidebar the services as they are now.
func (f *fleet) fill() {
	items := make([]sidebar.Item[int], len(services))
	for i, name := range services {
		items[i] = sidebar.Item[int]{Value: i, Label: name, Actions: []sidebar.Action{{
			Icon: "↻", Label: "Restart",
			Run: func() tea.Cmd { f.SetValue(i); return f.restart() },
		}}}
		if f.restarting[i] > 0 {
			items[i].Badge, items[i].Tone, items[i].Actions = "restarting", style.Warning, nil
		}
	}
	f.SetSections(sidebar.Section[int]{Title: "SERVICES", Items: items})
}

// began marks the selected service as restarting for a while.
func (f *fleet) began() {
	f.restarting[f.Value()] = restartFrames
	f.fill()
}

// tick counts down to when the services that are restarting have done so.
func (f *fleet) tick() {
	for i := range f.restarting {
		f.restarting[i]--
		if f.restarting[i] <= 0 {
			delete(f.restarting, i)
			f.fill()
		}
	}
}
