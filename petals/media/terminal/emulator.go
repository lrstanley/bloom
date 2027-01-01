// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"image"
	"image/color"
	"io"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// Engine makes an [Emulator]. Packages [bloomfx.dev/petals/media/terminal/ghostty] and
// [bloomfx.dev/petals/media/terminal/cvt] have one each.
type Engine func(Config) (Emulator, error)

// Config is what an [Engine] makes an [Emulator] for.
type Config struct {
	// Cols and Rows are the size of the screen, in cells.
	Cols, Rows int
	// History is how many rows that have left the screen are kept at least.
	History int
	// Cell is the size of a cell in pixels, for programs that ask.
	Cell image.Point
	// Reply sends bytes to the program, such as the answer to what it asked the terminal. It
	// doesn't keep p, and never waits. It may be called from any goroutine.
	Reply func(p []byte)
	// Event tells what the program did at one point in time. It's only called from within
	// [Emulator.Write].
	Event func(Event)
}

// Emulator is a terminal without a window: it reads what a program writes, and has the screen
// that results.
//
// Its methods are called from a single goroutine, which isn't the one that the program draws
// in, so an emulator needs no locks. They must not wait for anything, such as for the program
// to read a reply.
//
// An Emulator can also be an [io.Closer]. It's then closed after its last use. If it can hold
// what it shows back while a program draws (mode 2026), it's also a [Holder].
type Emulator interface {
	// Write takes what the program writes.
	io.Writer
	// Drawable draws the rows in sight into an area as large as the screen. It sets each cell,
	// but for those that a wide one before them covers.
	// A cell in the default colors has none, and one in one of the 16 basic colors has an
	// [github.com/charmbracelet/x/ansi.BasicColor], so that it's in those of the user's
	// terminal. The cursor isn't drawn.
	uv.Drawable

	// State returns what there is besides the cells. Slices in it must not change later.
	State() State
	// Resize sets the size of the screen. It's at least a cell.
	Resize(cols, rows int)
	// Scroll puts the rows in sight that many rows above the last ones. With 0, they follow
	// what the program writes, and otherwise they stay on the same text.
	Scroll(offset int)
	// Key sends a key to the program with Reply, as it asked for them. Releases are only for
	// programs that ask for those too.
	Key(k tea.KeyMsg)
	// Text returns the text from a cell to another, both included. Rows are counted from the
	// first one in the history. With block set, it's that of the rectangle between them.
	Text(from, to image.Point, block bool) string
	// Colors sets what programs that ask are told the colors to be. It doesn't change the
	// cells. Those that the program set itself go before them. A program that asked to be told
	// of new colors (mode 2031) is, also if they're as dark or light as those before. By then,
	// all of them are set, because it may ask for them at once.
	Colors(c Colors)
}

// Colors are those that a program doesn't pick itself. Any of them can be nil if it's unknown.
type Colors struct {
	// Foreground and Background are the default ones.
	Foreground, Background color.Color
	// ANSI are the 16 basic ones, which programs know by their number.
	ANSI [16]color.Color
}

// Holder is an [Emulator] that knows while a program is in the middle of drawing.
type Holder interface {
	// Held reports whether the screen is being held back. It must not be for longer than a
	// second or so, for when a program never gets to the end.
	Held() bool
	// Release shows the screen as it is, for when the program has ended.
	Release()
}

// State is what an [Emulator] has besides the cells.
type State struct {
	// Title is the window's title, and Dir the directory the program is in, as a file URL or
	// a path. They're as the program sent them.
	Title, Dir string
	// Cursor is where the program's cursor is.
	Cursor Cursor
	// Alt reports whether the program uses the other screen, which has no history. Those that
	// fill the screen do.
	Alt bool
	// History is how many rows there are above the screen, and Offset how many of them the
	// view is scrolled up by.
	History, Offset int
	// Progress is how far the program says it is.
	Progress Progress
	// Prompts are where a shell showed its prompt, from the first to the last.
	Prompts []PromptMark
	// Foreground and Background are the default colors if the program set them, or nil.
	// Reversed has the two change places.
	Foreground, Background color.Color
	Reversed               bool
	// Modes are what the program asked to be sent.
	Modes Modes
}

// Cursor is a program's cursor.
type Cursor struct {
	// Point is its cell among those in sight.
	image.Point

	// Hidden is set if the program hid it, or if it's out of sight.
	Hidden bool
	Shape  tea.CursorShape
	Blink  bool
	// Color is nil for the default one.
	Color color.Color
}

