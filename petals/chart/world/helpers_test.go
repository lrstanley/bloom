// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"image/color"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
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

// page is a program with a chart, and what the chart told it. Its clock only moves when a
// test says so.
type page struct {
	ui    *bloom.Root
	m     *Model
	focus bloom.Focus
	w, h  int
	now   time.Time

	moved     []MoveMsg
	activated []ActivateMsg
}

func newPage(tm terminal, w, h int, countries ...Country) *page {
	p := &page{w: w, h: h, now: time.Date(2026, 3, 20, 15, 0, 0, 0, time.UTC)}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.m = New(countries...).FocusFrom(&p.focus).
		OnMove(func(m MoveMsg) tea.Cmd { p.moved = append(p.moved, m); return nil }).
		OnActivate(func(m ActivateMsg) tea.Cmd { p.activated = append(p.activated, m); return nil })
	p.m.now = func() time.Time { return p.now }
	p.m.Focus()
	return p
}

func dark(w, h int, countries ...Country) *page {
	return newPage(terminals()["truecolor"], w, h, countries...)
}

func plainPage(w, h int, countries ...Country) *page {
	return newPage(terminals()["nocolor"], w, h, countries...)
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
func (p *page) settle() string { return p.after(time.Hour) }

var codes = map[string]rune{
	"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown, "home": tea.KeyHome,
	"end": tea.KeyEnd, "enter": tea.KeyEnter, "esc": tea.KeyEscape,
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
func wheelUp(m tea.Mouse) tea.MouseMsg {
	m.Button = tea.MouseWheelUp
	return tea.MouseWheelMsg(m)
}

// pointed says what the map is pointed at.
func (p *page) pointed() string {
	s, ok := p.m.Pointed()
	switch {
	case !ok:
		return "none"
	case s.AtPlace:
		return s.Place.Text
	}
	return s.Country.Code
}

// users is how many users there are in some countries, always the same.
func users() []Country {
	out := []Country{}
	for _, c := range []struct {
		code string
		n    float64
	}{
		{"US", 4200},
		{"IN", 3900},
		{"BR", 2100},
		{"DE", 1800},
		{"GB", 1500},
		{"FR", 1400},
		{"JP", 1300},
		{"CA", 900},
		{"AU", 700},
		{"NL", 650},
		{"ES", 600},
		{"PL", 480},
		{"SE", 420},
		{"MX", 800},
		{"AR", 350},
		{"ZA", 320},
		{"NG", 300},
		{"EG", 250},
		{"KE", 140},
		{"ID", 950},
		{"KR", 720},
		{"SG", 210},
		{"NZ", 120},
		{"TR", 540},
	} {
		out = append(out, Country{Code: c.code, Value: c.n})
	}
	return out
}

var (
	frankfurt = Point{50.11, 8.68}
	virginia  = Point{39.04, -77.49}
	singapore = Point{1.35, 103.82}
	saoPaulo  = Point{-23.55, -46.63}
	sydney    = Point{-33.87, 151.21}
)

// regions are where some data centers are, and the arcs between them.
func regions() ([]Place, []Arc) {
	return []Place{
		{Point: frankfurt, Text: "fra", Detail: "12ms"},
		{Point: virginia, Text: "iad", Detail: "88ms"},
		{Point: singapore, Text: "sin", Detail: "160ms", Tone: style.Warning, Shape: chart.Triangle},
		{Point: saoPaulo, Text: "gru", Detail: "down", Tone: style.Danger, Shape: chart.Cross},
		{Point: sydney, Text: "syd"},
	}, []Arc{{From: virginia, To: frankfurt, Tone: style.Success}, {From: virginia, To: saoPaulo, Tone: style.Danger}, {From: frankfurt, To: singapore, Tone: style.Success}, {From: singapore, To: sydney}}
}

func plain(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
