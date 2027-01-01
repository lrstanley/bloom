// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal_test

import (
	"fmt"
	"image"
	"io"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/media/terminal/ghostty"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// sequence returns the commands of a [tea.Sequence], whose type isn't exported.
func sequence(msg tea.Msg) []tea.Cmd {
	v := reflect.ValueOf(msg)
	out := make([]tea.Cmd, v.Len())
	for i := range out {
		out[i], _ = reflect.TypeAssert[tea.Cmd](v.Index(i))
	}
	return out
}

func TestShows(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write("hello\r\n\x1b[31mred")
	p.shows("hello", "red")
	if got := p.session().resized(); len(got) != 1 || got[0] != image.Pt(40, 10) {
		t.Errorf("the program had the sizes %v", got)
	}
	if c := p.view.Cursor; c == nil || c.X != 3 || c.Y != 1 {
		t.Errorf("the cursor is at %+v", c)
	}
	p.write("\x1b[?25l")
	if p.view.Cursor != nil {
		t.Error("the cursor still shows after the program hid it")
	}
}

func TestSize(t *testing.T) {
	t.Parallel()
	p := plain(t)
	last := func() image.Point {
		s := p.session()
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.sizes[len(s.sizes)-1]
	}
	for w := 41; w <= 80; w++ {
		p.w = w
		p.draw()
	}
	p.until("the last size", func() bool { return last() == image.Pt(80, 10) })
	if n := len(p.session().resized()); n > 10 {
		t.Errorf("the program was told %d sizes while the view was resized", n)
	}
	p.v.Size(20, 5)
	p.until("the size that was set", func() bool { return last() == image.Pt(20, 5) })
	p.w, p.h = 0, 0
	p.draw()
}

// Some programs wait for the size to stay the same before they draw, such as btop for 100 ms. They
// have to get to it while the user still drags a border.
func TestSizeOfSlowProgram(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write("\x1b[?1049h")
	s, stop := p.session(), make(chan struct{})
	defer close(stop)
	var draws atomic.Int32
	go func() {
		for known, drawn := 1, 1; ; {
			select {
			case <-stop:
				return
			case <-time.After(70 * time.Millisecond):
			}
			if n := len(s.resized()); n != known {
				known = n
				continue
			}
			if drawn != known {
				drawn = known
				_, _ = io.WriteString(s.out, "\x1b[Hdrawn")
				draws.Add(1)
			}
		}
	}()
	p.until("it to draw while it's resized", func() bool {
		p.w = 40 + (p.w+1)%40
		p.draw()
		return draws.Load() >= 4
	})
}

func TestResizeEvery(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.v.ResizeEvery(time.Hour)
	p.w = 50
	p.draw()
	p.write("x") // the worker has seen the size by then
	if got := p.session().resized(); len(got) != 1 {
		t.Errorf("the program was told the sizes %v", got)
	}
	p.v.ResizeEvery(time.Millisecond)
	p.w = 60
	p.draw()
	p.until("the last size", func() bool {
		got := p.session().resized()
		return got[len(got)-1] == image.Pt(60, 10)
	})
}

func TestTyping(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.press("l", "s", "enter", "ctrl+c", "tab", "esc", "up")
	p.typed("ls\r\x03\t\x1b\x1b[A")

	p.take(tea.PasteMsg{Content: "one\ntwo\x1b[201~\x03"})
	p.typed("one\rtwo[201~")
	p.write("\x1b[?2004h")
	p.take(tea.PasteMsg{Content: "one\r\ntwo"})
	p.typed("\x1b[200~one\rtwo\x1b[201~")
	p.v.Send("raw\x1b")
	p.typed("raw\x1b")
}

// Keys, clicks and what's pasted have to arrive as they came.
func TestOrder(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write("\x1b[?1000h\x1b[?1006h")
	var want strings.Builder
	for range 50 {
		p.press("a")
		p.take(tea.PasteMsg{Content: "b"})
		p.click(0, 0)
		want.WriteString("ab\x1b[<0;1;1M\x1b[<0;1;1m")
	}
	p.typed(want.String())
}

func TestRelease(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.press("ctrl+\\")
	if m := last[terminal.CaptureMsg](p); m.Captured || p.v.Captured() {
		t.Error("the program still has the keyboard")
	}
	p.shows("enter to type")
	if p.view.Cursor != nil {
		t.Error("the cursor still shows")
	}
	p.press("x", "q")
	p.typed("")
	p.press("i", "x")
	p.typed("x")
	p.hides("enter to type")
	p.press("ctrl+\\", "ctrl+\\", "y") // the second one is for the program
	p.typed("\x1cy")

	// A click gives it back, and so does the focus.
	p.press("ctrl+\\")
	p.click(3, 3)
	if !p.v.Captured() {
		t.Error("the program doesn't have the keyboard after a click")
	}
	p.press("ctrl+\\")
	p.focus.Clear()
	p.draw()
	p.focus.Set(p.v.ID())
	p.draw()
	if !p.v.Captured() {
		t.Error("the program doesn't have the keyboard after the view was focused")
	}
	p.v.CaptureOnFocus(false)
	p.focus.Clear()
	p.draw()
	p.focus.Set(p.v.ID())
	p.draw()
	if p.v.Captured() {
		t.Error("the program has the keyboard, which takes a click")
	}

	p = newPage(t, screens()["nocolor"], 40, 10, nil)
	p.focus.Clear()
	p.v.CaptureOnFocus(false)
	p.start()
	p.focus.Set(p.v.ID())
	p.draw()
	if p.v.Captured() {
		t.Error("a program that started before the view was focused has the keyboard")
	}
}

func count(from, to int) string {
	var b strings.Builder
	for i := from; i <= to; i++ {
		b.WriteString("\r\nline " + strings.Repeat("i", i%3) + " " + string(rune('0'+i/10%10)) + string(rune('0'+i%10)))
	}
	return b.String()
}

func TestScroll(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write("first" + count(1, 50))
	p.shows("50")
	p.press("shift+pgup")
	p.hides("50")
	p.shows("↑ 9", " 41")
	p.press("shift+home")
	p.shows("first")
	p.write(count(51, 60)) // it stays where it is
	p.shows("first")
	p.press("a")
	p.shows("60")
	p.typed("a")

	wheel := tea.MouseWheelMsg{X: 1, Y: 1, Button: tea.MouseWheelUp}
	p.mouse(wheel)
	p.shows("↑ 3")
	wheel.Button = tea.MouseWheelDown
	p.mouse(wheel)
	p.hides("↑")

	// Without the keyboard, there are shorter keys.
	p.press("ctrl+\\", "k", "k")
	p.shows("↑ 2")
	p.press("g")
	p.shows("first")
	p.press("G")
	p.hides("↑")
}

func TestWheelOnOtherScreen(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write("first" + count(1, 50) + "\x1b[?1049h\x1b[Hfull")
	p.mouse(tea.MouseWheelMsg{X: 1, Y: 1, Button: tea.MouseWheelDown})
	p.typed(strings.Repeat("\x1b[B", 3))
	p.press("shift+pgup") // which is the program's there
	p.typed("\x1b[5;2~")
	p.write("\x1b[?1007l")
	p.mouse(tea.MouseWheelMsg{X: 1, Y: 1, Button: tea.MouseWheelDown})
	p.typed("")
}

func TestMouse(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write("\x1b[?1002h\x1b[?1006h")
	p.drag(2, 3, 5, 4)
	p.typed("\x1b[<0;3;4M\x1b[<32;6;5M\x1b[<0;6;5m")
	p.drag(2, 3, 99, 99) // it goes on outside
	p.typed("\x1b[<0;3;4M\x1b[<32;40;10M\x1b[<0;40;10m")
	p.mouse(tea.MouseClickMsg(left(2, 3)), tea.MouseMotionMsg(left(5, 4)))
	if _, ok := p.ui.CancelDrag(); !ok {
		t.Error("there was no drag to cancel")
	}
	p.mouse(tea.MouseMotionMsg(left(7, 7)), tea.MouseReleaseMsg(left(7, 7)))
	p.typed("\x1b[<0;3;4M\x1b[<32;6;5M\x1b[<0;6;5m") // the button comes up where it was
	right := tea.Mouse{X: 1, Y: 1, Button: tea.MouseRight, Mod: tea.ModCtrl}
	p.mouse(tea.MouseClickMsg(right), tea.MouseReleaseMsg(right))
	p.typed("\x1b[<18;2;2M\x1b[<18;2;2m")
	p.mouse(tea.MouseWheelMsg{X: 1, Y: 1, Button: tea.MouseWheelUp})
	p.typed("\x1b[<64;2;2M")
	p.mouse(tea.MouseMotionMsg{X: 7, Y: 7})
	p.typed("")
	if p.view.MouseMode != tea.MouseModeCellMotion {
		t.Errorf("the mouse mode is %v", p.view.MouseMode)
	}
	p.write("\x1b[?1003h")
	p.mouse(tea.MouseMotionMsg{X: 8, Y: 7})
	p.typed("\x1b[<35;9;8M")
	if p.view.MouseMode != tea.MouseModeAllMotion {
		t.Errorf("the mouse mode is %v", p.view.MouseMode)
	}
}

func TestSelect(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write("first" + count(1, 20) + "\r\nsee https://example.com/a. ok")
	p.drag(0, 7, 3, 8)
	p.until("the copy", func() bool { return len(p.clip) > 0 })
	if want := "line i 19\nline"; p.clip[0] != want {
		t.Errorf("%q was copied, want %q", p.clip[0], want)
	}
	// It's gone with the next key, and with its text.
	p.press("x")
	p.typed("x")
	p.v.CopyOnSelect(false)
	p.drag(5, 0, 0, 0)
	p.press("ctrl+shift+c")
	p.until("the copy", func() bool { return len(p.clip) > 1 })
	if want := "line i"; p.clip[1] != want && p.clip[1] != "line" {
		t.Errorf("%q was copied, want %q", p.clip[1], want)
	}
	p.write("\x1b[2J\x1b[Hother")
	p.press("ctrl+\\", "y")
	if len(p.clip) > 2 {
		t.Errorf("%q was copied after the text was gone", p.clip[2])
	}
	p.press("i")

	p.write("\x1b[2J\x1b[Hsee https://example.com/a. ok")
	p.v.CopyOnSelect(true)
	p.click(10, 0)
	p.click(10, 0)
	p.until("the copy", func() bool { return len(p.clip) > 2 })
	if want := "https://example.com/a."; p.clip[2] != want {
		t.Errorf("%q was copied with a double click, want %q", p.clip[2], want)
	}
	p.click(10, 0)
	p.until("the copy", func() bool { return len(p.clip) > 3 })
	if want := "see https://example.com/a. ok"; p.clip[3] != want {
		t.Errorf("%q was copied with a triple click, want %q", p.clip[3], want)
	}
	press := left(10, 0)
	press.Mod = tea.ModCtrl
	p.mouse(tea.MouseClickMsg(press), tea.MouseReleaseMsg(press))
	if m := last[terminal.LinkMsg](p); m.URL != "https://example.com/a" {
		t.Errorf("the link is %q", m.URL)
	}

	// With shift, it's not the program's.
	p.write("\x1b[?1000h")
	from, to := left(0, 0), left(2, 0)
	from.Mod, to.Mod = tea.ModShift, tea.ModShift
	p.mouse(tea.MouseClickMsg(from), tea.MouseMotionMsg(to), tea.MouseReleaseMsg(to))
	p.until("the copy", func() bool { return len(p.clip) > 4 })
	if want := "see"; p.clip[4] != want {
		t.Errorf("%q was copied, want %q", p.clip[4], want)
	}
}

func TestEvents(t *testing.T) {
	t.Parallel()
	p := plain(t)
	say := func(s string) { _, _ = io.WriteString(p.session().out, s) }
	say("\x1b]2;vim\x1b\\")
	if m := last[terminal.TitleMsg](p); m.Title != "vim" || m.ID != p.v.ID() {
		t.Errorf("got %+v", m)
	}
	say("\x1b]9;4;1;30\x1b\\")
	if m := last[terminal.ProgressMsg](p); m.Progress != (terminal.Progress{State: terminal.ProgressNormal, Percent: 30}) {
		t.Errorf("got %+v", m)
	}
	say("\x1b]7;file:///tmp\x1b\\")
	if m := last[terminal.DirMsg](p); m.Dir != "file:///tmp" {
		t.Errorf("got %+v", m)
	}
	say("\x1b]777;notify;a;b\x1b\\")
	if m := last[terminal.NotifyMsg](p); m.Title != "a" || m.Body != "b" {
		t.Errorf("got %+v", m)
	}
	say("\a")
	last[terminal.BellMsg](p)
	if p.v.Rang() {
		t.Error("the bell is said to have rung while the view had no focus")
	}
	p.focus.Clear()
	p.draw()
	say("\a")
	last[terminal.BellMsg](p)
	if !p.v.Rang() {
		t.Error("the bell isn't said to have rung")
	}
	// The program copies for the user only while they're in it.
	say("\x1b]52;c;aGk=\x1b\\")
	if m := last[terminal.ClipboardMsg](p); m.Text != "hi" || len(p.clip) > 0 {
		t.Errorf("got %+v, and %q was copied", m, p.clip)
	}
	p.focus.Set(p.v.ID())
	p.draw()
	if p.v.Rang() {
		t.Error("the bell is still said to have rung")
	}
	say("\x1b]52;c;aGk=\x1b\\")
	p.until("the copy", func() bool { return slices.Equal(p.clip, []string{"hi"}) })
}

func TestFocusEvents(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write("\x1b[?1004h")
	p.typed("")
	p.focus.Clear()
	p.draw()
	p.typed("\x1b[O")
	p.focus.Set(p.v.ID())
	p.draw()
	p.typed("\x1b[I")
	p.take(tea.BlurMsg{})
	p.draw()
	p.typed("\x1b[O")
	p.take(tea.FocusMsg{})
	p.draw()
	p.typed("\x1b[I")
}

func TestExit(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write(count(1, 30))
	p.session().end(terminal.Exit{Code: 3})
	if m := last[terminal.ExitMsg](p); m.Code != 3 {
		t.Errorf("got %+v", m)
	}
	p.draw()
	p.shows("exit code 3", "enter restart", " 30")
	if e, ok := p.v.Exit(); !ok || e.Code != 3 || p.v.Running() || p.v.Captured() {
		t.Errorf("it ended with %+v", e)
	}
	p.press("g")
	p.shows("line i 01")
	p.press("enter")
	p.until("the restart", func() bool { return p.fake.count() == 2 })
	p.hides("restart")
	p.write("again")
	p.shows("again")
	p.press("x")
	p.typed("x")
	// The button does the same.
	p.session().end(terminal.Exit{})
	p.shows("done")
	p.click(37, 9)
	p.until("the restart", func() bool { return p.fake.count() == 3 })
}

func TestFails(t *testing.T) {
	t.Parallel()
	p := newPage(t, screens()["nocolor"], 40, 10, terminal.ProgramFunc(func(int, int) (terminal.Session, error) { return nil, errNot }))
	p.start()
	p.shows("no such program")
	p.press("g", "y", "x")
	p.v.Paste("x")

	p = newPage(t, screens()["nocolor"], 90, 10, terminal.Exec("not-a-program"))
	p.start()
	p.shows("not found")

	// The emulator is there by then, and has to go.
	closed := make(chan struct{})
	program := terminal.ProgramFunc(func(int, int) (terminal.Session, error) { return nil, errNot })
	p = newPage(t, screens()["nocolor"], 40, 10, program)
	p.v = terminal.New(func(c terminal.Config) (terminal.Emulator, error) {
		em, err := ghostty.New(c)
		return &closing{em, closed}, err
	}, program)
	p.start()
	p.shows("no such program")
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Error("the emulator wasn't closed")
	}
}