// Modes are what a program asked to be sent, besides keys.
type Modes struct {
	// Mouse is which events of the mouse it gets, and Encoding how.
	Mouse    MouseMode
	Encoding MouseEncoding
	// Focus is whether it's told when it gets the focus and when it loses it (mode 1004).
	Focus bool
	// Paste is whether what's pasted is marked as such (mode 2004).
	Paste bool
	// Wheel is whether the wheel sends arrow keys on the other screen (mode 1007).
	Wheel bool
}

// MouseMode is which events of the mouse a program gets.
type MouseMode uint8

const (
	// MouseOff is for none. The mouse then selects text, and the wheel scrolls.
	MouseOff MouseMode = iota
	// MousePress is for presses only (mode 9).
	MousePress
	// MouseClick is for presses, releases and the wheel (mode 1000).
	MouseClick
	// MouseDrag also is for motion while a button is down (mode 1002).
	MouseDrag
	// MouseMotion is for all motion (mode 1003).
	MouseMotion
)

// MouseEncoding is how the events of the mouse are written.
type MouseEncoding uint8

const (
	// EncodingX10 has a byte for each coordinate, and can't tell those after 223.
	EncodingX10 MouseEncoding = iota
	// EncodingUTF8 has a character for each (mode 1005).
	EncodingUTF8
	// EncodingURXVT has decimal numbers (mode 1015).
	EncodingURXVT
	// EncodingSGR does too, and tells which button was released (mode 1006).
	EncodingSGR
	// EncodingPixels is the same with pixels in place of cells (mode 1016).
	EncodingPixels
)

// ModesOf returns the modes of a program, for an [Emulator]. on reports whether a mode is on, by
// its number.
func ModesOf(on func(mode int) bool) Modes {
	m := Modes{Focus: on(1004), Paste: on(2004), Wheel: on(1007)}
	switch { // the one that tells most
	case on(1003):
		m.Mouse = MouseMotion
	case on(1002):
		m.Mouse = MouseDrag
	case on(1000):
		m.Mouse = MouseClick
	case on(9):
		m.Mouse = MousePress
	default:
		return m
	}
	switch {
	case on(1016):
		m.Encoding = EncodingPixels
	case on(1006):
		m.Encoding = EncodingSGR
	case on(1015):
		m.Encoding = EncodingURXVT
	case on(1005):
		m.Encoding = EncodingUTF8
	}
	return m
}

// Progress is how far a program says it is (OSC 9;4).
type Progress struct {
	State ProgressState
	// Percent is from 0 to 100. It's 0 if the program doesn't say.
	Percent int
}

// ProgressState is what kind of progress there is.
type ProgressState uint8

const (
	// ProgressNone is without any.
	ProgressNone ProgressState = iota
	// ProgressNormal is for work that goes well.
	ProgressNormal
	// ProgressError is for work that failed.
	ProgressError
	// ProgressBusy is for work of unknown length.
	ProgressBusy
	// ProgressWarning is for work that's paused, or that needs attention.
	ProgressWarning
)

// Bar returns the progress for [tea.View.ProgressBar], so that the user's own terminal shows
// it. It's nil if there's none.
func (p Progress) Bar() *tea.ProgressBar {
	switch p.State {
	case ProgressNormal:
		return tea.NewProgressBar(tea.ProgressBarDefault, p.Percent)
	case ProgressError:
		return tea.NewProgressBar(tea.ProgressBarError, p.Percent)
	case ProgressBusy:
		return tea.NewProgressBar(tea.ProgressBarIndeterminate, p.Percent)
	case ProgressWarning:
		return tea.NewProgressBar(tea.ProgressBarWarning, p.Percent)
	case ProgressNone:
	}
	return nil
}

// PromptMark is a prompt of a shell.
type PromptMark struct {
	// Row is counted from the first one in the history.
	Row int
	// Failed is set if the command that was typed there failed.
	Failed bool
}

// Event is what a program did at one point in time: a [Bell], [Notification], [Clipboard] or
// [Command].
type Event interface{ event() }

// Bell is for when it rang the bell.
type Bell struct{}

// Notification is what it wants the user to know (OSC 9 and 777).
type Notification struct{ Title, Body string }

// Clipboard is the text that it wants to be copied (OSC 52).
type Clipboard struct{ Text string }

// Command is a step of a shell with the command that was typed (OSC 133).
type Command struct {
	// Done is false as it starts, and true once it ended.
	Done bool
	// Line is what was typed, if the shell tells.
	Line string
	// Code is the exit code, or -1 if the shell doesn't tell.
	Code int
}

func (Bell) event()         {}
func (Notification) event() {}
func (Clipboard) event()    {}
func (Command) event()      {}
