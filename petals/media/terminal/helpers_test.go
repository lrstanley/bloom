// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal_test

import (
	"errors"
	"fmt"
	"image"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/media/terminal/ghostty"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// fake is a program that does what the test says. Each start makes a new one.
type fake struct {
	mu     sync.Mutex
	starts int
	now    *session
}

type session struct {
	*io.PipeReader

	out   *io.PipeWriter
	mu    sync.Mutex
	typed strings.Builder
	sizes []image.Point
	exit  chan terminal.Exit
	once  sync.Once
	gone  bool
}

func (f *fake) Start(cols, rows int) (terminal.Session, error) {
	s := &session{exit: make(chan terminal.Exit, 1), sizes: []image.Point{{X: cols, Y: rows}}}
	s.PipeReader, s.out = io.Pipe()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	f.now = s
	return s, nil
}

// count returns how often it was started.
func (f *fake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.starts
}

func (s *session) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.typed.Write(p)
}

func (s *session) Resize(cols, rows int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sizes = append(s.sizes, image.Pt(cols, rows))
	return nil
}

// resized returns the sizes it had, from the first on.
func (s *session) resized() []image.Point {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sizes)
}

func (s *session) Wait() terminal.Exit { return <-s.exit }

func (s *session) closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gone
}

func (s *session) end(e terminal.Exit) {
	s.once.Do(func() {
		s.exit <- e
		_ = s.out.Close()
	})
}

func (s *session) Close() error {
	s.end(terminal.Exit{Code: 129})
	_ = s.PipeReader.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gone = true
	return nil
}

type screen struct {
	theme   *style.Theme
	profile colorprofile.Profile
}

// screens returns a terminal with true color, a light one, and those with 256 colors, 16 and
// none.
func screens() map[string]screen {
	page := func(d style.Depth, bg, fg string, cs ...string) *style.Theme {
		c := style.Colors{Bg: lipgloss.Color(bg), Fg: lipgloss.Color(fg), Paint: true}
		for i, s := range []style.Slot{style.Red, style.Green, style.Yellow, style.Blue, style.Magenta, style.Cyan} {
			c.ANSI[s] = lipgloss.Color(cs[i])
		}
		return style.New(style.Derive(c, d), style.WithMotion(anim.Off))
	}
	night := []string{"#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff"}
	return map[string]screen{
		"truecolor": {page(style.DepthTrue, "#1a1b26", "#c0caf5", night...), colorprofile.TrueColor},
		"light":     {page(style.DepthTrue, "#fafafa", "#202020", "#c62828", "#2e7d32", "#b26a00", "#1565c0", "#7b1fa2", "#00838f"), colorprofile.TrueColor},
		"256":       {page(style.Depth256, "#1a1b26", "#c0caf5", night...), colorprofile.ANSI256},
		"16":        {style.New(style.Derive(style.Colors{}, style.Depth16), style.WithMotion(anim.Off)), colorprofile.ANSI},
		"nocolor":   {style.New(style.Derive(style.Colors{}, style.DepthNone), style.WithMotion(anim.Off)), colorprofile.ASCII},
	}
}

// page is a program that shows a view.
type page struct {
	t     *testing.T
	ui    *bloom.Root
	v     *terminal.View
	fake  *fake
	focus bloom.Focus
	w, h  int
	msgs  chan tea.Msg // what commands returned
	got   []tea.Msg    // those that the program could be interested in
	clip  []string
	view  tea.View
	marks int
}

func newPage(t *testing.T, s screen, w, h int, program terminal.Program) *page {
	t.Helper()
	p := &page{t: t, w: w, h: h, msgs: make(chan tea.Msg, 1000)}
	if program == nil {
		p.fake = &fake{}
		program = p.fake
	}
	p.v = terminal.New(ghostty.New, program).FPS(1000)
	p.ui = bloom.New(bloom.WithTheme(s.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: s.profile})
	p.v.FocusFrom(&p.focus).OnCopy(func(s string) tea.Cmd { p.clip = append(p.clip, s); return nil })
	p.focus.Set(p.v.ID())
	t.Cleanup(p.v.Close)
	return p
}

// plain returns a page of 40 by 10 cells whose program has started.
func plain(t *testing.T) *page {
	t.Helper()
	p := newPage(t, screens()["nocolor"], 40, 10, nil)
	p.start()
	return p
}

func (p *page) start() {
	p.t.Helper()
	p.run(p.v.Start())
	p.draw()
	if p.fake != nil {
		p.until("the program to start", func() bool { return p.session() != nil })
	}
}

func (p *page) session() *session {
	p.fake.mu.Lock()
	defer p.fake.mu.Unlock()
	return p.fake.now
}

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	p.view = p.ui.View(p.v)
	return p.view.Content
}

// run runs a command as Bubble Tea does.
func (p *page) run(cmd tea.Cmd) {
	if cmd != nil {
		go func() { p.msgs <- cmd() }()
	}
}