type closing struct {
	terminal.Emulator

	closed chan struct{}
}

func (c *closing) Close() error { close(c.closed); return nil }

// A program can't have the terminal that the user has do anything but draw.
func TestControlCharacters(t *testing.T) {
	t.Parallel()
	p := plain(t)
	for _, s := range []string{
		"a\x7fb", "\u009b31mc", "d\u0085\u0090", "\x9b31me", "\x1b]8;id=\u009d52;http://x\u009c\u009b31mz\x1b\\link\x1b]8;;\x1b\\",
		"\x1b]2;t\u009b31m\u009d52;c;aGk=\u009c\x1b\\f",
	} {
		p.write("\x1b[2J\x1b[H" + s)
		if i := strings.IndexFunc(ansi.Strip(strings.ReplaceAll(p.view.Content, "\n", "")), unicode.IsControl); i >= 0 {
			t.Errorf("for %q, %q is drawn", s, p.view.Content)
		}
		for _, r := range p.view.Content {
			if r >= 0x7f && r < 0xa0 {
				t.Errorf("for %q, %q is drawn", s, p.view.Content)
				break
			}
		}
	}
}

// Rows that the program's screen doesn't have anymore are gone, and so is the program itself.
func TestFewerRows(t *testing.T) {
	t.Parallel()
	p := newPage(t, screens()["nocolor"], 40, 10, nil)
	p.v.Size(40, 8)
	p.start()
	p.write("\x1b]133;A\x1b\\$ \x1b]133;C\x1b\\\r\nr2\r\nr3\r\nr4\r\nr5\r\nr6\r\nr7\r\nr8")
	p.v.Size(40, 3)
	p.until("the new size", func() bool { return p.rows()[0] == "r6" })
	if rows := p.rows(); rows[2] != "r8" || rows[3] != "" || rows[7] != "" {
		t.Errorf("there are still others: %q", rows)
	}
	p.press("ctrl+\\")
	p.v.Close()
	p.press("[", "]", "k", "g")
}

