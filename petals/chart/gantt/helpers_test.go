// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"fmt"
	"image/color"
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

	moved       []string
	activated   []string
	rescheduled []RescheduleMsg
	scaled      []Scale
}

func newPage(tm terminal, w, h int, tasks ...Task) *page {
	p := &page{w: w, h: h}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.m = New(tasks...).FocusFrom(&p.focus).Movable(true).
		Clock(func() time.Time { return time.Date(2026, time.March, 29, 12, 0, 0, 0, time.UTC) }).
		OnMove(func(e MoveMsg) tea.Cmd { p.moved = append(p.moved, e.Text); return nil }).
		OnActivate(func(e ActivateMsg) tea.Cmd { p.activated = append(p.activated, e.Text); return nil }).
		OnReschedule(func(e RescheduleMsg) tea.Cmd { p.rescheduled = append(p.rescheduled, e); return nil }).
		OnScale(func(e ScaleMsg) tea.Cmd { p.scaled = append(p.scaled, e.Scale); return nil })
	p.m.Focus()
	return p
}

func dark(w, h int, tasks ...Task) *page { return newPage(terminals()["truecolor"], w, h, tasks...) }

// bare is a page without colors, where the parts of a bar are told apart by their glyphs.
func bare(w, h int, tasks ...Task) *page { return newPage(terminals()["nocolor"], w, h, tasks...) }

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.m).Content
}

// key presses keys, such as "shift+left", and draws a frame after each.
func (p *page) key(keys ...string) {
	codes := map[string]rune{
		"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown,
		"home": tea.KeyHome, "end": tea.KeyEnd, "enter": tea.KeyEnter, "esc": tea.KeyEscape,
	}
	for _, k := range keys {
		var mod tea.KeyMod
		if s, ok := strings.CutPrefix(k, "shift+"); ok {
			k, mod = s, tea.ModShift
		}
		if s, ok := strings.CutPrefix(k, "alt+"); ok {
			k, mod = s, tea.ModAlt
		}
		msg := tea.KeyPressMsg{Text: k, Code: rune(k[0]), Mod: mod}
		if c, ok := codes[k]; ok {
			msg = tea.KeyPressMsg{Code: c, Mod: mod}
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

// drag drags from one cell to another in the same line, a cell at a time.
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
	t, ok := p.m.Cursor()
	if !ok {
		return "none"
	}
	return t.Text
}

// dates returns the days that a task is drawn at, such as "03-04 03-10".
func (p *page) dates(t *testing.T, k string) string {
	t.Helper()
	i, ok := p.m.index[k]
	if !ok {
		t.Fatalf("there's no task %q", k)
	}
	r := p.m.tasks[i].Days()
	return r.From.Format("01-02") + " " + r.To.Format("01-02")
}

func day(month time.Month, d int) datetime.Date { return datetime.NewDate(2026, month, d) }

// roadmap returns the tasks of a release.
func roadmap() []Task {
	return []Task{
		{Key: "auth", Text: "Auth rewrite", Start: day(time.March, 3), End: day(time.March, 23), Progress: 1, Tone: style.Success},
		{Key: "billing", Text: "Billing API", Start: day(time.March, 27), End: day(time.April, 16), Progress: 0.2, After: []string{"auth"}},
		{Key: "schema", Text: "Schema migration", Start: day(time.March, 9), End: day(time.March, 31), Progress: 0.9, Tone: style.Info},
		{Key: "limiter", Text: "Rate limiter", Start: day(time.April, 4), End: day(time.April, 19), Tone: style.Info, After: []string{"schema"}},
		{Key: "docs", Text: "Docs & examples", Start: day(time.April, 12), End: day(time.April, 30), Tone: style.Warning},
		{Key: "beta", Text: "Beta launch", Start: day(time.April, 28), Milestone: true, Tone: style.Warning, After: []string{"limiter"}},
		{Key: "load", Text: "Load test", Start: day(time.April, 22), End: day(time.May, 6)},
		{Key: "ga", Text: "General availability", Start: day(time.May, 9), Milestone: true, Tone: style.Danger, After: []string{"load"}},
	}
}

// grouped is the roadmap, in groups.
func grouped() []Task {
	tasks := roadmap()
	for i, g := range []string{"Platform", "Platform", "Data", "Platform", "Launch", "Launch", "Data", "Launch"} {
		tasks[i].Group = g
	}
	return tasks
}

// many returns n tasks, each of which waits for one a few rows before it.
func many(n int) []Task {
	tasks := make([]Task, n)
	for i := range tasks {
		from := day(time.January, 1).AddDays(i % 200)
		tasks[i] = Task{
			Text: fmt.Sprintf("Task %d", i), Group: fmt.Sprintf("Group %d", i/50),
			Start: from, End: from.AddDays(5 + i%17), Progress: float64(i%5) / 4,
		}
		if i > 3 {
			tasks[i].After = []string{fmt.Sprintf("Task %d", i-3)}
		}
	}
	return tasks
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

// left and top return where the bars start on screen.
func (p *page) left() int { return p.m.paint.lead + p.m.paint.side() }
func (p *page) top() int  { return p.m.paint.head + p.m.paint.rule }

// at returns the cell of a task's bar on screen, n after its first, or with -1, its last.
func (p *page) at(k string, n int) (x, y int) {
	p.draw()
	e := &p.m.tasks[p.m.index[k]]
	from, to := p.m.paint.bar(e)
	if n < 0 {
		from = to
	}
	return p.left() + from + n, p.top() + e.line
}
