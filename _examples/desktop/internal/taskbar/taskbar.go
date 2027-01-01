// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package taskbar is the bar along the bottom of the desktop. It shows the
// start button, a button for each window, and a clock.
package taskbar

import (
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/desktop/internal/popup"
	"bloomfx.dev/bloom/_examples/desktop/internal/theme"
	"bloomfx.dev/bloom/_examples/desktop/internal/wm"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// clockMsg is sent when the minute that the clock shows ends, to redraw it.
type clockMsg struct{}

// Taskbar is the taskbar. A click on a window's button calls
// [wm.Manager.Task], and a right click opens the window's menu.
type Taskbar struct {
	st    theme.Styles
	wm    *wm.Manager
	start bloom.Child // the start button

	Menu func() []menu.Item // returns the items of the menu of its empty part
	Now  func() time.Time   // returns the time the clock shows
}

// New returns a taskbar for the windows of mgr, with start as its start
// button.
func New(mgr *wm.Manager, start bloom.Child) *Taskbar {
	return &Taskbar{wm: mgr, start: start, Now: time.Now}
}

// SetStyles sets the styles the taskbar is drawn with. The taskbar keeps its
// own copy, which a [theme.ChangeMsg] in Update replaces.
func (t *Taskbar) SetStyles(st theme.Styles) *Taskbar {
	t.st = st
	return t
}

// Tick returns the command that redraws the clock at the start of the next
// minute.
func (t *Taskbar) Tick() tea.Cmd {
	now := t.Now()
	return tea.Tick(now.Truncate(time.Minute).Add(time.Minute).Sub(now), func(time.Time) tea.Msg { return clockMsg{} })
}

// Update keeps the clock ticking, and takes the styles of a new theme.
func (t *Taskbar) Update(msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(theme.ChangeMsg); ok {
		t.st = *msg.Styles
	}
	if _, ok := msg.(clockMsg); ok {
		return t.Tick()
	}
	return nil
}

func (t *Taskbar) Layout(bloom.Context) bloom.Child {
	items := []bloom.Child{t.start}
	top := t.wm.Top()
	// Keep the buttons in the order the windows opened. In stacking order,
	// they would move under the pointer.
	bySeq := slices.SortedFunc(slices.Values(t.wm.Windows()), func(a, b *wm.Window) int { return a.Seq() - b.Seq() })
	for _, w := range bySeq {
		if w.Closing() {
			continue
		}
		st, status := t.st.Task, w.Status()
		switch {
		case status.Alert:
			st = t.st.TaskBell
		case w == top:
			st = t.st.TaskOn
		case !w.Shown():
			st = t.st.TaskMin
		}
		label := " " + w.Glyph + " " + status.Title + " "
		if p := status.Progress; p.State == terminal.ProgressNormal {
			label += strconv.Itoa(p.Percent) + "% "
		}
		// A program can have any title, so there's a limit to its length.
		items = append(items, bloom.Auto(bloom.Text(label).Style(st).HoverStyle(t.st.TaskOver).Truncate().
			On(
				on.Click(func() tea.Cmd { return t.wm.Task(w) }),
				popup.On(func() []menu.Item { return t.wm.Menu(w) }),
			)).Max(24))
	}
	items = append(items,
		bloom.Fill(bloom.Box(t.st.Bar, bloom.Space()).On(popup.On(t.Menu))),
		bloom.Text(" "+t.Now().Format(time.Kitchen)+" ").Style(t.st.Clock),
	)
	return bloom.Box(t.st.Bar, bloom.Row(items...).Gap(1))
}