// broken is an emulator that fails at what it's given.
type broken struct{ terminal.Emulator }

func (broken) Write([]byte) (int, error) { panic("oh no") }

// A terminal that fails must not take the rest of the program with it.
func TestPanic(t *testing.T) {
	t.Parallel()
	p := newPage(t, screens()["nocolor"], 60, 10, nil)
	f := p.fake
	p.v = terminal.New(func(c terminal.Config) (terminal.Emulator, error) {
		em, err := engine(c)
		return broken{em}, err
	}, f).FocusFrom(&p.focus)
	p.focus.Set(p.v.ID())
	p.start()
	_, _ = io.WriteString(p.session().out, "x")
	p.shows("the emulator failed: oh no")
	p.until("the program to end", func() bool {
		s := p.session()
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.gone
	})
	p.press("y", "g")
	p.v.Close()
}

// A program that never reads, or that writes without end, must not hold anything up.
func TestStuck(t *testing.T) {
	t.Parallel()
	stuck := make(chan struct{})
	defer close(stuck)
	p := newPage(t, screens()["nocolor"], 40, 10, terminal.ProgramFunc(func(int, int) (terminal.Session, error) {
		return stuckSession{stuck}, nil
	}))
	p.start()
	p.shows("y")
	start := time.Now()
	for range 1000 {
		p.v.Send(strings.Repeat("x", 1000))
		p.v.Scroll(1)
		p.draw()
	}
	p.w = 50
	p.draw()
	p.v.Close()
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("it took %v", d)
	}
}

