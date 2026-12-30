// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"fmt"
	"image/color"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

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

// page is a program with a map, and what the map told it.
type page struct {
	ui    *bloom.Root
	m     *Model
	focus bloom.Focus
	w, h  int
	at    time.Time

	moved     []MoveMsg
	zoomed    []ZoomMsg
	activated []ActivateMsg
}

func newPage(tm terminal, w, h int, root Item) *page {
	p := &page{w: w, h: h, at: time.Unix(1000, 0)}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus), bloom.WithClock(func() time.Time { return p.at }))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.m = New(root).FocusFrom(&p.focus).
		OnMove(func(m MoveMsg) tea.Cmd { p.moved = append(p.moved, m); return nil }).
		OnZoom(func(m ZoomMsg) tea.Cmd { p.zoomed = append(p.zoomed, m); return nil }).
		OnActivate(func(m ActivateMsg) tea.Cmd { p.activated = append(p.activated, m); return nil })
	p.m.now = func() time.Time { return p.at }
	p.m.Focus()
	return p
}

func dark(w, h int, root Item) *page { return newPage(terminals()["truecolor"], w, h, root) }

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.m).Content
}

// key presses keys, and draws a frame after each once nothing moves anymore.
func (p *page) key(keys ...string) {
	for _, k := range keys {
		msg := tea.KeyPressMsg{Text: k}
		switch k {
		case "left":
			msg = tea.KeyPressMsg{Code: tea.KeyLeft}
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		case "up":
			msg = tea.KeyPressMsg{Code: tea.KeyUp}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "home":
			msg = tea.KeyPressMsg{Code: tea.KeyHome}
		case "end":
			msg = tea.KeyPressMsg{Code: tea.KeyEnd}
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "backspace":
			msg = tea.KeyPressMsg{Code: tea.KeyBackspace}
		default:
			msg.Code = rune(k[0])
		}
		p.ui.Update(msg)
		p.settle()
	}
}

// settle lets everything that moves come to rest.
func (p *page) settle() string {
	p.at = p.at.Add(time.Second)
	return p.draw()
}

// mouse sends events at a cell, and draws the next frame after each.
func (p *page) mouse(x, y int, events ...func(tea.Mouse) tea.MouseMsg) {
	for _, ev := range events {
		p.ui.View(p.m).OnMouse(ev(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}))
		p.draw()
	}
}

func down(m tea.Mouse) tea.MouseMsg   { return tea.MouseClickMsg(m) }
func up(m tea.Mouse) tea.MouseMsg     { return tea.MouseReleaseMsg(m) }
func moveTo(m tea.Mouse) tea.MouseMsg { m.Button = tea.MouseNone; return tea.MouseMotionMsg(m) }
func wheelUp(m tea.Mouse) tea.MouseMsg {
	m.Button = tea.MouseWheelUp
	return tea.MouseWheelMsg(m)
}

func wheelDown(m tea.Mouse) tea.MouseMsg {
	m.Button = tea.MouseWheelDown
	return tea.MouseWheelMsg(m)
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

// cursor returns the path of the cursor, joined.
func (p *page) cursor() string {
	c, ok := p.m.Cursor()
	switch {
	case !ok:
		return "none"
	case c.Rest > 0:
		return strings.Join(c.Path, "/") + "+"
	}
	return strings.Join(c.Path, "/")
}

func leaf(name string, v float64) Item { return Item{Text: name, Value: v} }

func branch(name string, in ...Item) Item { return Item{Text: name, Children: in} }

// disk returns a folder like that of a program.
func disk() Item {
	return branch("dutch/",
		branch("cache/", leaf("ab12.bin", 84_000), leaf("cd34.bin", 41_000), leaf("ef56.bin", 12_000)),
		branch("src/",
			branch("views/", leaf("table.go", 21_000), leaf("tree.go", 14_000)),
			leaf("main.go", 9_000), leaf("store.go", 12_000),
		),
		leaf("go.sum", 38_000), leaf("logo.png", 61_000), leaf("README.md", 5_100), leaf("go.mod", 1_200),
		branch("empty/"), leaf("nothing", 0),
	)
}

// many returns n items of all sizes, always the same ones.
func many(n int, seed uint64) Item {
	r := rand.New(rand.NewPCG(seed, 7)) //nolint:gosec // it's to be the same each time
	out := Item{Text: "many"}
	for i := range n {
		v := r.ExpFloat64()
		out.Children = append(out.Children, Item{Text: fmt.Sprintf("n%d", i), Value: v * v * v, Ratio: r.Float64()})
	}
	return out
}

// deepTree returns a tree with n items in each branch.
func deepTree(n, levels int, seed uint64) Item {
	out := many(n, seed)
	if levels > 1 {
		for i := range out.Children {
			if in := deepTree(n, levels-1, seed*31+uint64(i)); i%3 != 0 { //nolint:gosec // it's a small number
				out.Children[i].Children = in.Children
			}
		}
	}
	return out
}

func plain(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
