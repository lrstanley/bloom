// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"image"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// KeyMap holds the keys that a [View] handles while it has focus.
type KeyMap struct {
	// Release takes the keyboard from the program. Pressed again, it gives it back, and the
	// program gets the key itself.
	Release key.Binding
	// PageUp, PageDown, Top and Bottom scroll while the program has the keyboard, unless it
	// fills the screen. It then gets these keys too.
	PageUp, PageDown, Top, Bottom key.Binding
	// Copy copies what's selected.
	Copy key.Binding

	// The others are for while the program doesn't have the keyboard. Capture gives it back.
	Capture key.Binding
	// Restart starts the program again once it has ended.
	Restart key.Binding
	// LineUp, LineDown, HalfUp, HalfDown, ScreenUp, ScreenDown, First and Last scroll.
	LineUp, LineDown, HalfUp, HalfDown, ScreenUp, ScreenDown, First, Last key.Binding
	// PrevPrompt and NextPrompt scroll to where a command was typed, in a shell that tells.
	PrevPrompt, NextPrompt key.Binding
	// Yank copies what's selected, and Clear ends the selection.
	Yank, Clear key.Binding
}

// DefaultKeyMap returns the default keys.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Release:    key.New("terminal.release", "release the keyboard", "ctrl+\\").WithHelp("ctrl+\\"),
		PageUp:     key.New("terminal.page-up", "page up", "shift+pgup").WithGroup("scroll").WithSecondary(),
		PageDown:   key.New("terminal.page-down", "page down", "shift+pgdown").WithGroup("scroll").WithSecondary(),
		Top:        key.New("terminal.top", "start", "shift+home").WithSecondary(),
		Bottom:     key.New("terminal.bottom", "end", "shift+end").WithSecondary(),
		Copy:       key.New("terminal.copy", "copy", "ctrl+shift+c", "super+c").WithSecondary(),
		Capture:    key.New("terminal.capture", "type", "enter", "i"),
		Restart:    key.New("terminal.restart", "restart", "enter", "r"),
		LineUp:     key.New("terminal.line-up", "up", "up", "k").WithHelp("↑").WithGroup("scroll"),
		LineDown:   key.New("terminal.line-down", "down", "down", "j").WithHelp("↓").WithGroup("scroll"),
		HalfUp:     key.New("terminal.half-up", "half a page up", "u", "ctrl+u").WithSecondary(),
		HalfDown:   key.New("terminal.half-down", "half a page down", "d", "ctrl+d").WithSecondary(),
		ScreenUp:   key.New("terminal.screen-up", "page up", "pgup", "ctrl+b").WithSecondary(),
		ScreenDown: key.New("terminal.screen-down", "page down", "pgdown", "ctrl+f", "space").WithSecondary(),
		First:      key.New("terminal.first", "start", "g", "home").WithSecondary(),
		Last:       key.New("terminal.last", "end", "G", "end").WithSecondary(),
		PrevPrompt: key.New("terminal.prev-prompt", "previous prompt", "[").WithGroup("prompts"),
		NextPrompt: key.New("terminal.next-prompt", "next prompt", "]").WithGroup("prompts"),
		Yank:       key.New("terminal.yank", "copy", "y"),
		Clear:      key.New("terminal.clear", "clear", "esc").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the view's IDs.
var _ = key.Register(DefaultKeyMap())

