// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var modified = time.Date(2026, 3, 4, 15, 6, 0, 0, time.UTC)

func file(text string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(text), Mode: 0o644, ModTime: modified}
}

// picture returns a PNG image of w×h pixels, red on the left and blue on the
// right.
func picture(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{R: 220, A: 255}
			if x >= w/2 {
				c = color.NRGBA{B: 220, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// project returns the files of a program.
func project() fstest.MapFS {
	return fstest.MapFS{
		"code/bloom/layer/layer.go": file("package layer\n\n// Layer is a layer.\ntype Layer struct {\n\tz int\n}\n"),
		"code/bloom/layer/stack.go": file("package layer\n\ntype Stack []Layer\n"),
		"code/bloom/fx/fade.go":     file("package fx\n"),
		"code/bloom/fx/slide.go":    file("package fx\n"),
		"code/bloom/.gitignore":     file("/dist\n"),
		"code/bloom/.env":           file("TOKEN=hunter2\n"),
		"code/bloom/go.mod":         file("module bloom\n"),
		"code/bloom/README.md":      file("# Bloom\n\nLays out terminals.\n"),
		"code/bloom/logo.png":       {Data: picture(24, 12), Mode: 0o644, ModTime: modified},
		"code/bloom/tool":           {Data: []byte("\x7fELF\x00\x01"), Mode: 0o755, ModTime: modified},
		"code/steep/go.mod":         file("module steep\n"),
		"notes.txt":                 file("one\ntwo\n"),
	}
}

// desk is a screen with a browser on it. A Root routes its keys and the mouse,
// and commands run to their end after each message, on a fake clock.
type desk struct {
	t     *testing.T
	ui    *bloom.Root
	focus bloom.Focus
	m     *Model
	w, h  int
	sent  []tea.Msg // what the browser sent the program

	msgs    chan tea.Msg // from commands
	running int          // how many commands there are
}

// browseIn runs fn with m on a w×h screen of theme, once what it shows is read.
func browseIn(t *testing.T, theme *style.Theme, w, h int, m *Model, fn func(d *desk)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		d := &desk{t: t, m: m, w: w, h: h, msgs: make(chan tea.Msg)}
		d.ui = bloom.New(bloom.WithFocus(&d.focus), bloom.WithTheme(theme))
		m.SetID("files").FocusFrom(&d.focus).Focus()
		d.draw()
		d.run(m.Init())
		d.send(tea.WindowSizeMsg{Width: w, Height: h})
		d.sent = nil
		fn(d)
	})
}

// browse is browseIn with the terminal's own colors.
func browse(t *testing.T, w, h int, m *Model, fn func(d *desk)) {
	t.Helper()
	browseIn(t, style.New(style.Default().Palette(), style.WithMotion(anim.Off)), w, h, m, fn)
}

func (d *desk) draw() string { return d.ui.Render(d.w, d.h, d.m) }

// view returns the text on screen, without styles.
func (d *desk) view() string {
	lines := strings.Split(ansi.Strip(d.draw()), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// send gives msg to the program, and waits for everything it starts.
func (d *desk) send(msg tea.Msg) {
	d.update(msg)
	d.wait()
}

// run runs cmd, and waits for everything it starts.
func (d *desk) run(cmd tea.Cmd) {
	d.start(cmd)
	d.wait()
}

func (d *desk) update(msg tea.Msg) {
	cmd := d.ui.Update(msg)
	d.draw()
	more, _ := d.m.Update(msg, d.ui.Frame())
	d.draw()
	d.start(cmd)
	d.start(more)
}

func (d *desk) start(cmd tea.Cmd) {
	if cmd != nil {
		d.running++
		go func() { d.msgs <- cmd() }()
	}
}

func (d *desk) wait() {
	for ; d.running > 0; d.running-- {
		switch msg := (<-d.msgs).(type) {
		case nil:
		case tea.BatchMsg:
			for _, c := range msg {
				d.start(c)
			}
		case PickMsg, GoMsg, MoveMsg, MarkMsg, BookmarkMsg:
			d.sent = append(d.sent, msg)
		default:
			d.update(msg)
		}
	}
}

func (d *desk) press(keys ...string) {
	for _, k := range keys {
		d.send(keyPress(k))
	}
}

func (d *desk) write(text string) {
	for _, r := range text {
		d.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// find returns where text is on screen.
func (d *desk) find(text string) (x, y int) {
	d.t.Helper()
	for y, l := range strings.Split(d.view(), "\n") {
		if before, _, ok := strings.Cut(l, text); ok {
			return ansi.StringWidth(before), y
		}
	}
	d.t.Fatalf("%q isn't on screen:\n%s", text, d.view())
	return 0, 0
}

func (d *desk) click(text string) {
	d.t.Helper()
	x, y := d.find(text)
	d.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	d.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// cursor returns the path under the cursor.
func (d *desk) cursor() string {
	e, _ := d.m.Cursor()
	return e.Path
}

func (d *desk) shows(texts ...string) {
	d.t.Helper()
	v := d.view()
	for _, text := range texts {
		if !strings.Contains(v, text) {
			d.t.Errorf("%q isn't on screen:\n%s", text, v)
		}
	}
}

func (d *desk) hides(texts ...string) {
	d.t.Helper()
	v := d.view()
	for _, text := range texts {
		if strings.Contains(v, text) {
			d.t.Errorf("%q is on screen:\n%s", text, v)
		}
	}
}

// last returns the last message of type T that was sent.
func last[T any](d *desk) T {
	d.t.Helper()
	for _, sent := range slices.Backward(d.sent) {
		if msg, ok := sent.(T); ok {
			return msg
		}
	}
	var zero T
	d.t.Fatalf("no %T was sent, only %v", zero, d.sent)
	return zero
}

func paths(es []Entry) string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Path
	}
	return strings.Join(out, " ")
}

func keyPress(k string) tea.KeyPressMsg {
	switch k {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	}
	r, _ := utf8.DecodeRuneInString(k)
	return tea.KeyPressMsg{Code: r, Text: k}
}
