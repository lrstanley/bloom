// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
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

func newPage(tm terminal, w, h int, ridges ...Ridge) *page {
	p := &page{w: w, h: h, now: time.Unix(1000, 0)}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.m = New(ridges...).FocusFrom(&p.focus).
		OnMove(func(m MoveMsg) tea.Cmd { p.moved = append(p.moved, m); return nil }).
		OnActivate(func(m ActivateMsg) tea.Cmd { p.activated = append(p.activated, m); return nil })
	p.m.now = func() time.Time { return p.now }
	p.m.Focus()
	return p
}

func dark(w, h int, ridges ...Ridge) *page { return newPage(terminals()["truecolor"], w, h, ridges...) }

func plainPage(w, h int, ridges ...Ridge) *page {
	return newPage(terminals()["nocolor"], w, h, ridges...)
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

// pointed says which ridge and value the chart is pointed at.
func (p *page) pointed() string {
	pt, ok := p.m.Pointed()
	if !ok {
		return "none"
	}
	return fmt.Sprintf("%s %d", pt.Label, pt.Index)
}

// bump is a ridge with a hill around at, which is from 0 to 1.
func bump(label string, at, height float64) Ridge {
	values := make([]float64, 40)
	for i := range values {
		d := ((float64(i)+0.5)/float64(len(values)) - at) / 0.08
		values[i] = height * math.Exp(-d*d/2)
	}
	return Ridge{Label: label, Values: values}
}

// moments returns how long requests took in each of n moments, always the same. Now and then
// some are slow.
func moments(n int) (ridges []Ridge, axis chart.Scale) {
	r := rand.New(rand.NewPCG(3, 7)) //nolint:gosec // it's to be the same each time
	h := chart.NewHistogram(chart.Log().Range(1, 2000).Format(func(v float64) string { return fmt.Sprintf("%.0fms", v) }), 48)
	for i := range n {
		h.Reset()
		for range 400 {
			ms := 14 * math.Exp(r.NormFloat64()*0.45)
			if i%7 > 4 && r.Float64() < 0.35 {
				ms = 600 * math.Exp(r.NormFloat64()*0.3)
			}
			h.Add(ms)
		}
		ridges = append(ridges, Ridge{Label: fmt.Sprintf("-%ds", n-1-i), Values: h.Smooth(1)})
	}
	return ridges, h.Scale()
}

// live returns a page with moments, and what's slow highlighted.
func live(tm terminal, w, h, n int) *page {
	ridges, axis := moments(n)
	p := newPage(tm, w, h, ridges...)
	p.m.Axis(axis).Keep(n).Highlight(250, math.Inf(1), style.Warning)
	return p
}

func plain(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
