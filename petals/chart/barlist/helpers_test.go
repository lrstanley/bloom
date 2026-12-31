// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist

import (
	"image/color"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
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

// page is a program with a bar list, and what the list told it.
type page struct {
	ui    *bloom.Root
	m     *Model
	focus bloom.Focus
	w, h  int
	// beside is set for a row of something else under the list.
	beside bool

	moved     []MoveMsg
	activated []ActivateMsg
	expanded  []bool
}

func newPage(tm terminal, w, h int, items ...Item) *page {
	p := &page{w: w, h: h}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.m = New(items...).FocusFrom(&p.focus).
		OnMove(func(m MoveMsg) tea.Cmd { p.moved = append(p.moved, m); return nil }).
		OnActivate(func(m ActivateMsg) tea.Cmd { p.activated = append(p.activated, m); return nil }).
		OnExpand(func(m ExpandMsg) tea.Cmd { p.expanded = append(p.expanded, m.Expanded); return nil })
	p.m.Focus()
	return p
}

func dark(w, h int, items ...Item) *page { return newPage(terminals()["truecolor"], w, h, items...) }

func (p *page) tree() bloom.Child {
	if p.beside {
		return bloom.Column(bloom.Fill(p.m), bloom.Text("something else"))
	}
	return p.m
}

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.tree()).Content
}

var codes = map[string]rune{
	"up": tea.KeyUp, "down": tea.KeyDown, "home": tea.KeyHome,
	"end": tea.KeyEnd, "enter": tea.KeyEnter, "pgdown": tea.KeyPgDown,
}

// key presses keys, and draws a frame after each.
func (p *page) key(keys ...string) {
	for _, k := range keys {
		msg := tea.KeyPressMsg{Text: k, Code: rune(k[0])}
		if c, ok := codes[k]; ok {
			msg = tea.KeyPressMsg{Code: c}
		}
		p.ui.Update(msg)
		p.draw()
	}
}

// mouse sends events at a cell, and draws the next frame after each.
func (p *page) mouse(x, y int, events ...func(tea.Mouse) tea.MouseMsg) {
	for _, ev := range events {
		p.ui.View(p.tree()).OnMouse(ev(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}))
		p.draw()
	}
}

func down(m tea.Mouse) tea.MouseMsg   { return tea.MouseClickMsg(m) }
func up(m tea.Mouse) tea.MouseMsg     { return tea.MouseReleaseMsg(m) }
func moveTo(m tea.Mouse) tea.MouseMsg { m.Button = tea.MouseNone; return tea.MouseMotionMsg(m) }

func wheelDown(m tea.Mouse) tea.MouseMsg {
	m.Button = tea.MouseWheelDown
	return tea.MouseWheelMsg(m)
}

// cursor returns the label of the item with the cursor.
func (p *page) cursor() string {
	it, ok := p.m.Cursor()
	if !ok {
		return "none"
	}
	return it.Text
}

// texts returns the labels in the order they're shown in.
func (p *page) texts() string {
	var out []string
	for i := range p.m.shown() {
		out = append(out, p.m.entries[i].Text)
	}
	return strings.Join(out, " ")
}

// routes are items of a server, in no order.
func routes() []Item {
	return []Item{
		{Text: "/api/v2/carts", Value: 3120},
		{Text: "/api/v2/orders", Value: 18420},
		{Text: "/healthz", Value: 6240},
		{Text: "/api/v2/users/{id}/sessions", Value: 9511, Tone: style.Danger},
		{Text: "/login", Value: 220, Tone: style.Warning},
		{Text: "/api/v2/search", Value: 12904},
		{Text: "/robots.txt", Value: 3},
		{Text: "/metrics", Value: 0},
	}
}

// numbered returns n items, the first of which has the largest value.
func numbered(n int) []Item {
	items := make([]Item, n)
	for i := range items {
		items[i] = Item{Text: "item " + strconv.Itoa(i+1), Value: float64(n - i)}
	}
	return items
}

func plain(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// find returns the cell where s is on screen.
func (p *page) find(t *testing.T, s string) (x, y int) {
	t.Helper()
	for y, l := range strings.Split(ansi.Strip(p.draw()), "\n") {
		if before, _, ok := strings.Cut(l, s); ok {
			return ansi.StringWidth(before), y
		}
	}
	t.Fatalf("%q isn't in\n%s", s, plain(p.draw()))
	return 0, 0
}
