// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"fmt"
	"image/color"
	"strconv"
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

const ms = time.Millisecond

type terminal struct {
	theme   *style.Theme
	profile colorprofile.Profile
}

// terminals returns a terminal with true color, a light one, one with 16 colors, and one
// without any.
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

// page is a program with a chart, and what the chart told it.
type page struct {
	ui    *bloom.Root
	m     *Model
	focus bloom.Focus
	w, h  int
	past  time.Duration // on the clock of the page and the chart

	moved     []string
	activated []string
}

// newPage returns a page on which nothing takes time, but for what tests move the clock for.
func newPage(tm terminal, w, h int, spans ...Span) *page {
	p := &page{w: w, h: h}
	now := func() time.Time { return time.Date(2026, time.March, 29, 12, 0, 0, 0, time.UTC).Add(p.past) }
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus), bloom.WithClock(now))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.m = New(spans...).FocusFrom(&p.focus).
		OnMove(func(e MoveMsg) tea.Cmd { p.moved = append(p.moved, e.Name); return nil }).
		OnActivate(func(e ActivateMsg) tea.Cmd { p.activated = append(p.activated, e.Name); return nil })
	p.m.now = now
	p.m.Focus()
	return p
}

func dark(w, h int, spans ...Span) *page { return newPage(terminals()["truecolor"], w, h, spans...) }

// bare is a page without colors, where the parts of a bar are told apart by their glyphs.
func bare(w, h int, spans ...Span) *page { return newPage(terminals()["nocolor"], w, h, spans...) }

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.m).Content
}

// settle draws the chart once all that moves is where it's going.
func (p *page) settle() string { p.past += time.Minute; return p.draw() }

// key presses keys, such as "shift+left", and lets the chart settle after each.
func (p *page) key(keys ...string) {
	codes := map[string]rune{
		"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown,
		"home": tea.KeyHome, "end": tea.KeyEnd, "enter": tea.KeyEnter, "esc": tea.KeyEscape,
		"backspace": tea.KeyBackspace, "space": tea.KeySpace,
	}
	for _, k := range keys {
		var mod tea.KeyMod
		if s, ok := strings.CutPrefix(k, "shift+"); ok {
			k, mod = s, tea.ModShift
		}
		msg := tea.KeyPressMsg{Text: k, Code: rune(k[0]), Mod: mod}
		if c, ok := codes[k]; ok {
			msg = tea.KeyPressMsg{Code: c, Mod: mod}
		}
		p.ui.Update(msg)
		p.settle()
	}
}

// mouse sends events at a cell, and draws the next frame after each.
func (p *page) mouse(x, y int, events ...func(tea.Mouse) tea.MouseMsg) {
	for _, ev := range events {
		p.ui.View(p.m).OnMouse(ev(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}))
		p.past += 10 * ms
		p.draw()
	}
}

func (p *page) click(x, y int) { p.mouse(x, y, press, release); p.settle() }

// drag drags from one cell to another in the same line, a cell each 10ms.
func (p *page) drag(x, y, to int) {
	p.mouse(x, y, press)
	for x != to {
		if x < to {
			x++
		} else {
			x--
		}
		p.mouse(x, y, haul)
	}
	p.mouse(x, y, release)
}

func press(m tea.Mouse) tea.MouseMsg   { return tea.MouseClickMsg(m) }
func release(m tea.Mouse) tea.MouseMsg { return tea.MouseReleaseMsg(m) }
func haul(m tea.Mouse) tea.MouseMsg    { return tea.MouseMotionMsg(m) }
func moveTo(m tea.Mouse) tea.MouseMsg  { m.Button = tea.MouseNone; return tea.MouseMotionMsg(m) }

func wheel(b tea.MouseButton, mod tea.KeyMod) func(tea.Mouse) tea.MouseMsg {
	return func(m tea.Mouse) tea.MouseMsg { m.Button, m.Mod = b, mod; return tea.MouseWheelMsg(m) }
}

