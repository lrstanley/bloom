// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package ghostty is the emulator of Ghostty for a terminal of package
// [bloomfx.dev/petals/media/terminal]. It's fast, and knows what today's programs ask for.
//
//	m.term = terminal.New(ghostty.New, terminal.Shell())
//
// It's libghostty-vt, translated to Go, so it needs no C compiler or library. It adds about
// 4 MB to a program.
package ghostty

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"strings"
	"sync"
	"time"

	"bloomfx.dev/petals/media/terminal"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/reel/vt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// runtime has the emulators that aren't used anymore, for new ones.
var runtime = sync.OnceValue(func() *vt.Runtime { return vt.NewRuntime(-1) })

// over is a context that's done, to only read what's there already.
var over = func() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}()

// spare is how many rows more than asked for the history may have. The emulator drops the oldest
// rows a page at a time, so without them fewer than asked for would be left. It's a page of a
// terminal with 18 columns. Those of wider ones have fewer rows, and narrower ones can keep less
// than asked for.
const spare = 2500

// New is a [terminal.Engine]. The history has at most 100,000 rows, in 256 MiB of memory. Close to
// either, some fewer than asked for can be kept.
func New(c terminal.Config) (terminal.Emulator, error) {
	lines := 0
	if c.History > 0 {
		lines = min(c.History, vt.MaxScrollback) + spare
	}
	opts := []vt.Option{
		// The memory is only taken as the history grows. By default it ends after about a page.
		vt.WithScrollbackLines(lines), vt.WithScrollbackBytes(vt.MaxScrollbackBytes),
		vt.WithKittyStorage(0), // images aren't shown
	}
	if c.Cell.X > 0 && c.Cell.Y > 0 {
		opts = append(opts, vt.WithCellSize(c.Cell.X, c.Cell.Y))
	}
	t, err := runtime().Open(context.Background(), c.Cols, c.Rows, opts...)
	if err != nil {
		return nil, err
	}
	return &emulator{t: t, reply: c.Reply, event: c.Event, fg: t.Foreground(), bg: t.Background()}, nil
}

type emulator struct {
	t      *vt.Terminal
	reply  func([]byte)
	event  func(terminal.Event)
	fg, bg color.NRGBA // the default colors, if the program doesn't set others

	// What the program was known to have done last.
	bells, clips uint64
	notified     time.Duration
	running      bool // a command is

	marks   []vt.PromptMark // that prompts were made from
	prompts []terminal.PromptMark
	buf     [1 << 10]byte

	grid *vt.Buffer // what was in sight when gen was the screen's
	gen  uint64
}

// step starts what a shell tells about its commands. The emulator only has the last of those, so
// it's given them one at a time.
var step = []byte("\x1b]133;")

func (e *emulator) Write(p []byte) (n int, err error) {
	for err == nil && n < len(p) {
		end := len(p)
		if i := bytes.Index(p[n+1:], step); i >= 0 {
			end = n + 1 + i
		}
		var wrote int
		wrote, err = e.t.Write(p[n:end])
		n += wrote
		e.command()
	}
	e.answer()
	e.events()
	return n, err
}

func (e *emulator) Close() error { return e.t.Close() }

// answer sends what the emulator has for the program.
func (e *emulator) answer() {
	for {
		n, err := e.t.ReadContext(over, e.buf[:])
		if n > 0 {
			e.reply(e.buf[:n])
		}
		if err != nil || n == 0 {
			return
		}
	}
}

// events tells what the program did since the last time.
func (e *emulator) events() {
	if n := e.t.Bell().Count; n != e.bells {
		if e.bells = n; n > 0 {
			e.event(terminal.Bell{})
		}
	}
	if c := e.t.Clipboard(); c.Count != e.clips {
		if e.clips = c.Count; c.Count > 0 {
			e.event(terminal.Clipboard{Text: c.Text})
		}
	}
	for _, n := range e.t.Notifications() {
		if n.At > e.notified {
			e.notified = n.At
			e.event(terminal.Notification{Title: n.Title, Body: n.Body})
		}
	}
}

