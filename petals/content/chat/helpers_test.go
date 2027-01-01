// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/media/picture"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

type terminal struct {
	theme   *style.Theme
	profile colorprofile.Profile
}

// terminals returns a terminal with true color, one with 16 colors, and one without any.
// Nothing moves on them.
func terminals() map[string]terminal {
	still := style.WithMotion(anim.Off)
	return map[string]terminal{
		"truecolor": {style.New(truecolor(), still), colorprofile.TrueColor},
		"16":        {style.New(style.Derive(style.Colors{}, style.Depth16), still), colorprofile.ANSI},
		"nocolor":   {style.New(style.Derive(style.Colors{}, style.DepthNone), still), colorprofile.ASCII},
	}
}

func truecolor() style.Palette {
	return style.Derive(style.Colors{
		Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		ANSI: [16]color.Color{
			style.Red: lipgloss.Color("#f7768e"), style.Green: lipgloss.Color("#9ece6a"),
			style.Yellow: lipgloss.Color("#e0af68"), style.Blue: lipgloss.Color("#7aa2f7"),
			style.Magenta: lipgloss.Color("#bb9af7"), style.Cyan: lipgloss.Color("#7dcfff"),
		},
	}, style.DepthTrue)
}

// noon is when the conversations of the tests are.
var noon = time.Date(2026, 3, 9, 12, 41, 0, 0, time.UTC)

const oldServer = `package server

import "context"

func (s *Server) Shutdown(ctx context.Context) error {
	s.cancel()
	return s.http.Shutdown(ctx)
}
`

const newServer = `package server

import "context"

func (s *Server) Shutdown(ctx context.Context) error {
	err := s.http.Shutdown(ctx)
	s.cancel()
	s.workers.Wait()
	return err
}
`

func patched() []diff.File {
	return []diff.File{diff.Compare("server/server.go", "server/server.go", oldServer, newServer)}
}

func lines(what string, n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(what + " " + strconv.Itoa(i+1) + "\n")
	}
	return b.String()
}

// session is a conversation with one of everything.
func session() []Message {
	return []Message{
		{Role: System, Time: noon, Parts: []Part{Text("You're in ~/src/flaky-shutdown.")}},
		{Role: User, Time: noon, Parts: []Part{Text("TestShutdown is flaky in CI. Find out why, and fix it without making it slower.\n\nIt began last week.")}},
		{Role: Assistant, Name: "claude", Time: noon.Add(time.Minute), Parts: []Part{
			Reasoning{"The test fails now and then, so it's likely a race.\nI'll look at how the server stops.", 4200 * time.Millisecond},
			Tool{Kind: Read, Name: "Read", Arg: "server/server.go", Output: oldServer, File: "server/server.go", Line: 38, Took: 100 * time.Millisecond},
			Tool{Kind: Search, Name: "Grep", Arg: "s.cancel", Output: "server/server.go:6\nserver/worker.go:12", Took: 30 * time.Millisecond},
			Tool{Kind: Run, Name: "Bash", Arg: "go test -race -count=20 ./server", Status: Failed, Note: "3 failed", Output: lines("--- FAIL: TestShutdown", 30), Took: 12 * time.Second},
			Text("The workers are canceled before the last request is done. I'll have `Shutdown` wait for it first."),
			Tool{Kind: Edit, Name: "Edit", Arg: "server/server.go", Diff: patched(), Took: 20 * time.Millisecond},
			Tool{Kind: Run, Name: "Bash", Arg: "for i in 1 2 3; do\n\tgo test -race -count=20 ./server\ndone", Output: "ok  \tserver\t1.2s\nok  \tserver\t1.1s\nok  \tserver\t1.2s", Took: 4 * time.Second},
			Notice{"Conversation compacted", style.Neutral},
			Text("It's fixed: 60 runs, and none failed."),
		}},
		{Role: User, Time: noon.Add(5 * time.Minute), Parts: []Part{Text("Thanks!"), Image{picture.New(image.NewRGBA(image.Rect(0, 0, 90, 54))).Alt("a cat")}}},
	}
}