// handlers returns the view's bindings.
func (v *View) handlers() []key.Handler {
	km := v.keys.Get()
	scroll := func(b key.Binding, by func(rows int) int) key.Handler {
		return key.Do(b, func() tea.Cmd { v.Scroll(by(max(v.frame.h, 1))); return nil })
	}
	to := func(b key.Binding, row int) key.Handler {
		return key.Do(b, func() tea.Cmd { v.ScrollTo(row); return nil })
	}
	const last = 1 << 30
	up := func(rows int) int { return max(rows-1, 1) } // with a row of what was there before
	down := func(rows int) int { return -up(rows) }

	if v.Captured() {
		scrolls := func() bool { return !v.frame.state.Alt }
		hs := []key.Handler{
			key.Captures(key.CaptureAll),
			key.Do(km.Release, v.Release),
			scroll(km.PageUp, up).When(scrolls), scroll(km.PageDown, down).When(scrolls),
			to(km.Top, 0).When(scrolls), to(km.Bottom, last).When(scrolls),
			key.Do(km.Copy, v.Copy).When(v.hasSelection),
		}
		return append(append(hs, v.extra...), key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
			v.ClearSelection()
			v.run.key(k)
			return nil, true
		}))
	}
	prompts := func() bool { return v.run != nil && len(v.frame.state.Prompts) > 0 }
	jump := func(b key.Binding, down bool) key.Handler {
		return key.Do(b, func() tea.Cmd { v.run.jump(down); return nil }).When(prompts)
	}
	scrolls := func() bool { return v.frame.state.History > 0 }
	hs := []key.Handler{
		key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
			if !v.Running() || !km.Release.Matches(k) {
				return nil, false
			}
			v.run.key(k)
			return v.Capture(), true
		}),
		key.Do(km.Capture, v.Capture).When(v.Running),
		key.Do(km.Restart, v.Restart).When(func() bool { return v.exit != nil }),
		scroll(km.LineUp, func(int) int { return 1 }).When(scrolls), scroll(km.LineDown, func(int) int { return -1 }).When(scrolls),
		scroll(km.HalfUp, func(rows int) int { return (rows + 1) / 2 }).When(scrolls),
		scroll(km.HalfDown, func(rows int) int { return -(rows + 1) / 2 }).When(scrolls),
		scroll(km.ScreenUp, up).When(scrolls), scroll(km.ScreenDown, down).When(scrolls),
		scroll(km.PageUp, up).When(scrolls), scroll(km.PageDown, down).When(scrolls),
		to(km.First, 0).When(scrolls), to(km.Last, last).When(scrolls), to(km.Top, 0).When(scrolls), to(km.Bottom, last).When(scrolls),
		jump(km.PrevPrompt, false), jump(km.NextPrompt, true),
		key.Do(km.Yank, v.Copy).When(v.hasSelection), key.Do(km.Copy, v.Copy).When(v.hasSelection),
		key.Do(km.Clear, func() tea.Cmd { v.ClearSelection(); return nil }).When(v.hasSelection),
	}
	return append(hs, v.extra...)
}

// HandleKey handles key press k while the view has focus, and reports whether it used the
// key. f is the frame on screen. Use it only in a program that routes keys itself instead of
// with [bloom.Root.Update].
func (v *View) HandleKey(k tea.KeyPressMsg, _ *bloom.Frame) (tea.Cmd, bool) {
	if !v.Focused() {
		return nil, false
	}
	return key.Run(k, v.handlers()...)
}

// pointer is what the mouse does.
type pointer struct {
	sends  bool // what's dragged is for the program
	picks  bool // what's dragged is selected
	at     image.Point
	last   time.Time // when the last press was
	clicks int       // how many there were in a row
	from   selection // what the first press selected
}

// clicking is how long there is between two presses of a double click at most.
const clicking = 400 * time.Millisecond

// tracks reports whether the program gets an event of the mouse. With shift held, it's always
// the view's, so that text can be selected whatever the program does.
func (v *View) tracks(m tea.Mouse) bool {
	return v.Running() && v.frame.state.Modes.Mouse != MouseOff && !m.Mod.Contains(tea.ModShift)
}

// onDrag handles the left button.
func (v *View) onDrag(e on.Event) tea.Cmd {
	if v.run == nil {
		return nil
	}
	at := image.Pt(e.X, e.Y+v.drawn.shift)
	if e.Canceled { // the program is told that the button came up, and a selection stays
		if v.pointer.sends {
			v.run.pointer(tea.MouseReleaseMsg{Button: tea.MouseLeft}, v.pointer.at, 0)
		}
		v.pointer.sends, v.pointer.picks = false, false
		return nil
	}
	press, ok := e.Msg.(tea.MouseClickMsg)
	if ok {
		return v.onPress(press, at)
	}
	v.pointer.at = at
	if v.pointer.sends {
		v.run.pointer(e.Msg, at, 0)
		if e.Done {
			v.pointer.sends = false
		}
		return nil
	}
	if !v.pointer.picks || !e.Done && e.Screen == e.Start && v.selection == 0 {
		return nil
	}
	switch {
	case e.Done:
		v.pointer.picks = false
		if v.selection != 0 && !v.noSelect {
			return v.Copy()
		}
		return nil
	case at.Y < 0:
		v.Scroll(1)
	case at.Y >= v.frame.h:
		v.Scroll(-1)
	}
	s := v.pointer.from
	s.block = e.Msg.Mouse().Mod.Contains(tea.ModAlt)
	to := v.around(v.cellAt(at), v.pointer.clicks)
	if a, _ := to.ordered(); before(a, s.from) { // the other way, from the end of what was pressed
		s.from, s.to = s.to, to.from
	} else {
		s.to = to.to
	}
	v.choose(s)
	return nil
}

func (v *View) onPress(press tea.MouseClickMsg, at image.Point) tea.Cmd {
	if v.focus == nil {
		v.focused = true
	}
	cmd := v.Capture()
	now := time.Now()
	if p := &v.pointer; at == p.at && now.Sub(p.last) < clicking {
		p.clicks = p.clicks%3 + 1
	} else {
		p.clicks = 1
	}
	v.pointer.at, v.pointer.last = at, now
	v.pointer.sends, v.pointer.picks = false, false
	if press.Mod.Contains(tea.ModCtrl) {
		if link := v.linkAt(at); link != "" {
			return tea.Batch(cmd, v.send(LinkMsg{ID: v.id, URL: link}))
		}
	}
	if v.pointer.sends = v.tracks(press.Mouse()); v.pointer.sends {
		v.ClearSelection()
		v.run.pointer(press, at, 0)
		return cmd
	}
	v.ClearSelection()
	v.pointer.picks = true
	v.pointer.from = v.around(v.cellAt(at), v.pointer.clicks)
	if v.pointer.clicks > 1 {
		v.choose(v.pointer.from)
	}
	return cmd
}