// command tells that a command started or ended, if the last step was that.
func (e *emulator) command() {
	p := e.t.Prompt()
	if running := p.Kind == vt.PromptOutput; running != e.running {
		e.running = running
		c := terminal.Command{Done: !running, Line: p.Command, Code: -1}
		if c.Done && p.HasExitCode {
			c.Code = p.ExitCode
		}
		e.event(c)
	}
}

func (e *emulator) Resize(cols, rows int) { _ = e.t.Resize(cols, rows); e.answer() }

func (e *emulator) Scroll(offset int) { _ = e.t.ScrollTo(offset) }

func (e *emulator) Held() bool { return e.t.Held() }

func (e *emulator) Release() { e.t.EndHold() }

func (e *emulator) Colors(c terminal.Colors) {
	was := dark(e.t.Background())
	nrgba := func(c, none color.Color) color.NRGBA {
		if c == nil {
			c = none
		}
		out, _ := color.NRGBAModel.Convert(c).(color.NRGBA)
		return out
	}
	var p vt.Palette
	for i, c := range c.ANSI {
		if c != nil {
			p.Set(uint8(i), nrgba(c, nil)) //nolint:gosec // there are 16
		}
	}
	_ = e.t.SetDefaultPalette(&p)
	_ = e.t.SetDefaultForeground(c.Foreground)
	_ = e.t.SetDefaultBackground(c.Background) // the last one, as it can tell the program
	e.fg, e.bg = nrgba(c.Foreground, e.fg), nrgba(c.Background, e.bg)
	e.answer()
	// The terminal itself only tells when dark turns to light, or back.
	if now := dark(e.t.Background()); now == was && e.mode(2031) {
		e.reply([]byte(ansi.LightDarkReport(now)))
	}
}

// dark reports whether the terminal says that a background is dark.
func dark(c color.NRGBA) bool { return 299*int(c.R)+587*int(c.G)+114*int(c.B) <= 1000*0xff/2 }

