// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package apps

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/desktop/internal/wm"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/media/terminal/ghostty"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// FPS is how often a program in a window is drawn at most. It's as often as
// Bubble Tea can, so that a program that animates is as smooth in a window as
// on its own.
const FPS = 120

// Console is the app of a window with a program in it, such as a shell. It
// takes the keys while its window is in front, and tells the window manager
// what the program says about itself.
type Console struct {
	view *terminal.View
	wait *feedback.Spinner // shows until the program draws something
}

// NewConsole returns an app that runs p. Until p draws something, it shows
// what is being waited for. The console has the focus of f while its window is
// in front.
func NewConsole(p terminal.Program, wait string, f *bloom.Focus) *Console {
	c := &Console{wait: feedback.NewSpinner(wait)}
	c.view = terminal.New(ghostty.New, p).FPS(FPS).Starting(c.wait).FocusFrom(f)
	return c
}

// Init starts the program.
func (c *Console) Init() tea.Cmd { return tea.Batch(c.view.Start(), c.wait.Start()) }

// Close ends the program. The window manager calls it once the window is gone.
func (c *Console) Close() { c.view.Close() }

// ID returns the ID of the view, which its messages have.
func (c *Console) ID() bloom.ID { return c.view.ID() }

// Status returns what the program says about itself, for the title bar and the
// taskbar.
func (c *Console) Status() wm.Status {
	st := c.view.State()
	return wm.Status{Title: st.Title, Progress: st.Progress, Alert: c.view.Rang()}
}

// Update takes what comes from the program.
func (c *Console) Update(msg tea.Msg, f *bloom.Frame) tea.Cmd {
	cmd, _ := c.view.Update(msg, f)
	spin, _ := c.wait.Update(msg)
	return tea.Batch(cmd, spin)
}

// Menu returns what the menu of the window has for the program.
func (c *Console) Menu() []menu.Item {
	return []menu.Item{{Label: "Restart", Run: c.view.Restart}}
}

// Layout also tells the program the colors of the window, so that it can fit
// its own to them, also when the theme changes.
func (c *Console) Layout(ctx bloom.Context) bloom.Child { return onWindow(ctx, c.view) }
