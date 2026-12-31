// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/datetime"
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

// page is a program with a heatmap, and what the heatmap told it.
type page struct {
	ui    *bloom.Root
	m     *Model
	focus bloom.Focus
	w, h  int

	moved     []MoveMsg
	activated []ActivateMsg
}

func newPage(tm terminal, w, h int, data Data) *page {
	p := &page{w: w, h: h}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.m = New(data).FocusFrom(&p.focus).
		OnMove(func(m MoveMsg) tea.Cmd { p.moved = append(p.moved, m); return nil }).
		OnActivate(func(m ActivateMsg) tea.Cmd { p.activated = append(p.activated, m); return nil })
	p.m.Focus()
	return p
}

func dark(w, h int, data Data) *page { return newPage(terminals()["truecolor"], w, h, data) }

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.m).Content
}

var codes = map[string]rune{
	"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown, "home": tea.KeyHome,
	"end": tea.KeyEnd, "enter": tea.KeyEnter, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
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
		p.ui.View(p.m).OnMouse(ev(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}))
		p.draw()
	}
}

func down(m tea.Mouse) tea.MouseMsg   { return tea.MouseClickMsg(m) }
func up(m tea.Mouse) tea.MouseMsg     { return tea.MouseReleaseMsg(m) }
func moveTo(m tea.Mouse) tea.MouseMsg { m.Button = tea.MouseNone; return tea.MouseMotionMsg(m) }

func wheel(b tea.MouseButton, mod tea.KeyMod) func(tea.Mouse) tea.MouseMsg {
	return func(m tea.Mouse) tea.MouseMsg { m.Button, m.Mod = b, mod; return tea.MouseWheelMsg(m) }
}

// cursor returns the label of the cell with the cursor.
func (p *page) cursor() string {
	c, ok := p.m.Cursor()
	if !ok {
		return "none"
	}
	return c.Label
}

// year returns a calendar of the year up to October 14, 2026, always the same one. Few
// days have much going on, and weekends less.
func year() *Days {
	return days(datetime.NewDate(2025, time.October, 14), datetime.NewDate(2026, time.October, 14))
}

func days(from, to datetime.Date) *Days {
	r := rand.New(rand.NewPCG(3, 7)) //nolint:gosec // it's to be the same each time
	return NewDays(datetime.Range{From: from, To: to}, func(d datetime.Date) float64 {
		v := r.ExpFloat64() * 6
		if day := d.Weekday(); day == time.Saturday || day == time.Sunday {
			v /= 5
		}
		return math.Floor(v)
	})
}

// traffic returns the requests of a few services in each hour of a day.
func traffic() *Matrix {
	var hours []string
	for h := range 24 {
		hours = append(hours, fmt.Sprintf("%02d", h))
	}
	var rows []Row
	for i, name := range []string{"api", "billing", "search", "auth"} {
		row := Row{Label: name}
		for h := range 24 {
			row.Values = append(row.Values, math.Round(420+420*math.Sin(float64(h+5*i)/4)))
		}
		rows = append(rows, row)
	}
	rows[1].Values[7], rows[3].Values = math.NaN(), rows[3].Values[:20]
	return NewMatrix(rows...).Columns(hours...)
}

// large returns a matrix of w×h values.
func large(w, h int) *Matrix {
	rows, columns := make([]Row, h), make([]string, w)
	for x := range columns {
		columns[x] = strconv.Itoa(x)
	}
	for y := range rows {
		rows[y].Label = "row " + strconv.Itoa(y)
		for x := range w {
			rows[y].Values = append(rows[y].Values, float64((x*31+y*17)%100))
		}
	}
	return NewMatrix(rows...).Columns(columns...)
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
