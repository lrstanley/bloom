// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package cvt is the emulator of Charm for a terminal of package
// [bloomfx.dev/petals/media/terminal].
//
//	m.term = terminal.New(cvt.New, terminal.Shell())
//
// It adds less to a program than [bloomfx.dev/petals/media/terminal/ghostty] does, and tells
// those that ask for it when a key is released. It's slower with much output, and needs more
// memory for the history.
package cvt

import (
	"image"
	"image/color"
	"io"

	"bloomfx.dev/petals/media/terminal"
	tea "charm.land/bubbletea/v2"
	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// reverse is the mode where the default colors change places.
const reverse = ansi.DECMode(5)

// New is a [terminal.Engine].
func New(c terminal.Config) (terminal.Emulator, error) {
	e := &emulator{t: cvt.NewEmulator(c.Cols, c.Rows), modes: map[ansi.Mode]bool{}}
	e.cursor = e.t.CursorColor()
	e.Colors(terminal.Colors{})
	e.t.SetScrollbackSize(c.History)
	if c.Cell.X > 0 && c.Cell.Y > 0 {
		e.t.SetCellSize(c.Cell.X, c.Cell.Y)
	}
	// Images aren't shown. The emulator would also send a part of what's wrong with one back, as
	// if the user had typed it.
	e.t.RegisterApcHandler(func([]byte) bool { return true })
	running := false
	e.t.SetCallbacks(cvt.Callbacks{
		Bell:             func() { c.Event(terminal.Bell{}) },
		Title:            func(s string) { e.title = s },
		WorkingDirectory: func(s string) { e.dir = s },
		Notify:           func(title, body string) { c.Event(terminal.Notification{Title: title, Body: body}) },
		WriteClipboard:   func(_ byte, data []byte) { c.Event(terminal.Clipboard{Text: string(data)}) },
		Progress:         e.report,
		EnableMode:       func(m ansi.Mode) { e.modes[m] = true },
		DisableMode:      func(m ansi.Mode) { e.modes[m] = false },
		SemanticPrompt: func(mark cvt.PromptMark, code int) {
			if run := mark == cvt.OutputStart; run != running {
				running = run
				c.Event(terminal.Command{Done: !run, Code: code})
			}
		},
	})
	go e.answer(c.Reply)
	return e, nil
}

type emulator struct {
	t          *cvt.Emulator
	title, dir string
	progress   terminal.Progress
	modes      map[ansi.Mode]bool // those that the program turned on or off
	// The default colors.
	fg, bg, cursor color.Color
}

// answer sends what the emulator has for the program, until it's closed. The emulator waits
// for that.
func (e *emulator) answer(reply func([]byte)) {
	buf := make([]byte, 1<<10)
	for {
		n, err := e.t.Read(buf)
		if n > 0 {
			reply(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

// answered waits until what the emulator sent has been given to the program, so that it's
// there before what's sent next.
func (e *emulator) answered() {
	// A write of nothing waits for the next read, which is after what was read before was sent.
	_, _ = io.WriteString(e.t.InputPipe(), "")
}

func (e *emulator) Write(p []byte) (int, error) { return e.t.Write(p) }

func (e *emulator) Close() error { return e.t.Close() }

func (e *emulator) Resize(cols, rows int) { e.t.Resize(cols, rows) }

func (e *emulator) Scroll(offset int) { e.t.SetScrollOffset(offset) }

func (e *emulator) Key(k tea.KeyMsg) {
	switch k := k.(type) {
	case tea.KeyPressMsg:
		e.t.SendKey(uv.KeyPressEvent(k))
	case tea.KeyReleaseMsg:
		e.t.SendKey(uv.KeyReleaseEvent(k))
	}
	e.answered()
}

func (e *emulator) Colors(c terminal.Colors) {
	for i, c := range c.ANSI {
		e.t.SetIndexedColor(i, c)
	}
	was := dark(e.t.BackgroundColor())
	// A program that resets its colors sets them to the defaults of that time.
	fgSet, bgSet := e.t.ForegroundColor() != e.fg, e.t.BackgroundColor() != e.bg
	if e.fg = c.Foreground; e.fg == nil {
		e.fg = color.White
	}
	if e.bg = c.Background; e.bg == nil {
		e.bg = color.Black
	}
	e.t.SetDefaultForegroundColor(e.fg)
	e.t.SetDefaultBackgroundColor(e.bg)
	if !fgSet {
		e.t.SetForegroundColor(e.fg)
	}
	if !bgSet {
		e.t.SetBackgroundColor(e.bg)
	}
	// The terminal itself only tells when dark turns to light, or back.
	if now := dark(e.t.BackgroundColor()); now == was && e.modes[ansi.ModeLightDark] {
		_, _ = io.WriteString(e.t.InputPipe(), ansi.LightDarkReport(now))
		e.answered()
	}
}

// dark reports whether the terminal says that a background is dark.
func dark(c color.Color) bool {
	g, _ := color.GrayModel.Convert(c).(color.Gray)
	return g.Y < 128
}

func (e *emulator) Text(from, to image.Point, block bool) string {
	first := e.history()
	if !block {
		return e.t.Text(uv.Pos(from.X, from.Y-first), uv.Pos(to.X, to.Y-first))
	}
	var out []byte
	for y := from.Y; y <= to.Y; y++ {
		if y > from.Y {
			out = append(out, '\n')
		}
		out = append(out, e.t.Text(uv.Pos(from.X, y-first), uv.Pos(to.X, y-first))...)
	}
	return string(out)
}

// history returns how many rows there are above the screen.
func (e *emulator) history() int {
	if e.t.IsAltScreen() {
		return 0
	}
	return e.t.ScrollbackLen()
}

// report notes a progress.
func (e *emulator) report(state, percent int) {
	p := terminal.Progress{Percent: max(percent, 0)}
	switch state {
	case 1:
		p.State = terminal.ProgressNormal
	case 2:
		p.State = terminal.ProgressError
	case 3:
		p.State = terminal.ProgressBusy
	case 4:
		if p.State = terminal.ProgressWarning; percent < 0 {
			p.Percent = e.progress.Percent
		}
	}
	e.progress = p
}

func (e *emulator) State() terminal.State {
	s := terminal.State{
		Title: e.title, Dir: e.dir, Alt: e.t.IsAltScreen(), Progress: e.progress,
		History: e.history(), Offset: e.t.ScrollOffset(), Reversed: e.modes[reverse],
		Modes: terminal.ModesOf(func(n int) bool {
			on, ok := e.modes[ansi.DECMode(n)]
			return on || !ok && n == 1007 // the wheel's is on by default, as in most terminals
		}),
	}
	if s.Alt {
		s.Offset = 0
	}
	at := e.t.CursorPosition()
	shape, blink := e.t.CursorStyle()
	s.Cursor = terminal.Cursor{
		Point: image.Pt(at.X, at.Y+s.Offset), Blink: blink, Shape: tea.CursorShape(shape), Color: unless(e.t.CursorColor(), e.cursor),
	}
	s.Cursor.Hidden = e.t.CursorHidden() || s.Cursor.Y >= e.t.Height()
	s.Foreground, s.Background = unless(e.t.ForegroundColor(), e.fg), unless(e.t.BackgroundColor(), e.bg)
	for _, row := range e.t.Marks(cvt.PromptStart) {
		s.Prompts = append(s.Prompts, terminal.PromptMark{Row: row + s.History})
	}
	return s
}

// unless returns c, or nil if it's the default.
func unless(c, def color.Color) color.Color {
	if c == def {
		return nil
	}
	return c
}

func (e *emulator) Draw(scr uv.Screen, area uv.Rectangle) {
	e.t.Draw(plain{scr, e.t.ForegroundColor(), e.t.BackgroundColor()}, area)
}

// plain is a screen where cells in the default colors have none.
type plain struct {
	uv.Screen

	fg, bg color.Color
}

func (p plain) SetCell(x, y int, c *uv.Cell) {
	if c != nil && (c.Style.Fg != nil && c.Style.Fg == p.fg || c.Style.Bg != nil && c.Style.Bg == p.bg) {
		c2 := *c
		c2.Style.Fg, c2.Style.Bg = unless(c2.Style.Fg, p.fg), unless(c2.Style.Bg, p.bg)
		c = &c2
	}
	p.Screen.SetCell(x, y, c)
}
