// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"image"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// screen is a terminal with a program on it. Commands run to their end after each
// message, on a fake clock.
type screen struct {
	t      *testing.T
	ui     *bloom.Root
	focus  bloom.Focus
	loader *Loader
	root   func() bloom.Child
	w, h   int
	last   tea.View
	sent   []tea.Msg // that nothing here used

	msgs    chan tea.Msg
	running int
}

// onScreen runs fn with what root returns on a w×h screen, which draws with p in cells of
// 10×20 pixels.
func onScreen(t *testing.T, p tea.ImageProtocol, w, h int, l *Loader, root func() bloom.Child, fn func(s *screen)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		s := &screen{t: t, loader: l, root: root, w: w, h: h, msgs: make(chan tea.Msg)}
		s.ui = bloom.New(
			bloom.WithFocus(&s.focus),
			bloom.WithTheme(style.New(style.Default().Palette(), style.WithMotion(anim.Off))),
		)
		s.send(tea.ImageSupportMsg{Protocol: p, CellWidth: 10, CellHeight: 20})
		s.send(tea.WindowSizeMsg{Width: w, Height: h})
		fn(s)
	})
}

func (s *screen) draw() { s.last = s.ui.ViewSize(s.w, s.h, s.root()) }

func (s *screen) update(msg tea.Msg) {
	cmds := []tea.Cmd{s.ui.Update(msg)}
	used := false
	if s.loader != nil {
		var cmd tea.Cmd
		cmd, used = s.loader.Update(msg, s.ui.Frame())
		cmds = append(cmds, cmd)
	}
	if !used {
		s.sent = append(s.sent, msg)
	}
	s.draw()
	s.start(tea.Batch(cmds...))
}

func (s *screen) start(cmd tea.Cmd) {
	if cmd != nil {
		s.running++
		go func() { s.msgs <- cmd() }()
	}
}

func (s *screen) send(msg tea.Msg) {
	s.update(msg)
	for n := 1; s.running > 0; s.running, n = s.running-1, n+1 {
		if n > 1000 {
			s.t.Fatal("the program stays busy")
		}
		switch msg := (<-s.msgs).(type) {
		case nil:
		case tea.BatchMsg:
			for _, c := range msg {
				s.start(c)
			}
		default:
			s.update(msg)
		}
	}
}

func (s *screen) press(keys ...string) {
	codes := map[string]rune{
		"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown, "enter": tea.KeyEnter,
		"home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
	}
	for _, k := range keys {
		if c, ok := codes[k]; ok {
			s.send(tea.KeyPressMsg{Code: c})
			continue
		}
		code, _ := utf8.DecodeRuneInString(k)
		s.send(tea.KeyPressMsg{Code: code, Text: k})
	}
}

func (s *screen) click(x, y int) {
	s.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	s.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (s *screen) wheel(x, y, steps int) {
	b := tea.MouseWheelUp
	if steps < 0 {
		b, steps = tea.MouseWheelDown, -steps
	}
	for range steps {
		s.send(tea.MouseWheelMsg{X: x, Y: y, Button: b})
	}
}

// text returns the text on screen.
func (s *screen) text() string {
	lines := strings.Split(ansi.Strip(s.last.Content), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

func (s *screen) shows(texts ...string) {
	s.t.Helper()
	for _, text := range texts {
		if !strings.Contains(s.text(), text) {
			s.t.Errorf("%q isn't on screen:\n%s", text, s.text())
		}
	}
}

// boxes returns where the images are that the terminal draws.
func (s *screen) boxes() []image.Rectangle {
	var out []image.Rectangle
	for _, im := range s.last.Images {
		r := image.Rect(im.X, im.Y, im.X+im.Width, im.Y+im.Height)
		if !im.Clip.Empty() && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

func child(c bloom.Child) func() bloom.Child { return func() bloom.Child { return c } }
