// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/code/syntax"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

const oldText = `package server

import "log"

// Run serves requests until the server is shut down, which can take a while.
func (s *Server) Run() error {
	log.Printf("listening on %s", s.addr)
	return s.http.ListenAndServe()
}

func one() {}
func two() {}
func three() {}
func four() {}
func five() {}

// Shutdown stops the server.
func (s *Server) Shutdown() error {
	ctx := context.Background()
	if err := s.http.Shutdown(ctx); err != nil {
		log.Fatal(err)
	}
	return nil
}
`

const newText = `package server

import "log"

// Run serves requests until the server is shut down, which can take a while.
func (s *Server) Run() error {
	log.Printf("serving on %s", s.addr)
	return s.http.ListenAndServe()
}

func one() {}
func two() {}
func three() {}
func four() {}
func five() {}

// Shutdown stops the server.
func (s *Server) Shutdown(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := s.http.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
`

func server() File { return Compare("server/server.go", "server/server.go", oldText, newText) }

// several returns files that differ in all the ways there are.
func several() []File {
	return []File{
		server(),
		Compare("", "server/new.go", "", "package server\n\nvar x = 1"),
		{Old: "docs/setup.md", New: "docs/install.md"},
		Compare("old.txt", "", "gone\n", ""),
		{Old: "logo.png", New: "logo.png", Binary: true},
		{Old: "run.sh", New: "run.sh", OldMode: "100644", NewMode: "100755"},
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

// whole is a highlighter that reads all of a text at once.
func whole(name string) syntax.Whole {
	return func(_ context.Context, text string) [][]syntax.Token {
		var out [][]syntax.Token
		var state syntax.State
		for line := range strings.SplitSeq(text, "\n") {
			var toks []syntax.Token
			toks, state = lang.For(name).Line(state, line, nil)
			out = append(out, toks)
		}
		return out
	}
}

// page is a program that shows a view.
type page struct {
	ui    *bloom.Root
	v     *View
	focus bloom.Focus
	w, h  int
	got   []tea.Msg
}

func newPage(tm terminal, w, h int, files ...File) *page {
	p := &page{w: w, h: h, v: New(files...).Highlighter(lang.For)}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.v.FocusFrom(&p.focus)
	p.focus.Set(p.v.ID())
	p.draw()
	return p
}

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
	if fmt.Sprintf("%T", msg) == "bloom.selScrollMsg" {
		return // a drag at an edge sends one after the other until the button comes up
	}
	if !strings.HasPrefix(fmt.Sprintf("%T", msg), "bloom.") { // the root's own
		p.got = append(p.got, msg)
	}
	cmd := p.ui.Update(msg)
	own, _ := p.v.Update(msg)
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

// numbered returns a file of n lines, where the lines in changed differ.
func numbered(n int, changed ...int) File {
	var a, b strings.Builder
	is := map[int]bool{}
	for _, i := range changed {
		is[i] = true
	}
	for i := 1; i <= n; i++ {
		s := "line " + strconv.Itoa(i)
		a.WriteString("  " + s + "\n")
		if is[i] {
			s = "now " + s
		}
		b.WriteString("  " + s + "\n")
	}
	return Compare("n.txt", "n.txt", a.String(), b.String())
}
