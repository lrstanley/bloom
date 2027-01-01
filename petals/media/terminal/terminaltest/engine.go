// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package terminaltest tests what package [bloomfx.dev/petals/media/terminal] can be given: an
// emulator of one's own.
package terminaltest

import (
	"fmt"
	"image"
	"image/color"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"bloomfx.dev/petals/media/terminal"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Engine tests that engine does all that a [terminal.View] needs of it.
//
//	func TestEngine(t *testing.T) { terminaltest.Engine(t, myemulator.New) }
func Engine(t *testing.T, engine terminal.Engine) {
	t.Helper()
	for name, test := range map[string]func(*testing.T, *tester){
		"draw": drawing, "colors": colors, "wide": wide, "links": links, "history": history, "alternate": alternate,
		"text": text, "resize": resize, "keys": keys, "replies": replies, "default colors": defaults, "palette": palette, "modes": modes,
		"cursor": cursor, "title": titles, "events": events, "prompts": prompts, "hold": hold, "reset": reset, "garbage": garbage,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, open(t, engine, 20, 5))
		})
	}
}

// tester is an emulator, and what came from it.
type tester struct {
	terminal.Emulator

	cols, rows int
	events     []terminal.Event
	mu         sync.Mutex
	replies    strings.Builder
}

func open(t *testing.T, engine terminal.Engine, cols, rows int) *tester {
	t.Helper()
	e := &tester{cols: cols, rows: rows}
	em, err := engine(terminal.Config{
		Cols: cols, Rows: rows, History: 100, Cell: image.Pt(10, 20),
		Reply: func(p []byte) {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.replies.Write(p)
		},
		Event: func(ev terminal.Event) { e.events = append(e.events, ev) },
	})
	if err != nil {
		t.Fatal(err)
	}
	e.Emulator = em
	if c, ok := em.(interface{ Close() error }); ok {
		t.Cleanup(func() {
			if closeErr := c.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		})
	}
	return e
}

func (e *tester) write(s string) {
	if _, err := e.Write([]byte(s)); err != nil {
		panic(err)
	}
}

// screen draws the emulator.
func (e *tester) screen() *uv.Buffer {
	b := uv.NewScreenBuffer(e.cols, e.rows)
	e.Draw(b, b.Bounds())
	return b.Buffer
}

