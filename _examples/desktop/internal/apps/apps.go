// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package apps has the desktop's apps, which are what the windows show, and
// the desktop's icons, which launch them. The apps don't open windows or
// change the theme themselves. They send a message for the desktop to handle,
// for example [OpenMsg] or [theme.ChangeMsg], so that none of them depends on
// the desktop.
//
// Most of the apps are a petal in a window. Their files are on a [Disk] in
// memory, which they share.
package apps

import (
	"image"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// App is an app a window can show.
type App int

const (
	Files App = iota
	Notes
	Calc
	Settings
	Terminal
	Examples
	// Document is the app of a window with a Markdown file to read, and Example
	// that of one that an example runs in. They aren't in [All], because the
	// other apps open them.
	Document
	Example
)

// All lists the apps, in the order that the icons and the start menu show
// them.
var All = []App{Files, Notes, Calc, Settings, Terminal, Examples}

// spec describes an app. name and glyph are its name and icon, shown on its
// title bar and the taskbar, and as its desktop icon. place is where its
// window first opens, and min is the smallest size the window can have.
type spec struct {
	name  string
	glyph string
	place image.Rectangle
	min   image.Point
}

var specs = [...]spec{
	Files:    {"Files", "▤", image.Rect(14, 2, 78, 17), image.Pt(24, 8)},
	Notes:    {"Notes", "✎", image.Rect(24, 4, 80, 20), image.Pt(24, 6)},
	Calc:     {"Calculator", "▦", image.Rect(66, 1, 97, 14), image.Pt(27, 13)},
	Settings: {"Settings", "⚙", image.Rect(24, 2, 56, 17), image.Pt(26, 8)},
	Terminal: {"Terminal", "❯", image.Rect(16, 3, 88, 25), image.Pt(24, 6)},
	Examples: {"Examples", "✿", image.Rect(20, 4, 56, 24), image.Pt(26, 8)},
	Document: {"Document", "¶", image.Rect(34, 5, 92, 25), image.Pt(24, 6)},
	Example:  {"Example", "✿", image.Rect(14, 1, 96, 27), image.Pt(24, 6)},
}

// Name returns the app's name.
func (a App) Name() string { return specs[a].name }

// Glyph returns the app's icon.
func (a App) Glyph() string { return specs[a].glyph }

// Place returns where the app's window first opens.
func (a App) Place() image.Rectangle { return specs[a].place }

// Min returns the smallest size the app's window can be resized to.
func (a App) Min() image.Point { return specs[a].min }

// LaunchMsg asks the desktop to launch an app, maximized if Max is set. The
// app's icon and the start menu send it.
type LaunchMsg struct {
	App App
	Max bool
}

// RunMsg asks the desktop to run an example in a window of its own.
type RunMsg struct{ Name string }

// openLabel is what the menus call opening something.
const openLabel = "Open"

// OpenMsg asks the desktop to open a file: to read if it's Markdown, and to
// edit otherwise.
type OpenMsg struct{ File string }

// EditMsg asks the desktop to open a file to edit, whatever it is.
type EditMsg struct{ File string }

// App returns the app that opens the file.
func (m OpenMsg) App() App {
	if isMarkdown(m.File) {
		return Document
	}
	return Notes
}

// DeletedMsg tells the desktop that a file was deleted. Text is what was in
// it, to bring it back.
type DeletedMsg struct{ File, Text string }

func send(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }

// onWindow returns c, a petal, in the colors of the window that it's in. They
// come with the context, so they also follow a new theme.
func onWindow(ctx bloom.Context, c bloom.Child) bloom.BoxNode {
	return bloom.Box(lipgloss.NewStyle(), c).Theme(ctx.Theme().Theme().On(style.Surface))
}
