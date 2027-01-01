// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// elf returns the start of a program, with some text after it.
func elf() []byte {
	b := []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	b = binary.LittleEndian.AppendUint16(b, 3)
	b = binary.LittleEndian.AppendUint16(b, 0x3e)
	b = binary.LittleEndian.AppendUint32(b, 1)
	b = binary.LittleEndian.AppendUint64(b, 0x1040)
	b = append(b, "hello, bloom!\x00\t\r\n caf\u00e9 \xff\xfe Hello again\x00"...)
	for i := range 160 {
		b = append(b, byte(i*7))
	}
	return b
}

// parts returns the ranges of elf.
func parts() []Range {
	return []Range{
		{From: 0, To: 16, Label: "ident"},
		{From: 0, To: 4, Label: "magic", Tone: style.Info},
		{From: 24, To: 32, Label: "entry", Tone: style.Warning},
	}
}

type terminal struct {
	theme   *style.Theme
	profile colorprofile.Profile
}

// terminals returns a terminal with true color, a light one, and those with 256 colors, 16
// and none.
func terminals() map[string]terminal {
	page := func(d style.Depth, bg, fg string, cs ...string) *style.Theme {
		c := style.Colors{Bg: lipgloss.Color(bg), Fg: lipgloss.Color(fg), Paint: true}
		for i, s := range []style.Slot{style.Red, style.Green, style.Yellow, style.Blue, style.Magenta, style.Cyan} {
			c.ANSI[s] = lipgloss.Color(cs[i])
		}
		return style.New(style.Derive(c, d))
	}
	night := []string{"#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff"}
	return map[string]terminal{
		"truecolor": {page(style.DepthTrue, "#1a1b26", "#c0caf5", night...), colorprofile.TrueColor},
		"light":     {page(style.DepthTrue, "#fafafa", "#202020", "#c62828", "#2e7d32", "#b26a00", "#1565c0", "#7b1fa2", "#00838f"), colorprofile.TrueColor},
		"256":       {page(style.Depth256, "#1a1b26", "#c0caf5", night...), colorprofile.ANSI256},
		"16":        {style.New(style.Derive(style.Colors{}, style.Depth16)), colorprofile.ANSI},
		"nocolor":   {style.New(style.Derive(style.Colors{}, style.DepthNone)), colorprofile.ASCII},
	}
}

// page is a program that shows a view.
type page struct {
	ui    *bloom.Root
	v     *View
	focus bloom.Focus
	w, h  int
	got   []tea.Msg
	clip  []string
}

func newPage(tm terminal, w, h int, data []byte) *page {
	p := &page{w: w, h: h, v: New(data)}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.v.FocusFrom(&p.focus).OnCopy(func(s string) tea.Cmd { p.clip = append(p.clip, s); return nil })
	p.focus.Set(p.v.ID())
	p.draw()
	return p
}

// plainPage returns a page whose size is that of a terminal of 80 by 24.
func plainPage(data []byte) *page { return newPage(terminals()["nocolor"], 80, 24, data) }

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.v).Content
}

func (p *page) rows() []string {
	lines := strings.Split(ansi.Strip(p.draw()), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ┃")
	}
	return lines
}

// has fails the test unless the screen has each of texts.
func (p *page) has(t *testing.T, texts ...string) {
	t.Helper()
	screen := strings.Join(p.rows(), "\n")
	for _, s := range texts {
		if !strings.Contains(screen, s) {
			t.Fatalf("%q isn't in\n%s", s, screen)
		}
	}
}

func (p *page) hasNot(t *testing.T, texts ...string) {
	t.Helper()
	screen := strings.Join(p.rows(), "\n")
	for _, s := range texts {
		if strings.Contains(screen, s) {
			t.Fatalf("%q is in\n%s", s, screen)
		}
	}
}

// take gives the program a message, and what it leads to.
func (p *page) take(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
		return
	case tea.BatchMsg:
		for _, cmd := range msg {
			p.run(cmd)
		}
		return
	}
	if !strings.HasPrefix(fmt.Sprintf("%T", msg), "bloom.") { // the root's own
		p.got = append(p.got, msg)
	}
	cmd := p.ui.Update(msg)
	own, _ := p.v.Update(msg, p.ui.Frame())
	p.run(cmd)
	p.run(own)
}

func (p *page) run(cmd tea.Cmd) {
	if cmd != nil {
		p.take(cmd())
	}
}

func (p *page) press(keys ...string) {
	for _, k := range keys {
		strokes, err := key.Parse(k)
		if err != nil {
			panic(err)
		}
		p.take(strokes[0].Msg())
		p.draw()
	}
}

func (p *page) mouse(msgs ...tea.MouseMsg) {
	for _, msg := range msgs {
		v := p.ui.View(p.v)
		p.run(v.OnMouse(msg))
	}
	p.draw()
}

// find returns the cell where s is on the screen.
func (p *page) find(t *testing.T, s string) (x, y int) {
	t.Helper()
	for y, line := range p.rows() {
		if before, _, ok := strings.Cut(line, s); ok {
			return ansi.StringWidth(before), y
		}
	}
	t.Fatalf("%q isn't in\n%s", s, strings.Join(p.rows(), "\n"))
	return 0, 0
}

// click clicks where s is.
func (p *page) click(t *testing.T, s string) {
	t.Helper()
	x, y := p.find(t, s)
	at := tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}
	p.mouse(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
}

// drag drags from a cell to another.
func (p *page) drag(x, y, toX, toY int) {
	from, to := tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}, tea.Mouse{X: toX, Y: toY, Button: tea.MouseLeft}
	p.mouse(tea.MouseClickMsg(from), tea.MouseMotionMsg(to), tea.MouseReleaseMsg(to))
}

// last returns the last message that was sent.
func last[T any](t *testing.T, p *page) T {
	t.Helper()
	for _, msg := range slices.Backward(p.got) {
		if m, ok := msg.(T); ok {
			return m
		}
	}
	t.Fatalf("no %T was sent, only %v", *new(T), p.got)
	return *new(T)
}
