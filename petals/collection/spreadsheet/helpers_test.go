// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"fmt"
	"slices"
	"strconv"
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

// sales returns a sheet with titles, numbers, and formulas that refer to them and to each other.
func sales() *Sheet {
	rows := [][]string{{"Region", "Q1", "Q2", "Q3", "Q4", "Total", "Trend"}}
	for i, r := range [][]string{
		{"North", "12400", "13100", "14250", "16500"},
		{"South", "9800", "9100", "-1200", "10400"},
		{"East", "15200", "15900", "17100", "18300"},
		{"West", "7600", "8200", "8800", "9950"},
	} {
		n := strconv.Itoa(i + 2)
		rows = append(rows, append(r, "=SUM(B"+n+":E"+n+")", "=SPARK(B"+n+":E"+n+")"))
	}
	total := []string{"Total"}
	for _, c := range "BCDEF" {
		total = append(total, "=SUM("+string(c)+"2:"+string(c)+"5)")
	}
	return NewSheet(append(rows, total, nil, []string{"Growth", "=(E6-B6)/B6", "=B6/0"})...)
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

func newPage(tm terminal, w, h int, sheet *Sheet) *page {
	p := &page{w: w, h: h, v: New(sheet)}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.v.FocusFrom(&p.focus).OnCopy(func(s string) tea.Cmd { p.clip = append(p.clip, s); return nil })
	p.focus.Set(p.v.ID())
	p.draw()
	return p
}

// plainPage returns a page whose size is that of a terminal of 80 by 24.
func plainPage(sheet *Sheet) *page { return newPage(terminals()["nocolor"], 80, 24, sheet) }

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	p.ui.Bindings() // as a help bar does, for the frame before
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

// write types a text, letter by letter.
func (p *page) write(s string) {
	for _, r := range s {
		p.take(tea.KeyPressMsg{Code: r, Text: string(r)})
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
