// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"image/color"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

type terminal struct {
	theme   *style.Theme
	profile colorprofile.Profile
}

// terminals returns a terminal with true color, a light one, one with 16 colors, and
// one without any.
func terminals() map[string]terminal {
	page := func(bg, fg string) *style.Theme {
		return style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color(bg), Fg: lipgloss.Color(fg), Paint: true,
			ANSI: [16]color.Color{
				style.Red: lipgloss.Color("#f7768e"), style.Green: lipgloss.Color("#9ece6a"),
				style.Yellow: lipgloss.Color("#e0af68"), style.Blue: lipgloss.Color("#7aa2f7"),
				style.Magenta: lipgloss.Color("#bb9af7"), style.Cyan: lipgloss.Color("#7dcfff"),
			},
		}, style.DepthTrue))
	}
	return map[string]terminal{
		"truecolor": {page("#1a1b26", "#c0caf5"), colorprofile.TrueColor},
		"light":     {page("#fafafa", "#202020"), colorprofile.TrueColor},
		"16":        {style.New(style.Derive(style.Colors{}, style.Depth16)), colorprofile.ANSI},
		"nocolor":   {style.New(style.Derive(style.Colors{}, style.DepthNone)), colorprofile.ASCII},
	}
}

// reduced returns a terminal where little moves.
func reduced() terminal {
	t := style.New(style.Derive(style.Colors{}, style.DepthTrue), style.WithMotion(anim.Reduced))
	return terminal{t, colorprofile.TrueColor}
}

// page is a program with a graph, and what the graph told it. Its clock only moves when a
// test says so.
type page struct {
	ui    *bloom.Root
	m     *Model
	focus bloom.Focus
	w, h  int
	now   time.Time

	moved     []MoveMsg
	activated []ActivateMsg
	folded    []FoldMsg
}

func newPage(tm terminal, w, h int, nodes []Node, edges []Edge) *page {
	p := &page{w: w, h: h, now: time.Date(2026, 3, 20, 15, 0, 0, 0, time.UTC)}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.m = New(nodes, edges).FocusFrom(&p.focus).
		OnMove(func(m MoveMsg) tea.Cmd { p.moved = append(p.moved, m); return nil }).
		OnActivate(func(m ActivateMsg) tea.Cmd { p.activated = append(p.activated, m); return nil }).
		OnFold(func(m FoldMsg) tea.Cmd { p.folded = append(p.folded, m); return nil })
	p.m.now = func() time.Time { return p.now }
	p.m.Focus()
	return p
}

func dark(w, h int, nodes []Node, edges []Edge) *page {
	return newPage(terminals()["truecolor"], w, h, nodes, edges)
}

func plainPage(w, h int, nodes []Node, edges []Edge) *page {
	return newPage(terminals()["nocolor"], w, h, nodes, edges)
}

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.m).Content
}

// after draws the frame that's d later.
func (p *page) after(d time.Duration) string {
	p.now = p.now.Add(d)
	return p.draw()
}

// settle draws the frame once everything is where it's going.
func (p *page) settle() { p.after(time.Hour) }

var codes = map[string]rune{
	"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown, "home": tea.KeyHome,
	"end": tea.KeyEnd, "enter": tea.KeyEnter, "space": tea.KeySpace, "esc": tea.KeyEscape,
}

// key presses keys, and draws a frame after each.
func (p *page) key(keys ...string) {
	for _, k := range keys {
		name, shift := strings.CutPrefix(k, "shift+")
		msg := tea.KeyPressMsg{Text: name, Code: rune(name[0])}
		if c, ok := codes[name]; ok {
			msg = tea.KeyPressMsg{Code: c}
		}
		if shift {
			msg.Mod = tea.ModShift
		}
		p.ui.Update(msg)
		p.settle()
	}
}

// mouse sends events at a cell, and draws the next frame after each.
func (p *page) mouse(x, y int, events ...func(tea.Mouse) tea.MouseMsg) {
	for _, ev := range events {
		p.ui.View(p.m).OnMouse(ev(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}))
		p.settle()
	}
}

func down(m tea.Mouse) tea.MouseMsg   { return tea.MouseClickMsg(m) }
func up(m tea.Mouse) tea.MouseMsg     { return tea.MouseReleaseMsg(m) }
func moveTo(m tea.Mouse) tea.MouseMsg { m.Button = tea.MouseNone; return tea.MouseMotionMsg(m) }

// pipeline is the jobs of a build, with some in groups.
func pipeline() ([]Node, []Edge) {
	return []Node{
		{Key: "checkout", Text: "checkout", Detail: "3s", Status: OK},
		{Key: "lint", Text: "lint", Detail: "12s", Status: OK},
		{Key: "unit", Text: "unit", Detail: "21s", Status: OK, Group: "tests"},
		{Key: "race", Text: "race", Detail: "34s", Status: OK, Group: "tests"},
		{Key: "fuzz", Text: "fuzz", Detail: "41s", Status: Warning, Group: "tests"},
		{Key: "report", Text: "report", Detail: "2s", Status: OK, Group: "tests"},
		{Key: "build", Text: "build", Detail: "38s", Status: OK},
		{Key: "package", Text: "package", Detail: "9s", Status: OK},
		{Key: "staging", Text: "deploy staging", Detail: "16s", Status: Running},
		{Key: "smoke", Text: "smoke test", Status: Queued},
		{Key: "production", Text: "production", Status: Queued},
	}, []Edge{
		{"checkout", "lint"},
		{"checkout", "unit"},
		{"checkout", "race"},
		{"checkout", "fuzz"},
		{"checkout", "build"},
		{"unit", "report"},
		{"race", "report"},
		{"fuzz", "report"},
		{"lint", "package"},
		{"report", "package"},
		{"build", "package"},
		{"package", "staging"},
		{"staging", "smoke"},
		{"staging", "production"},
	}
}

// services are programs that call each other.
func services() ([]Node, []Edge) {
	nodes := []Node{}
	for _, n := range []struct {
		k string
		s Status
	}{
		{"gateway", OK},
		{"auth", OK},
		{"users", OK},
		{"orders", Warning},
		{"billing", OK},
		{"catalog", OK},
		{"search", Failed},
		{"postgres", OK},
		{"redis", OK},
		{"kafka", Running},
		{"mailer", Queued},
	} {
		nodes = append(nodes, Node{Text: n.k, Status: n.s})
	}
	return nodes, []Edge{
		{"gateway", "auth"},
		{"gateway", "users"},
		{"gateway", "orders"},
		{"gateway", "catalog"},
		{"gateway", "search"},
		{"auth", "redis"},
		{"auth", "users"},
		{"users", "postgres"},
		{"orders", "postgres"},
		{"orders", "billing"},
		{"orders", "kafka"},
		{"billing", "postgres"},
		{"catalog", "postgres"},
		{"catalog", "redis"},
		{"search", "catalog"},
		{"kafka", "mailer"},
		{"kafka", "search"},
	}
}

func plain(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