// Text reads the rows through the view, as the emulator only has the text of selections that it
// made itself. Nobody sees it scroll, because that's drawn from the same goroutine.
func (e *emulator) Text(from, to image.Point, block bool) string {
	history, was := e.t.ScrollbackLen(), e.t.ScrollbackOffset()
	_, rows := e.t.Size()
	to.Y = min(to.Y, history+rows-1)
	now := was
	defer func() {
		if now != was {
			e.Scroll(was)
		}
	}()
	var b strings.Builder
	for y := max(from.Y, 0); y <= to.Y; y++ {
		if top := history - now; y < top || y >= top+rows {
			now = max(history-y, 0)
			e.Scroll(now)
		}
		scr := e.screen()
		if scr == nil {
			break
		}
		at := y - (history - now)
		left, right := 0, scr.Width()-1
		if block || y == from.Y {
			left = from.X
		}
		if block || y == to.Y {
			right = min(to.X, right)
		}
		wrapped := scr.Wrapped(at) && !block // it goes on in the next one
		line := rowText(scr, at, left, right)
		if !wrapped || y == to.Y {
			line = strings.TrimRight(line, " ")
		}
		b.WriteString(line)
		if !wrapped && y < to.Y {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func rowText(scr *vt.Buffer, y, from, to int) string {
	var b strings.Builder
	for x := max(from, 0); x <= to; x++ {
		switch c := scr.CellAt(x, y); {
		case c == nil:
		case c.Content != "":
			b.WriteString(c.Content)
		case c.Width != 0:
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// screen returns the cells in sight. They stay as they are.
func (e *emulator) screen() *vt.Buffer {
	if n := e.t.GridGeneration(); e.grid == nil || n != e.gen { // a copy of it is as large as all cells
		e.grid, e.gen = e.t.Screen(), n
	}
	return e.grid
}

func (e *emulator) mode(n int) bool {
	on, ok := e.t.Mode(vt.Mode{Number: n})
	return on && ok
}

func (e *emulator) State() terminal.State {
	s := e.t.State()
	out := terminal.State{
		Title: s.Title, Dir: s.WorkingDirectory, Alt: s.AltScreen,
		History: s.ScrollbackLen, Offset: s.ScrollbackOffset, Reversed: s.ReverseColors,
		Cursor: terminal.Cursor{
			Point: image.Pt(s.Cursor.X, s.Cursor.Y), Hidden: !s.Cursor.Visible || s.Cursor.X < 0 || s.Cursor.Y < 0,
			Blink: s.Cursor.Blink,
		},
		Modes: terminal.ModesOf(e.mode),
	}
	switch s.Cursor.Shape {
	case vt.CursorUnderline:
		out.Cursor.Shape = tea.CursorUnderline
	case vt.CursorBar:
		out.Cursor.Shape = tea.CursorBar
	case vt.CursorBlock, vt.CursorBlockHollow:
		out.Cursor.Shape = tea.CursorBlock
	}
	if s.CursorColorSet {
		out.Cursor.Color = s.CursorColor
	}
	if s.Foreground != e.fg {
		out.Foreground = s.Foreground
	}
	if s.Background != e.bg {
		out.Background = s.Background
	}
	out.Progress = progress(&s)
	if len(e.marks) != len(s.PromptMarks) || len(e.marks) > 0 && &e.marks[0] != &s.PromptMarks[0] {
		e.marks, e.prompts = s.PromptMarks, make([]terminal.PromptMark, len(s.PromptMarks))
		for i, m := range s.PromptMarks {
			e.prompts[i] = terminal.PromptMark{Row: m.Row, Failed: m.Failed()}
		}
	}
	out.Prompts = e.prompts
	return out
}

// progress returns the progress that's in a state. A program that reports its status tells it
// with that (OSC 7501), and no longer with OSC 9;4.
func progress(s *vt.State) terminal.Progress {
	if s.ProgramStatusReported {
		if len(s.ProgramStatuses) == 0 || s.ProgramStatuses[0].ID != "" {
			return terminal.Progress{}
		}
		p := s.ProgramStatuses[0]
		out := terminal.Progress{Percent: max(p.Progress, 0)}
		switch {
		case p.State == vt.ProgramError:
			out.State = terminal.ProgressError
		case p.State == vt.ProgramBlocked:
			out.State = terminal.ProgressWarning
		case p.State != vt.ProgramWorking:
			return terminal.Progress{}
		case p.Progress < 0:
			out.State = terminal.ProgressBusy
		default:
			out.State = terminal.ProgressNormal
		}
		return out
	}
	out := terminal.Progress{Percent: max(s.Progress.Percent, 0)}
	switch s.Progress.State {
	case vt.ProgressSet:
		out.State = terminal.ProgressNormal
	case vt.ProgressError:
		out.State = terminal.ProgressError
	case vt.ProgressIndeterminate:
		out.State = terminal.ProgressBusy
	case vt.ProgressPause:
		out.State = terminal.ProgressWarning
	case vt.ProgressRemove:
		return terminal.Progress{}
	}
	return out
}

// indexed are the 256 colors as those of a [uv.Style], where the first 16 are the basic ones.
var indexed = func() (out [256]color.Color) {
	for i := range out {
		if out[i] = ansi.IndexedColor(i); i < 16 {
			out[i] = ansi.BasicColor(i) //nolint:gosec // It's below 16.
		}
	}
	return out
}()

func colorOf(c color.Color) color.Color {
	if i, ok := c.(vt.Indexed); ok {
		return indexed[i]
	}
	return c
}

func (e *emulator) Draw(scr uv.Screen, area uv.Rectangle) {
	from := e.screen()
	if from == nil {
		return
	}
	var c uv.Cell
	for y := range min(from.Height(), area.Dy()) {
		for x, w := 0, min(from.Width(), area.Dx()); x < w; x += c.Width {
			in := from.CellAt(x, y)
			c = uv.Cell{Content: in.Content, Width: max(in.Width, 1)}
			if in.Content == "" {
				c.Content = " "
			}
			if in.Style != (vt.Style{}) {
				s := &in.Style
				c.Style = uv.Style{
					Fg: colorOf(s.Fg), Bg: colorOf(s.Bg), UnderlineColor: colorOf(s.UnderlineColor),
					Underline: uv.Underline(s.Underline), Attrs: uint8(s.Attrs), // the numbers are those of SGR
				}
			}
			if in.Link.URL != "" {
				c.Link = uv.Link{URL: in.Link.URL, Params: in.Link.Params}
			}
			scr.SetCell(area.Min.X+x, area.Min.Y+y, &c)
		}
	}
}
