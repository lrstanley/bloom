// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"context"
	"errors"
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

var errTest = errors.New("the disk is gone")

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

// paths are the files of a small project.
func paths() []Item {
	return []Item{
		{Text: "README.md", Detail: "2.1 kB"},
		{Text: "go.mod", Detail: "1.2 kB"},
		{Text: "layer/stack.go", Detail: "8.8 kB"},
		{Text: "layer/stack_test.go", Detail: "12 kB"},
		{Text: "layout.go", Detail: "31 kB"},
		{Text: "internal/layers/restack.go", Detail: "640 B"},
		{Text: "docs/layers.md", Detail: "4 kB"},
		{Text: "_examples/gallery/styles.go", Detail: "3.3 kB"},
		{Text: "nodes.go", Detail: "22 kB"},
	}
}

// source is a preview of a file.
func source(_ context.Context, it Item) (Preview, error) {
	if strings.HasSuffix(it.Text, ".md") {
		return Preview{}, errTest
	}
	var b strings.Builder
	for i := range 40 {
		fmt.Fprintf(&b, "line %d of %s\n", i+1, it.Text)
	}
	return Preview{Detail: it.Detail, Text: b.String(), Numbers: true}, nil
}

// page is a program that shows a finder.
type page struct {
	ui    *bloom.Root
	m     *Model
	view  bloom.Child // what's drawn, if it isn't m itself
	focus bloom.Focus
	w, h  int
	got   []tea.Msg
}

func newPage(tm terminal, w, h int, m *Model) *page {
	p := &page{w: w, h: h, m: m}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	quiet(m)
	p.m.FocusFrom(&p.focus)
	p.focus.Set(p.m.ID())
	p.take(tea.ColorProfileMsg{Profile: tm.profile})
	p.draw()
	return p
}

// quiet drops the frames of the spinner of m.
func quiet(m *Model) *Model {
	m.spin = func() tea.Cmd { m.spinner.Start(); return nil }
	return m
}

// show returns a page with m in true color.
func show(w, h int, m *Model) *page { return newPage(terminals()["truecolor"], w, h, m) }

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	if p.view != nil {
		return p.ui.View(p.view).Content
	}
	return p.ui.View(p.m).Content
}

func (p *page) rows() []string {
	lines := strings.Split(ansi.Strip(p.draw()), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return lines
}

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
	own, _ := p.m.Update(msg, p.ui.Frame())
	p.run(cmd)
	p.run(own)
}

func (p *page) run(cmd tea.Cmd) {
	if cmd != nil {
		p.take(cmd())
	}
}

// each runs cmd and the commands it's made of one by one, and calls fn with what they send.
func each(cmd tea.Cmd, fn func(msg tea.Msg)) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			each(c, fn)
		}
	default:
		fn(msg)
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

func (p *page) typing(s string) {
	for _, r := range s {
		p.take(tea.KeyPressMsg{Code: r, Text: string(r)})
		p.draw()
	}
}

func (p *page) mouse(msgs ...tea.MouseMsg) {
	for _, msg := range msgs {
		v := p.ui.View(p.m)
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

// click clicks the cell dx cells from where s is.
func (p *page) click(t *testing.T, s string, dx int) {
	t.Helper()
	x, y := p.find(t, s)
	at := tea.Mouse{X: x + dx, Y: y, Button: tea.MouseLeft}
	p.mouse(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
}

// last returns the last message of its type that was sent.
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

// texts returns the texts of items.
func texts(items []Item) []string {
	out := make([]string, len(items))
	for i := range items {
		out[i] = items[i].Text
	}
	return out
}

// shown returns the texts of the results, from the top row down.
func shown(m *Model) []string {
	src := m.shown
	out := make([]string, src.Len())
	for j := range out {
		out[j] = src.Item(j).Text
	}
	return out
}