func (p *page) take(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
		return
	case tea.BatchMsg:
		for _, cmd := range msg {
			p.run(cmd)
		}
		return
	}
	if seq := fmt.Sprintf("%T", msg); seq == "tea.sequenceMsg" {
		for _, cmd := range sequence(msg) {
			if cmd != nil {
				p.take(cmd())
			}
		}
		return
	}
	if name := fmt.Sprintf("%T", msg); strings.HasPrefix(name, "terminal.") && strings.ToUpper(name[9:10]) == name[9:10] {
		p.got = append(p.got, msg)
	}
	p.run(p.ui.Update(msg))
	own, _ := p.v.Update(msg, p.ui.Frame())
	p.run(own)
}

// until handles messages, and draws after each, until ok is true.
func (p *page) until(what string, ok func() bool) {
	p.t.Helper()
	end := time.After(10 * time.Second)
	for !ok() {
		select {
		case msg := <-p.msgs:
			p.take(msg)
			p.draw()
		case <-time.After(5 * time.Millisecond): // for what happens without a message
		case <-end:
			p.t.Fatalf("waited too long for %s, at\n%s", what, strings.Join(p.rows(), "\n"))
		}
	}
}

func (p *page) rows() []string {
	lines := strings.Split(ansi.Strip(p.view.Content), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return lines
}

func (p *page) has(s string) bool { return strings.Contains(strings.Join(p.rows(), "\n"), s) }

// shows waits until the screen has each of texts.
func (p *page) shows(texts ...string) {
	p.t.Helper()
	for _, s := range texts {
		p.until(fmt.Sprintf("%q", s), func() bool { return p.has(s) })
	}
}

// hides waits until the screen has none of texts.
func (p *page) hides(texts ...string) {
	p.t.Helper()
	for _, s := range texts {
		p.until(fmt.Sprintf("%q to be gone", s), func() bool { return !p.has(s) })
	}
}

// write has the program write s, and waits until it's shown.
func (p *page) write(s string) {
	p.t.Helper()
	p.marks++
	title, want := p.v.State().Title, strconv.Itoa(p.marks)
	if _, err := io.WriteString(p.session().out, s+"\x1b]2;"+want+"\x1b\\"); err != nil {
		p.t.Fatal(err)
	}
	p.until("what was written", func() bool { return p.v.State().Title == want })
	_, _ = io.WriteString(p.session().out, "\x1b]2;"+title+"\x1b\\")
	p.until("the title", func() bool { return p.v.State().Title == title })
}

// title has the program set its title.
func (p *page) title(s string) {
	p.t.Helper()
	_, _ = io.WriteString(p.session().out, "\x1b]2;"+s+"\x1b\\")
	p.until("the title", func() bool { return p.v.State().Title == s })
}

// typed waits until the program was sent want since the last time.
func (p *page) typed(want string) {
	p.t.Helper()
	s := p.session()
	var got string
	for range 1000 {
		s.mu.Lock()
		got = s.typed.String()
		s.mu.Unlock()
		if got == want && want != "" {
			break
		}
		time.Sleep(time.Millisecond)
		if want == "" || len(got) > len(want) {
			break
		}
	}
	s.mu.Lock()
	s.typed.Reset()
	s.mu.Unlock()
	if got != want {
		p.t.Fatalf("the program was sent %q, want %q", got, want)
	}
}

func (p *page) press(keys ...string) {
	p.t.Helper()
	for _, k := range keys {
		strokes, err := key.Parse(k)
		if err != nil {
			p.t.Fatal(err)
		}
		p.take(strokes[0].Msg())
		p.draw()
	}
}

func (p *page) mouse(msgs ...tea.MouseMsg) {
	for _, msg := range msgs {
		if cmd := p.view.OnMouse(msg); cmd != nil {
			p.take(cmd())
		}
		p.draw()
	}
}

func left(x, y int) tea.Mouse { return tea.Mouse{X: x, Y: y, Button: tea.MouseLeft} }

func (p *page) click(x, y int) {
	p.mouse(tea.MouseClickMsg(left(x, y)), tea.MouseReleaseMsg(left(x, y)))
}

func (p *page) drag(x, y, toX, toY int) {
	p.mouse(tea.MouseClickMsg(left(x, y)), tea.MouseMotionMsg(left(toX, toY)), tea.MouseReleaseMsg(left(toX, toY)))
}

// last waits for a message of a type, and removes those up to it.
func last[T tea.Msg](p *page) T {
	p.t.Helper()
	var out T
	p.until(fmt.Sprintf("a %T", out), func() bool {
		i := slices.IndexFunc(p.got, func(msg tea.Msg) bool { _, ok := msg.(T); return ok })
		if i < 0 {
			return false
		}
		out, _ = p.got[i].(T)
		p.got = p.got[i+1:]
		return true
	})
	return out
}

var errNot = errors.New("no such program")

var engine = ghostty.New
