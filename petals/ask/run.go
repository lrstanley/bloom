// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"context"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// screen is what a [program] shows: a question or work.
type screen interface {
	start(p *program) tea.Cmd
	update(p *program, msg tea.Msg) tea.Cmd
	layout(p *program, w, h int) bloom.Child
	// cancel ends the screen early, because of err.
	cancel(p *program, err error) tea.Cmd
}

// canceledMsg cancels what's on the screen, because of err.
type canceledMsg struct{ err error }

// program is the Bubble Tea program that shows a screen, below what's already in the
// terminal. In the end it clears the screen, and prints what's left of it.
type program struct {
	s      *Session
	screen screen
	ui     *bloom.Root
	focus  bloom.Focus
	w, h   int
	ctx    bloom.Context // of the last layout, to measure with
	method ansi.Method   // how the terminal measures text, as of then
	over   bool
	err    error
	left   string        // what's left of the screen
	send   func(tea.Msg) // sends the program a message, from any goroutine
}

func newProgram(s *Session, sc screen) *program {
	p := &program{s: s, screen: sc, send: func(tea.Msg) {}}
	p.ui = bloom.New(
		bloom.WithFocus(&p.focus), bloom.WithTheme(s.scope().Theme()), bloom.WithKeymap(s.lookup),
		bloom.WithFocusKeys(bloom.FocusKeyMap{}), // there's only one thing to focus
	)
	return p
}

// run shows sc until it ends, and returns its error.
func (s *Session) run(ctx context.Context, sc screen) error {
	p := newProgram(s, sc)
	opts := []tea.ProgramOption{
		tea.WithOutput(s.out), tea.WithColorProfile(s.profile()), tea.WithFilter(p.filter),
	}
	if isTerminal(s.in) {
		opts = append(opts, tea.WithInput(s.in))
	} else {
		opts = append(opts, tea.WithInput(nil))
	}
	tp := tea.NewProgram(p, opts...)
	p.send = tp.Send
	defer context.AfterFunc(ctx, func() { tp.Send(canceledMsg{context.Cause(ctx)}) })()
	if _, err := tp.Run(); err != nil {
		return err
	}
	return p.err
}

// filter has what would end the program from outside cancel the screen instead, so that
// it ends like it does with a key.
func (p *program) filter(_ tea.Model, msg tea.Msg) tea.Msg {
	switch msg.(type) {
	case tea.InterruptMsg, tea.QuitMsg:
		if !p.over {
			return canceledMsg{ErrCanceled}
		}
	}
	return msg
}

// cancels returns the keys that cancel the screen.
func (p *program) cancels() []key.Handler {
	cancel := func() tea.Cmd { return p.screen.cancel(p, ErrCanceled) }
	return []key.Handler{key.Do(p.s.keys.Cancel, cancel), key.Do(p.s.keys.Interrupt, cancel)}
}

// end leaves rows on the screen, and ends the program with err.
func (p *program) end(err error, rows ...bloom.Child) tea.Cmd {
	p.over, p.err = true, err
	p.left = p.s.renderBy(p.method, p.s.room(), rows...)
	return tea.Sequence(tea.Println(p.left), tea.Quit)
}

// Init implements [tea.Model].
func (p *program) Init() tea.Cmd { return p.screen.start(p) }

// Update implements [tea.Model].
func (p *program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if p.over {
		return p, nil
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.w, p.h = msg.Width, msg.Height
		if p.w <= 0 || p.h <= 0 { // the terminal doesn't say
			p.w, p.h = plainWidth, 24
		}
		p.s.cols = p.w
	case canceledMsg:
		return p, p.screen.cancel(p, msg.err)
	}
	cmd := p.ui.Update(msg)
	if p.over {
		return p, cmd
	}
	return p, tea.Batch(cmd, p.screen.update(p, msg))
}

// View implements [tea.Model].
func (p *program) View() tea.View {
	if p.over || p.w == 0 {
		return tea.NewView("")
	}
	w := min(p.w, max(p.s.st().Width, p.s.st().TimeWidth))
	screen := p.screen.layout(p, w, p.h)
	child := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		p.ctx, p.method = ctx, ctx.WidthMethod()
		return screen
	})
	v := p.ui.ViewSize(w, min(p.ctx.Measure(w, 0, screen).H, p.h), child)
	v.MouseMode = tea.MouseModeNone
	return v
}