// plainOptions has nothing that a window of the conversation draws in another way than all of
// it.
func plainOptions() Options {
	o := DefaultOptions()
	o.Edges, o.Effects, o.Scrollbar = false, Still, false
	return o
}

// app is a program with only a conversation.
type app struct {
	t      testing.TB
	ui     *bloom.Root
	m      *Model
	w, h   int
	now    time.Time
	copied []string
	around int // how many rows there are above and below the conversation
}

func newApp(t testing.TB, w, h int) *app {
	t.Helper()
	a := &app{t: t, w: w, h: h, m: New().SetID("c"), now: noon}
	a.m.now = func() time.Time { return a.now }
	a.m.SetOptions(plainOptions()).OnCopy(func(s string) tea.Cmd { a.copied = append(a.copied, s); return nil })
	a.ui = bloom.New(bloom.WithTheme(terminals()["nocolor"].theme))
	a.ui.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return a
}

// rows draws the program, and returns what's on each row.
func (a *app) rows() []string {
	var page bloom.Child = a.m
	if a.around > 0 {
		page = bloom.Column(bloom.Fixed(a.around, nil), bloom.Fill(a.m), bloom.Fixed(a.around, nil))
	}
	out := strings.Split(ansi.Strip(a.ui.Render(a.w, a.h, page)), "\n")
	for i := range out {
		out[i] = strings.TrimRight(strings.ReplaceAll(out[i], "\u00a0", " "), " ")
	}
	return out
}

func (a *app) draw() string { return strings.Join(a.rows(), "\n") }

// all returns every row of the conversation.
func (a *app) all() []string {
	n := 0
	for u := range a.m.units {
		n += a.m.rows(u)
	}
	h := a.h
	a.h = n
	out := a.rows()
	a.h = h
	return out
}

func (a *app) send(msg tea.Msg) {
	a.t.Helper()
	a.ui.Update(msg)
	a.m.Update(msg, a.ui.Frame())
	a.rows()
}

var keys = map[string]tea.KeyPressMsg{
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown},
	"home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd}, "pgup": {Code: tea.KeyPgUp}, "pgdown": {Code: tea.KeyPgDown},
}

func (a *app) press(ks ...string) {
	a.t.Helper()
	for _, k := range ks {
		msg, ok := keys[k]
		if !ok {
			r, _ := utf8.DecodeRuneInString(k)
			msg = tea.KeyPressMsg{Code: r, Text: k}
		}
		a.send(msg)
	}
}

// at returns where the first s on screen is.
func (a *app) at(s string) tea.Mouse {
	a.t.Helper()
	for y, l := range a.rows() {
		if before, _, ok := strings.Cut(l, s); ok {
			return tea.Mouse{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft}
		}
	}
	a.t.Fatalf("there's no %q on screen:\n%s", s, a.draw())
	return tea.Mouse{}
}

func (a *app) click(s string) {
	a.t.Helper()
	at := a.at(s)
	a.send(tea.MouseMotionMsg{X: at.X, Y: at.Y})
	a.send(tea.MouseClickMsg(at))
	a.send(tea.MouseReleaseMsg(at))
}

// has fails the test unless each of want is on screen.
func (a *app) has(want ...string) {
	a.t.Helper()
	s := a.draw()
	for _, w := range want {
		if !strings.Contains(s, w) {
			a.t.Errorf("there's no %q on screen:\n%s", w, s)
		}
	}
}

func (a *app) hasNot(no ...string) {
	a.t.Helper()
	s := a.draw()
	for _, w := range no {
		if strings.Contains(s, w) {
			a.t.Errorf("there's %q on screen:\n%s", w, s)
		}
	}
}

func eq[T comparable](t testing.TB, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}