// lines returns the text that's in sight, without the spaces at the end of each row and the
// empty rows at the end.
func (e *tester) lines() []string {
	var out []string
	b := e.screen()
	for y := range e.rows {
		var s strings.Builder
		for x := range e.cols {
			s.WriteString(b.CellAt(x, y).Content)
		}
		out = append(out, strings.TrimRight(s.String(), " "))
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

func (e *tester) shows(t *testing.T, want ...string) {
	t.Helper()
	if got := e.lines(); !slices.Equal(got, want) {
		t.Errorf("it shows %q, want %q", got, want)
	}
}

// reply returns what was sent to the program since the last time. An emulator can send it a bit
// later.
func (e *tester) reply() string {
	got := ""
	for i := 0; i < 30 || got == "" && i < 50; i++ {
		e.mu.Lock()
		got += e.replies.String()
		e.replies.Reset()
		e.mu.Unlock()
		if got != "" {
			i = max(i, 25) // the rest is quick
		}
		time.Sleep(time.Millisecond)
	}
	return got
}

// replied fails the test unless the program was sent want.
func (e *tester) replied(t *testing.T, want string) {
	t.Helper()
	if got := e.reply(); got != want {
		t.Errorf("the program got %q, want %q", got, want)
	}
}

func drawing(t *testing.T, e *tester) {
	e.write("one\r\n\x1b[1;4;31mtwo\x1b[0m\x1b[4;3Hx")
	e.shows(t, "one", "two", "", "  x")
	c := e.screen().CellAt(0, 1)
	if want := (uv.Style{Fg: ansi.Red, Attrs: uv.AttrBold, Underline: uv.UnderlineSingle}); !c.Style.Equal(&want) {
		t.Errorf("a cell is in %+v, want %+v", c.Style, want)
	}
	c = e.screen().CellAt(10, 2)
	if c.Content != " " || c.Width != 1 || !c.Style.IsZero() {
		t.Errorf("an empty cell is %+v", c)
	}
}

func colors(t *testing.T, e *tester) {
	e.write("\x1b[31ma\x1b[91mb\x1b[38;5;200mc\x1b[38;2;1;2;3md\x1b[0;45me\x1b[7mf\x1b[0;4:3;58;5;1mg")
	b := e.screen()
	for x, want := range []uv.Style{
		{Fg: ansi.Red},
		{Fg: ansi.BrightRed},
		{Fg: ansi.IndexedColor(200)},
		{Fg: color.RGBA{1, 2, 3, 255}},
		{Bg: ansi.Magenta},
		{Bg: ansi.Magenta, Attrs: uv.AttrReverse},
		{Underline: uv.UnderlineCurly, UnderlineColor: ansi.Red},
	} {
		got := b.CellAt(x, 0).Style
		if !got.Equal(&want) {
			t.Errorf("cell %d is in %+v, want %+v", x, got, want)
		}
		// The 16 basic colors are those of the user's terminal, so which one it is has to be known.
		for _, c := range [][2]color.Color{{got.Fg, want.Fg}, {got.Bg, want.Bg}} {
			if _, ok := c[1].(ansi.BasicColor); ok && c[0] != c[1] {
				t.Errorf("cell %d has a color of %T %v, want %T %v", x, c[0], c[0], c[1], c[1])
			}
		}
	}
}

func wide(t *testing.T, e *tester) {
	e.write("a世b\r\n👩‍👩‍👧x\r\ne\u0301y")
	b := e.screen()
	for i, want := range []struct {
		x, y, width int
		content     string
	}{{0, 0, 1, "a"}, {1, 0, 2, "世"}, {3, 0, 1, "b"}, {0, 2, 1, "e\u0301"}, {1, 2, 1, "y"}} {
		if c := b.CellAt(want.x, want.y); c.Content != want.content || c.Width != want.width {
			t.Errorf("%d: the cell is %q, %d wide, want %q, %d wide", i, c.Content, c.Width, want.content, want.width)
		}
	}
	if c := b.CellAt(2, 0); c.Width != 0 {
		t.Errorf("the cell after a wide one is %q, %d wide", c.Content, c.Width)
	}
}

func links(t *testing.T, e *tester) {
	e.write("\x1b]8;;https://example.com\x1b\\a\x1b]8;;\x1b\\b")
	b := e.screen()
	if got := b.CellAt(0, 0).Link.URL; got != "https://example.com" {
		t.Errorf("the link is %q", got)
	}
	if got := b.CellAt(1, 0).Link.URL; got != "" {
		t.Errorf("after the link is %q", got)
	}
}

func count(e *tester, from, to int) {
	for i := from; i <= to; i++ {
		e.write("\r\n" + strconv.Itoa(i))
	}
}

func history(t *testing.T, e *tester) {
	e.write("0")
	count(e, 1, 9)
	e.shows(t, "5", "6", "7", "8", "9")
	if s := e.State(); s.History != 5 || s.Offset != 0 {
		t.Fatalf("the history has %d rows, scrolled by %d", s.History, s.Offset)
	}
	e.Scroll(3)
	e.shows(t, "2", "3", "4", "5", "6")
	if s := e.State(); s.Offset != 3 || !s.Cursor.Hidden {
		t.Errorf("it's scrolled by %d, and the cursor is at %v", s.Offset, s.Cursor)
	}
	// It stays on the same text.
	count(e, 10, 11)
	e.shows(t, "2", "3", "4", "5", "6")
	if s := e.State(); s.Offset != 5 || s.History != 7 {
		t.Errorf("it's scrolled by %d of %d", s.Offset, s.History)
	}
	e.Scroll(1)
	if s := e.State(); !s.Cursor.Hidden {
		t.Errorf("the cursor is at %v, hidden: %v", s.Cursor.Point, s.Cursor.Hidden)
	}
	e.Scroll(0)
	e.shows(t, "7", "8", "9", "10", "11")
	count(e, 12, 200)
	if s := e.State(); s.History < 100 || s.History > 196 {
		t.Errorf("the history has %d rows, want about 100", s.History)
	}
}

func alternate(t *testing.T, e *tester) {
	e.write("0")
	count(e, 1, 9)
	e.write("\x1b[?1049h\x1b[Hfull")
	e.shows(t, "full")
	if s := e.State(); !s.Alt || s.History != 0 || s.Offset != 0 {
		t.Errorf("the other screen: %v, history %d, offset %d", s.Alt, s.History, s.Offset)
	}
	e.write("\x1b[?1049l")
	e.shows(t, "5", "6", "7", "8", "9")
	if s := e.State(); s.Alt || s.History != 5 {
		t.Errorf("back on the first screen: %v, history %d", s.Alt, s.History)
	}
}

func text(t *testing.T, e *tester) {
	e.write("first\r\nsecond line\r\n" + strings.Repeat("x", 25) + "\r\nlast\r\n1\r\n2") // which takes two rows
	for _, tt := range []struct {
		from, to image.Point
		block    bool
		want     string
	}{
		{image.Pt(0, 0), image.Pt(4, 0), false, "first"},
		{image.Pt(1, 0), image.Pt(2, 1), false, "irst\nsec"},
		{image.Pt(0, 0), image.Pt(19, 1), false, "first\nsecond line"},
		{image.Pt(18, 2), image.Pt(19, 3), false, strings.Repeat("x", 7)},
		{image.Pt(0, 4), image.Pt(19, 4), false, "last"},
		{image.Pt(1, 0), image.Pt(3, 1), true, "irs\neco"},
	} {
		if got := e.Text(tt.from, tt.to, tt.block); got != tt.want {
			t.Errorf("the text from %v to %v is %q, want %q", tt.from, tt.to, got, tt.want)
		}
	}
	_ = e.Text(image.Pt(0, 90), image.Pt(3, 95), false) // there's nothing, which is fine
}

func resize(t *testing.T, e *tester) {
	e.write(strings.Repeat("x", 25))
	e.Resize(30, 8)
	e.cols, e.rows = 30, 8
	e.shows(t, strings.Repeat("x", 25)) // it's one line
	e.Resize(1, 1)
	e.Resize(30, 8)
	e.write("\x1b[8;30Hy")
	if c := e.screen().CellAt(29, 7); c.Content != "y" {
		t.Errorf("the last cell is %q", c.Content)
	}
}

func keys(t *testing.T, e *tester) {
	press := func(code rune, mod tea.KeyMod, text string) tea.KeyMsg {
		return tea.KeyPressMsg{Code: code, Mod: mod, Text: text}
	}
	for _, tt := range []struct {
		k    tea.KeyMsg
		want string
	}{
		{press('a', 0, "a"), "a"},
		{press('a', tea.ModShift, "A"), "A"},
		{press('é', 0, "é"), "é"},
		{press('!', 0, "!"), "!"},
		{press('世', 0, "世"), "世"},
		{press(' ', 0, " "), " "},
		{press('c', tea.ModCtrl, ""), "\x03"},
		{press('\\', tea.ModCtrl, ""), "\x1c"},
		{press(' ', tea.ModCtrl, ""), "\x00"},
		{press('b', tea.ModAlt, ""), "\x1bb"},
		{press(tea.KeyEnter, 0, ""), "\r"},
		{press(tea.KeyTab, 0, ""), "\t"},
		{press(tea.KeyTab, tea.ModShift, ""), "\x1b[Z"},
		{press(tea.KeyBackspace, 0, ""), "\x7f"},
		{press(tea.KeyEscape, 0, ""), "\x1b"},
		{press(tea.KeyUp, 0, ""), "\x1b[A"},
		{press(tea.KeyUp, tea.ModCtrl, ""), "\x1b[1;5A"},
		{press(tea.KeyDelete, 0, ""), "\x1b[3~"},
		{press(tea.KeyPgDown, 0, ""), "\x1b[6~"},
		{press(tea.KeyF1, 0, ""), "\x1bOP"},
		{press(tea.KeyF5, 0, ""), "\x1b[15~"},
		{press(tea.KeyKpEnter, 0, ""), "\r"},
		{tea.KeyReleaseMsg{Code: 'a'}, ""},
	} {
		e.Key(tt.k)
		t.Run(fmt.Sprintf("%T %s", tt.k, tt.k), func(t *testing.T) { e.replied(t, tt.want) })
	}
	for code := range rune(0x20) { // none of them may end the program
		e.Key(tea.KeyPressMsg{Code: code})
	}
	for code := tea.KeyExtended; code < tea.KeyExtended+300; code++ {
		e.Key(tea.KeyPressMsg{Code: code})
	}
	e.Key(tea.KeyPressMsg{})
	e.Key(tea.KeyPressMsg{Text: "ab", Code: tea.KeyExtended})
	time.Sleep(10 * time.Millisecond)
	e.mu.Lock()
	e.replies.Reset()
	e.mu.Unlock()

	e.write("\x1b[?1h")
	e.Key(press(tea.KeyUp, 0, ""))
	e.replied(t, "\x1bOA")
	e.write("\x1b[>1u") // the keyboard protocol of kitty
	e.Key(press(tea.KeyEnter, tea.ModShift, ""))
	e.replied(t, "\x1b[13;2u")
}

func replies(t *testing.T, e *tester) {
	e.write("\x1b[6n")
	e.replied(t, "\x1b[1;1R")
	e.write("\x1b[c") // which a shell can wait for
	if got := e.reply(); !strings.HasPrefix(got, "\x1b[?") || !strings.HasSuffix(got, "c") {
		t.Errorf("the attributes are %q", got)
	}
	// A file that's shown in a shell can ask too, and an answer is as if the user had typed it.
	for _, s := range []string{
		"\x1b]2;a\rb\x1b\\\x1b[21t", "\x1b]0;rm x\x1b\\\x1b[20t\x1b[21t", "\x1bP$q\rls\r\x1b\\", "\x1bP+q0d\x1b\\", "\x1b_Gi=1,t=\r;x\x1b\\",
		"\x1b_Gi=\r1,a=q;x\x1b\\", "\x1b]5522;type=read:id=a\rb;Lg==\x1b\\", "\x1b]21;a\r=?\x1b\\", "\x1b]99;i=a\rb:p=?;\x1b\\", "\x1b]52;\r;?\x1b\\",
	} {
		e.write(s)
		if got := e.reply(); strings.ContainsAny(got, "\r\n") || strings.Contains(got, "rm x") {
			t.Errorf("for %q, %q is typed", s, got)
		}
	}
	// A program that asks a lot, and doesn't read the answers, must not hold the emulator up.
	e.write(strings.Repeat("\x1b[6n", 10_000))
}

func defaults(t *testing.T, e *tester) {
	e.Colors(terminal.Colors{Foreground: color.RGBA{0xc0, 0xca, 0xf5, 0xff}, Background: color.RGBA{0x1a, 0x1b, 0x26, 0xff}})
	e.write("x")
	if c := e.screen().CellAt(0, 0); c.Style.Fg != nil || c.Style.Bg != nil {
		t.Errorf("a cell in the default colors is in %+v", c.Style)
	}
	if s := e.State(); s.Foreground != nil || s.Background != nil {
		t.Errorf("the program is said to have set %v and %v", s.Foreground, s.Background)
	}
	e.write("\x1b]11;?\x1b\\")
	if got := e.reply(); !strings.HasPrefix(got, "\x1b]11;rgb:1a1a/1b1b/2626") {
		t.Errorf("the program was told %q for the background", got)
	}
	e.write("\x1b]11;#102030\x1b\\")
	s := e.State()
	if s.Background == nil {
		t.Fatal("the program's background isn't known")
	}
	if r, g, b, _ := s.Background.RGBA(); r>>8 != 0x10 || g>>8 != 0x20 || b>>8 != 0x30 {
		t.Errorf("the program's background is %v", s.Background)
	}
	if c := e.screen().CellAt(0, 0); c.Style.Bg != nil {
		t.Errorf("a cell in the program's background is in %+v", c.Style)
	}
	e.write("\x1b]111\x1b\\\x1b[?5h")
	s = e.State()
	if s.Background != nil || !s.Reversed {
		t.Errorf("the background is %v again, reversed: %v", s.Background, s.Reversed)
	}
	e.write("\x1b[?5l")
	shade := func(bg uint8) {
		e.Colors(terminal.Colors{Foreground: color.Gray{0xff - bg}, Background: color.Gray{bg}})
	}
	shade(0x10)
	if e.reply() != "" {
		t.Error("the program was told of new colors, but didn't ask for it")
	}
	e.write("\x1b]11;?\x1b\\")
	if got := e.reply(); !strings.HasPrefix(got, "\x1b]11;rgb:1010/1010/1010") {
		t.Errorf("after it reset the background, and that changed, the program was told %q", got)
	}
	e.write("\x1b[?2031h")
	for _, tt := range []struct {
		bg   uint8
		want string
	}{{0x20, "\x1b[?997;1n"}, {0xf0, "\x1b[?997;2n"}, {0xe0, "\x1b[?997;2n"}, {0x10, "\x1b[?997;1n"}} {
		shade(tt.bg)
		if got := e.reply(); got != tt.want {
			t.Errorf("for a background of %#x, the program was told %q, want %q", tt.bg, got, tt.want)
		}
	}
	e.Colors(terminal.Colors{})
}

// palette checks what a program is told the 16 basic colors to be.
func palette(t *testing.T, e *tester) {
	told := func(n int, want string) {
		t.Helper()
		e.write(fmt.Sprintf("\x1b]4;%d;?\x1b\\", n))
		if got := e.reply(); !strings.HasPrefix(got, fmt.Sprintf("\x1b]4;%d;rgb:%s", n, want)) {
			t.Errorf("the program was told %q for color %d, want %s", got, n, want)
		}
	}
	c := terminal.Colors{Foreground: color.White, Background: color.Black}
	c.ANSI[1], c.ANSI[12] = color.RGBA{0xeb, 0x6f, 0x92, 0xff}, color.RGBA{0x9c, 0xcf, 0xd8, 0xff}
	e.Colors(c)
	told(1, "ebeb/6f6f/9292")
	told(12, "9c9c/cfcf/d8d8")
	e.write("\x1b[31mx")
	if got := e.screen().CellAt(0, 0).Style.Fg; got != ansi.BasicColor(1) {
		t.Errorf("a cell in color 1 is in %v", got)
	}

	// The program's own goes before it, until it's reset.
	e.write("\x1b]4;1;#102030\x1b\\")
	c.ANSI[1] = color.RGBA{0xb4, 0x63, 0x7a, 0xff}
	e.Colors(c)
	told(1, "1010/2020/3030")
	e.write("\x1b]104;1\x1b\\")
	told(1, "b4b4/6363/7a7a")

	// It's told when only these change.
	e.write("\x1b[?2031h")
	c.ANSI[1] = color.RGBA{0xff, 0, 0, 0xff}
	e.Colors(c)
	if got := e.reply(); got != ansi.LightDarkReport(true) {
		t.Errorf("for another palette, the program was told %q", got)
	}
	told(1, "ffff/0000/0000")
	e.write("\x1b[?2031l")
	e.Colors(terminal.Colors{})
}

func modes(t *testing.T, e *tester) {
	if m := e.State().Modes; m != (terminal.Modes{Wheel: true}) {
		t.Errorf("at the start, the modes are %+v", m)
	}
	for _, tt := range []struct {
		write string
		want  terminal.Modes
	}{
		{"\x1b[?1007l\x1b[?1000h", terminal.Modes{Mouse: terminal.MouseClick}},
		{"\x1b[?1002h\x1b[?1006h", terminal.Modes{Mouse: terminal.MouseDrag, Encoding: terminal.EncodingSGR}},
		{"\x1b[?1003h\x1b[?2004h\x1b[?1004h", terminal.Modes{Mouse: terminal.MouseMotion, Encoding: terminal.EncodingSGR, Paste: true, Focus: true}},
		{"\x1b[?1003l\x1b[?1002l\x1b[?1000l\x1b[?1006l\x1b[?2004l\x1b[?1004l\x1b[?1007h", terminal.Modes{Wheel: true}},
	} {
		e.write(tt.write)
		if e.State().Modes != tt.want {
			t.Errorf("after %q, the modes are %+v, want %+v", tt.write, e.State().Modes, tt.want)
		}
	}
}

func cursor(t *testing.T, e *tester) {
	e.write("ab\r\nc")
	if c := e.State().Cursor; c.Point != image.Pt(1, 1) || c.Hidden || c.Color != nil {
		t.Errorf("the cursor is %+v", c)
	}
	e.write("\x1b[5 q")
	if c := e.State().Cursor; c.Shape != tea.CursorBar || !c.Blink {
		t.Errorf("the cursor is %+v, want a bar that blinks", c)
	}
	e.write("\x1b[4 q\x1b[?25l")
	if c := e.State().Cursor; c.Shape != tea.CursorUnderline || c.Blink || !c.Hidden {
		t.Errorf("the cursor is %+v, want a hidden underline", c)
	}
}

func titles(t *testing.T, e *tester) {
	e.write("\x1b]2;hello\x07\x1b]7;file://host/tmp\x1b\\")
	if s := e.State(); s.Title != "hello" || s.Dir != "file://host/tmp" {
		t.Errorf("the title is %q, in %q", s.Title, s.Dir)
	}
	for write, want := range map[string]terminal.Progress{
		"1;40": {State: terminal.ProgressNormal, Percent: 40},
		"2;50": {State: terminal.ProgressError, Percent: 50},
		"3":    {State: terminal.ProgressBusy},
		"4;60": {State: terminal.ProgressWarning, Percent: 60},
		"0":    {},
	} {
		e.write("\x1b]9;4;" + write + "\x1b\\")
		if e.State().Progress != want {
			t.Errorf("after %q, the progress is %+v, want %+v", write, e.State().Progress, want)
		}
	}
}

func (e *tester) happened(t *testing.T, want ...terminal.Event) {
	t.Helper()
	if !reflect.DeepEqual(e.events, want) {
		t.Errorf("there were %+v, want %+v", e.events, want)
	}
	e.events = nil
}

func events(t *testing.T, e *tester) {
	e.write("\a")
	e.happened(t, terminal.Bell{})
	e.write("\x1b]9;done\x1b\\")
	e.happened(t, terminal.Notification{Body: "done"})
	e.write("\x1b]777;notify;build;failed\x1b\\")
	e.happened(t, terminal.Notification{Title: "build", Body: "failed"})
	e.write("\x1b]52;c;aGVsbG8=\x1b\\")
	e.happened(t, terminal.Clipboard{Text: "hello"})
	e.write("\x1b]52;c;?\x1b\\") // which is nobody's business, not even what it wrote itself
	e.happened(t)
	if got := e.reply(); len(got) > len("\x1b]52;c;\x1b\\") {
		t.Errorf("the program was told %q for the clipboard", got)
	}
}

func prompts(t *testing.T, e *tester) {
	e.write("\x1b]133;A\x1b\\$ \x1b]133;B\x1b\\cat x\r\n")
	e.write("\x1b]133;C\x1b\\")
	if len(e.events) != 1 {
		t.Fatalf("there were %v as a command started", e.events)
	}
	if c, ok := e.events[0].(terminal.Command); !ok || c.Done {
		t.Errorf("there was %+v as a command started", e.events[0])
	}
	e.events = nil
	e.write("oh\r\n\x1b]133;D;1\x1b\\\x1b]133;A\x1b\\$ \x1b]133;B\x1b\\")
	if len(e.events) != 1 {
		t.Fatalf("there were %v as the command ended", e.events)
	}
	if c, ok := e.events[0].(terminal.Command); !ok || !c.Done || c.Code != 1 {
		t.Errorf("there was %+v as the command ended, want one with code 1", e.events[0])
	}
	e.events = nil
	// One that's done at once is told too.
	e.write("true\r\n\x1b]133;C\x1b\\\x1b]133;D;0\x1b\\\x1b]133;A\x1b\\$ \x1b]133;B\x1b\\exit 2\r\n\x1b]133;C\x1b\\\x1b]133;D;2\x1b\\")
	var codes []int
	for _, ev := range e.events {
		if c, ok := ev.(terminal.Command); ok && c.Done {
			codes = append(codes, c.Code)
		}
	}
	if len(e.events) != 4 || !slices.Equal(codes, []int{0, 2}) {
		t.Errorf("for two quick commands, there were %+v", e.events)
	}
	p := e.State().Prompts
	if len(p) != 3 || p[0].Row != 0 || p[1].Row != 2 || p[2].Row != 3 {
		t.Errorf("the prompts are at %+v", p)
	}
}

func hold(t *testing.T, e *tester) {
	h, ok := e.Emulator.(terminal.Holder)
	if !ok {
		t.Skip("it can't hold")
	}
	e.write("before")
	e.write("\x1b[?2026h\x1b[2J\x1b[Hhalf")
	if !h.Held() {
		t.Error("it isn't held")
	}
	e.write("\x1b[?2026l")
	if h.Held() {
		t.Error("it's still held")
	}
	e.shows(t, "half")
	e.write("\x1b[?2026h\x1b[2J\x1b[Hend")
	h.Release()
	if h.Held() {
		t.Error("it's held after its release")
	}
	e.shows(t, "end")
}

func reset(t *testing.T, e *tester) {
	e.write("x\x1b[?1049h\x1b[?1000h\x1b[?2004h\x1b[?25l\x1bc")
	if s := e.State(); s.Alt || s.Modes.Mouse != terminal.MouseOff || s.Modes.Paste || s.Cursor.Hidden {
		t.Errorf("after a reset, it's in %+v", s)
	}
	e.shows(t)
}

// garbage is what a program that isn't for terminals writes.
func garbage(_ *testing.T, e *tester) {
	b := make([]byte, 4<<10)
	n := uint32(1)
	for range 50 {
		for i := range b {
			n = n*1664525 + 1013904223
			if b[i] = byte(n >> 24); n>>16&7 == 0 {
				b[i] = 0x1b
			}
		}
		_, _ = e.Write(b)
		_ = e.State()
		e.screen()
	}
}