type stuckSession struct{ stuck chan struct{} }

func (stuckSession) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = "y\r\n"[i%3]
	}
	return len(p), nil
}
func (s stuckSession) Write([]byte) (int, error) { <-s.stuck; return 0, io.EOF }
func (stuckSession) Resize(int, int) error       { return nil }
func (s stuckSession) Wait() terminal.Exit       { <-s.stuck; return terminal.Exit{} }
func (stuckSession) Close() error                { return nil }

// An emulator that never returns only takes its own terminal down, and the program in it ends
// with the view.
func TestHungEmulator(t *testing.T) {
	t.Parallel()
	stuck := make(chan struct{})
	p := newPage(t, screens()["nocolor"], 40, 10, nil)
	p.v = terminal.New(func(c terminal.Config) (terminal.Emulator, error) {
		em, err := ghostty.New(c)
		return &hung{em, stuck}, err
	}, p.fake).FocusFrom(&p.focus)
	p.focus.Set(p.v.ID())
	p.start()
	_, _ = io.WriteString(p.session().out, "x")
	start := time.Now()
	for range 100 {
		p.v.Send("y")
		p.v.Scroll(1)
		p.press("z", "ctrl+\\", "k", "y", "i")
		p.drag(1, 1, 5, 5)
		p.draw()
	}
	p.v.Close()
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("it took %v", d)
	}
	p.until("the program to end", p.session().closed)
	close(stuck)
}