func (p *page) cursor() string {
	c, ok := p.m.Cursor()
	if !ok {
		return "none"
	}
	return c.Name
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

// sight returns what's in sight, such as "0s 1s".
func (p *page) sight() string {
	from, to := p.m.Sight()
	return fmt.Sprint(from.Round(ms), " ", to.Round(ms))
}

// request returns what a request did, with a query for each of its items, two that failed, and
// calls at the same time.
func request() []Span {
	spans := []Span{
		{Key: "get", Lane: "gateway", Name: "GET /checkout", Duration: 1000 * ms},
		{Key: "auth", Parent: "get", Lane: "auth", Name: "verify session", Start: 10 * ms, Duration: 60 * ms},
		{Key: "order", Parent: "get", Lane: "checkout", Name: "prepare order", Start: 80 * ms, Duration: 900 * ms},
		{Key: "cart", Parent: "order", Lane: "postgres", Name: "SELECT cart", Start: 90 * ms, Duration: 60 * ms},
		{Key: "stock", Parent: "order", Lane: "checkout", Name: "reserve stock", Start: 620 * ms, Duration: 130 * ms},
		{Key: "quote", Parent: "order", Lane: "checkout", Name: "quote shipping", Start: 630 * ms, Duration: 100 * ms},
		{Key: "pay", Parent: "order", Lane: "payments", Name: "create payment", Start: 760 * ms, Duration: 210 * ms},
		{Key: "try1", Parent: "pay", Lane: "payments", Name: "POST /intents", Start: 765 * ms, Duration: 90 * ms, Tone: style.Danger},
		{Key: "try2", Parent: "pay", Lane: "payments", Name: "POST /intents", Start: 875 * ms, Duration: 90 * ms},
		{Key: "late", Parent: "pay", Lane: "postgres", Name: "INSERT payment", Start: 966 * ms, Duration: 2 * ms, Tone: style.Danger},
	}
	for i := range 110 {
		k := fmt.Sprint("price", i)
		from := 160*ms + time.Duration(i)*4*ms
		spans = append(spans,
			Span{Key: k, Parent: "order", Lane: "pricing", Name: "price item", Start: from, Duration: 3800 * time.Microsecond},
			Span{Key: k + "q", Parent: k, Lane: "postgres", Name: "SELECT price", Start: from + 500*time.Microsecond, Duration: 3 * ms},
		)
	}
	return spans
}

// steps returns the steps of a build.
func steps() []Span {
	const s = time.Second
	return []Span{
		{Key: "ci", Lane: "ci", Name: "push to main", Duration: 300 * s},
		{Key: "lint", Parent: "ci", Lane: "lint", Name: "lint", Start: 2 * s, Duration: 60 * s},
		{Key: "vet", Parent: "lint", Name: "go vet", Start: 2 * s, Duration: 12 * s},
		{Key: "golangci", Parent: "lint", Name: "golangci-lint", Start: 14 * s, Duration: 48 * s},
		{Key: "test", Parent: "ci", Lane: "test", Name: "test", Start: 2 * s, Duration: 180 * s, Tone: style.Danger},
		{Key: "unit", Parent: "test", Name: "unit tests", Start: 2 * s, Duration: 70 * s},
		{Key: "race", Parent: "test", Name: "race detector", Start: 2 * s, Duration: 180 * s, Tone: style.Danger},
		{Key: "deploy", Parent: "ci", Lane: "deploy", Name: "deploy", Start: 185 * s, Duration: 115 * s},
		{Key: "push", Parent: "deploy", Name: "push image", Start: 185 * s, Duration: 4 * s},
		{Key: "roll", Parent: "deploy", Name: "roll out", Start: 189 * s, Duration: 111 * s},
	}
}

// many returns n spans, in a few lanes, each below one of those before it.
func many(n int) []Span {
	spans := make([]Span, n)
	for i := range spans {
		spans[i] = Span{
			Key: strconv.Itoa(i), Lane: fmt.Sprintf("service %d", i%12), Name: fmt.Sprintf("call %d", i%40),
			Start: time.Duration(i) * 10 * time.Microsecond, Duration: time.Duration(1+i*7%90) * 10 * time.Microsecond,
		}
		if i > 0 {
			spans[i].Parent = strconv.Itoa(i - 1 - i%7%i)
		}
	}
	return spans
}

// repeated returns a span with n of the same call in a row below it.
func repeated(n int) []Span {
	spans := []Span{{Key: "all", Name: "all", Duration: time.Duration(n) * ms}}
	for i := range n {
		spans = append(spans, Span{Key: strconv.Itoa(i), Parent: "all", Name: "same", Start: time.Duration(i) * ms, Duration: ms})
	}
	return spans
}
