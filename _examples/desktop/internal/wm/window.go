// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package wm

import (
	"image"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// Window is a window on the desktop. Set its exported fields before giving it
// to [Manager.Open]. The manager sets the others.
type Window struct {
	// Key identifies the window for [Manager.Find]. The desktop uses the app
	// and the file it shows. It must be comparable.
	Key any

	Title   string  // the window's name, on its title bar and taskbar button
	Glyph   string  // the app's icon, beside the title
	Content Content // what the window shows inside its frame

	// Rect is where the window first opens, relative to the desktop, which is
	// the screen without the taskbar. Once the window is open, Rect is where
	// it goes back to when it is no longer maximized or snapped.
	Rect image.Rectangle
	Min  image.Point // the smallest size the window can be resized to
	// Cascade offsets the window down and to the right as it opens, by up to
	// three steps. The step changes with each window opened, so that windows
	// with the same Rect don't cover each other.
	Cascade bool

	id    bloom.ID
	seq   int // the order the window opened in, from 0
	snap  snap
	shut  bool          // closed, and removed once it has faded out
	slide bool          // whether the window slides to and from the taskbar, as when minimized
	pres  anim.Presence // hidden while closing or minimized
}

// Content is what a window shows. It is a component that lays itself out and
// takes messages, for example a [theme.ChangeMsg] with new styles. f is the
// frame on screen.
type Content interface {
	bloom.Child
	Update(msg tea.Msg, f *bloom.Frame) tea.Cmd
}

// Initer is a [Content] with something to start as its window opens.
type Initer interface{ Init() tea.Cmd }

// Menuer is a [Content] that adds items to the menu of its window.
type Menuer interface{ Menu() []menu.Item }

// Status is what the program in a window says about itself.
type Status struct {
	Title    string            // replaces the window's own, unless it's empty
	Progress terminal.Progress // how far the program is, if it works on something
	Alert    bool              // whether it wants to be looked at
}

// Reporter is a [Content] that has a status. It shows on the window's title
// bar and on its taskbar button.
type Reporter interface{ Status() Status }

// Status returns what the window's content says about itself, with the
// window's own title if it says none.
func (w *Window) Status() Status {
	var st Status
	if r, ok := w.Content.(Reporter); ok {
		st = r.Status()
	}
	if st.Title == "" {
		st.Title = w.Title
	}
	return st
}

// Closer is a [Content] that has to be told when its window is gone.
type Closer interface{ Close() }

// release tells the window's content that the window is gone.
func (w *Window) release() {
	if c, ok := w.Content.(Closer); ok {
		c.Close()
	}
}

// ID returns the ID of the window's layer. The window keeps it while moving
// up and down the stack, so that Animate can follow the window. The nodes in
// the window are identified by their position inside it. A press on a button
// of a window at the back brings the window to the front, and the release
// still clicks the button.
func (w *Window) ID() bloom.ID { return w.id }

// Seq returns the window's place in the order the windows opened. A window
// opened later has a greater number.
func (w *Window) Seq() int { return w.seq }

// Shown reports whether the window is open, and not minimized or closing.
func (w *Window) Shown() bool { return w.pres.Shown() }

// Closing reports whether the window was closed, and is fading out.
func (w *Window) Closing() bool { return w.shut }

// fit returns r, grown to the window's smallest size if it is smaller. The
// top left corner stays where it is.
func (w *Window) fit(r image.Rectangle) image.Rectangle {
	r.Max = image.Pt(max(r.Max.X, r.Min.X+w.Min.X), max(r.Max.Y, r.Min.Y+w.Min.Y))
	return r
}

// snap says where a window is held while it is not at its own rectangle.
type snap int

const (
	snapNone  snap = iota
	snapMax        // the whole desktop
	snapLeft       // the left half of the desktop
	snapRight      // the right half of the desktop
)