type hung struct {
	terminal.Emulator

	stuck chan struct{}
}

func (h *hung) Write(p []byte) (int, error) { <-h.stuck; return len(p), nil }

func TestHold(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write("whole")
	_, _ = io.WriteString(p.session().out, "\x1b[?2026h\x1b[2J\x1b[Hhalf")
	for range 10 {
		time.Sleep(2 * time.Millisecond)
		p.draw()
		if !p.has("whole") {
			t.Fatalf("it shows a frame that isn't finished:\n%s", strings.Join(p.rows(), "\n"))
		}
	}
	_, _ = io.WriteString(p.session().out, " a frame\x1b[?2026l")
	p.shows("half a frame")
	// A program that never gets to the end doesn't hold it forever.
	_, _ = io.WriteString(p.session().out, "\x1b[?2026h\x1b[2J\x1b[Hlost")
	p.shows("lost")
}

// A program that asks for one of the 16 basic colors is told the theme's, as it's drawn.
func TestPalette(t *testing.T) {
	t.Parallel()
	p := newPage(t, screens()["truecolor"], 40, 10, nil)
	p.start()
	told := func(theme string) {
		t.Helper()
		r, g, b, _ := screens()[theme].theme.ToneText(style.Danger).GetForeground().RGBA()
		p.write("\x1b]4;1;?\x1b\\")
		p.typed(fmt.Sprintf("\x1b]4;1;rgb:%04x/%04x/%04x\x1b\\", r, g, b))
	}
	told("truecolor")
	p.write("\x1b[?2031h")
	p.ui.SetTheme(screens()["light"].theme)
	p.draw()
	p.typed("\x1b[?997;2n")
	told("light")
}