// onMouse handles the other buttons, and where the pointer goes.
func (v *View) onMouse(e on.Event) tea.Cmd {
	if e.Msg == nil || v.run == nil || v.pointer.sends {
		return nil
	}
	m := e.Msg.Mouse()
	if _, ok := e.Msg.(tea.MouseWheelMsg); ok || m.Button == tea.MouseLeft || !v.tracks(m) {
		return nil
	}
	v.run.pointer(e.Msg, image.Pt(e.X, e.Y+v.drawn.shift), 0)
	return nil
}

// onWheel handles the wheel. rows is how far that goes.
func (v *View) onWheel(e on.Event, dy, rows int) tea.Cmd {
	wheel, ok := e.Msg.(tea.MouseWheelMsg)
	if !ok || v.run == nil {
		return on.Pass
	}
	st := &v.frame.state
	if v.tracks(wheel.Mouse()) || v.Running() && st.Alt && st.Modes.Wheel && dy != 0 {
		v.run.pointer(wheel, image.Pt(e.X, e.Y+v.drawn.shift), rows)
		return nil
	}
	if dy == 0 || dy < 0 && st.Offset >= st.History || dy > 0 && st.Offset == 0 {
		return on.Pass
	}
	v.Scroll(-dy * rows)
	return nil
}

// cellAt returns a cell in sight as one of the history.
func (v *View) cellAt(at image.Point) image.Point {
	f := v.frame
	at.X, at.Y = max(min(at.X, f.w-1), 0), max(min(at.Y, f.h-1), 0)
	at.Y += f.state.History - f.state.Offset
	return at
}

func before(a, b image.Point) bool { return a.Y < b.Y || a.Y == b.Y && a.X < b.X }

// around returns what a number of clicks at a cell selects: the cell, the word or the row.
func (v *View) around(at image.Point, clicks int) selection {
	s := selection{from: at, to: at}
	row := v.frame.row(at.Y - v.frame.state.History + v.frame.state.Offset)
	switch {
	case clicks == 2 && at.X < len(row):
		kind := kindOf(&row[at.X])
		for s.from.X > 0 && kindOf(&row[s.from.X-1]) == kind {
			s.from.X--
		}
		for s.to.X+1 < len(row) && kindOf(&row[s.to.X+1]) == kind {
			s.to.X++
		}
	case clicks == 3:
		s.from.X, s.to.X = 0, max(len(row)-1, 0)
	}
	return s
}

// kindOf tells words, spaces, and what's between them apart.
func kindOf(c *uv.Cell) int {
	r, _ := utf8.DecodeRuneInString(c.Content)
	switch {
	case c.Width == 0:
		return 1 // it's of a wide one, which are mostly of words
	case c.Content == "" || unicode.IsSpace(r):
		return 0
	case unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || strings.ContainsRune("-_./~:@%+#=?&", r):
		return 1 // paths and links are one
	}
	return 2
}

// choose selects s.
func (v *View) choose(s selection) {
	v.selections++
	v.selected, v.selection = s, v.selections
	v.run.watch(s, v.selection)
}

// hasSelection reports whether there's something selected.
func (v *View) hasSelection() bool { return v.selection != 0 }

// ClearSelection ends the selection.
func (v *View) ClearSelection() *View {
	if v.selection != 0 {
		v.selection = 0
		if v.run != nil {
			v.run.watch(selection{}, 0)
		}
	}
	return v
}

// Copy copies what's selected.
func (v *View) Copy() tea.Cmd {
	if v.selection == 0 || v.run == nil {
		return nil
	}
	run, id, s := v.run, v.id, v.selected
	return func() tea.Msg { return copyMsg{id, run.text(s)} }
}

// linkAt returns the link at a cell in sight, or "".
func (v *View) linkAt(at image.Point) string {
	c := v.frame.CellAt(at.X, at.Y)
	if c == nil {
		return ""
	}
	link := c.Link.URL
	if link == "" {
		s := v.around(v.cellAt(at), 2)
		link = strings.TrimRight(v.frame.text(at.Y, s.from.X, s.to.X), ".:?")
		if i := strings.Index(link, "http"); i > 0 {
			link = link[i:]
		}
	}
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	switch u.Scheme {
	case "http", "https", "mailto":
		return link
	}
	return ""
}
