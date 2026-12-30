// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

const text = "text" // the ID of the viewport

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
				style.Red: lipgloss.Color("#f7768e"), style.Yellow: lipgloss.Color("#e0af68"),
				style.Blue: lipgloss.Color("#7aa2f7"), style.Magenta: lipgloss.Color("#bb9af7"),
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

// page is a program with a map beside its text.
type page struct {
	ui     *bloom.Root
	buf    *bloom.Buffer
	pos    bloom.ViewportPos
	m      *Map
	wrap   bool
	follow bool
	focus  bloom.Focus
	w, h   int
	got    []MarkMsg
}

func newPage(tm terminal, w, h int, lines ...string) *page {
	p := &page{buf: &bloom.Buffer{}, w: w, h: h}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.buf.SetLines(lines...)
	p.m = New(p.buf, text, &p.pos).OnMark(func(msg MarkMsg) tea.Cmd { p.got = append(p.got, msg); return nil })
	return p
}

func (p *page) layout() bloom.Child {
	v := bloom.Viewport(p.buf).ID(text).At(p.pos)
	if p.wrap {
		v = v.Wrap(bloom.WrapChars)
	}
	if p.follow {
		v = v.Follow()
	}
	return bloom.Row(bloom.Fill(v), bloom.Auto(p.m))
}

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.layout()).Content
}

// mouse sends an event at a cell of the map, and draws the next frame.
func (p *page) mouse(t *testing.T, y int, last bool, ev func(tea.Mouse) tea.MouseMsg) {
	t.Helper()
	r, ok := p.ui.Frame().Rect(p.m.ID())
	if !ok {
		t.Fatal("the map isn't in the frame")
	}
	x := r.Min.X
	if last {
		x = r.Max.X - 1
	}
	v := p.ui.View(p.layout())
	v.OnMouse(ev(tea.Mouse{X: x, Y: r.Min.Y + y, Button: tea.MouseLeft}))
	p.draw()
}

func down1(m tea.Mouse) tea.MouseMsg  { return tea.MouseClickMsg(m) }
func moveTo(m tea.Mouse) tea.MouseMsg { return tea.MouseMotionMsg(m) }
func up(m tea.Mouse) tea.MouseMsg     { return tea.MouseReleaseMsg(m) }

// bar returns the rows that have the bar in them.
func bar(s string) (rows []int) {
	for y, l := range strings.Split(ansi.Strip(s), "\n") {
		if strings.ContainsAny(l, "┃█") {
			rows = append(rows, y)
		}
	}
	return rows
}

// code returns n lines that look like code, with functions of ten lines.
func code(n int) []string {
	fn := []string{
		"func (s *Server) handle(w http.ResponseWriter, r *http.Request) {", "\tuser, err := s.auth(r)",
		"\tif err != nil {", "\t\thttp.Error(w, err.Error(), http.StatusUnauthorized)", "\t\treturn", "\t}",
		"\tfor _, o := range user.Orders {", "\t\tfmt.Fprintln(w, o)", "\t}", "}", "",
	}
	out := make([]string, n)
	for i := range out {
		out[i] = fn[i%len(fn)]
	}
	return out
}

func numbered(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("line %d", i)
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

func every(n, of int) (lines []int) {
	for i := of - 1; i < n; i += of {
		lines = append(lines, i)
	}
	return slices.Clip(lines)
}
