// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"bytes"
	"errors"
	"io"
	"os"
	"runtime"
	"sync"

	"bloomfx.dev/petals/internal/pty"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

// windows is whether this is Windows.
const windows = runtime.GOOS == "windows"

// teaFPS is how often a program of [Tea] draws at most. It's the most that Bubble Tea allows,
// and what's shown of it is up to [View.FPS].
const teaFPS = 120

// Tea returns a [Program] that runs a Bubble Tea model inside this process. model makes the
// one for each start. The program has its own event loop, so a model that takes long to update
// doesn't hold up the one around it, nor the other way around.
//
// When the theme around it changes, the model gets the new colors as a [tea.ForegroundColorMsg]
// and a [tea.BackgroundColorMsg], as if it had asked for them.
//
// It has its own messages too. To have it tell the program around it something, give the
// model a channel, or a function that calls [tea.Program.Send].
//
// If the model has a method Close, without a result or with an error, it's called once the
// program has ended. It's for a model with programs in terminals of its own, for example.
//
// What a model does to the process, it does to this one: it must not call [os.Exit], or write
// to [os.Stdout]. With [tea.ExecProcess], it would give away the terminal of the program
// around it, so use [Exec] in a terminal for that. It can't be suspended.
func Tea(model func() tea.Model, opts ...tea.ProgramOption) Program {
	return ProgramFunc(func(cols, rows int) (Session, error) {
		s := &teaSession{ended: make(chan struct{}), news: make(chan struct{}, 1)}
		in, typed := io.Pipe()
		shown, out := io.Pipe()
		s.Reader, s.Writer, s.pipes = shown, typed, []io.Closer{in, typed, shown, out}

		all := append([]tea.ProgramOption{
			tea.WithInput(in), tea.WithOutput(newlines(out)), tea.WithWindowSize(cols, rows),
			tea.WithEnvironment(pty.Env(os.Environ())), tea.WithColorProfile(colorprofile.TrueColor),
			tea.WithFPS(teaFPS), tea.WithoutSignalHandler(),
			tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg {
				if _, ok := msg.(tea.SuspendMsg); ok {
					return nil // it would suspend the process
				}
				return msg
			}),
		}, opts...)
		s.p = tea.NewProgram(model(), all...)
		go s.run(out)
		go s.tell()
		return s, nil
	})
}

// teaSession is a [Session] of [Tea].
type teaSession struct {
	io.Reader
	io.Writer

	p     *tea.Program
	pipes []io.Closer
	err   error         // what the program returned, set before ended is closed
	ended chan struct{} // closed once it has

	mu     sync.Mutex
	size   *tea.WindowSizeMsg // these two are nil once it was told
	colors *Colors
	news   chan struct{} // has an element if one of them isn't
}

func (s *teaSession) run(out *io.PipeWriter) {
	defer close(s.ended)
	m, err := s.p.Run()
	switch m := m.(type) {
	case interface{ Close() }:
		m.Close()
	case io.Closer:
		_ = m.Close()
	}
	s.err = err
	_ = out.Close() // after what it wrote last is read
}

// tell tells the program what's new. It isn't done by Resize and Colors, because the program only
// takes a message once it's done with the one before.
func (s *teaSession) tell() {
	for {
		select {
		case <-s.ended:
			return
		case <-s.news:
		}
		s.mu.Lock()
		size, colors := s.size, s.colors
		s.size, s.colors = nil, nil
		s.mu.Unlock()
		if size != nil {
			s.p.Send(*size)
		}
		if colors != nil {
			s.p.Send(tea.ForegroundColorMsg{Color: colors.Foreground})
			s.p.Send(tea.BackgroundColorMsg{Color: colors.Background})
		}
	}
}

// Resize implements [Session].
func (s *teaSession) Resize(cols, rows int) error {
	s.mu.Lock()
	s.size = &tea.WindowSizeMsg{Width: cols, Height: rows}
	s.mu.Unlock()
	signal(s.news)
	return nil
}

// Colors implements [Colored].
func (s *teaSession) Colors(c Colors) {
	s.mu.Lock()
	s.colors = &c
	s.mu.Unlock()
	signal(s.news)
}

// Wait implements [Session].
func (s *teaSession) Wait() Exit {
	<-s.ended
	switch {
	case s.err == nil:
		return Exit{}
	case errors.Is(s.err, tea.ErrInterrupted):
		return Exit{Code: 130} // as of ctrl+c
	}
	return Exit{Code: 1, Err: s.err}
}

// Close implements [Session].
func (s *teaSession) Close() error {
	for _, p := range s.pipes { // first, as killing it can wait for what it's writing
		_ = p.Close()
	}
	go s.p.Kill()
	return nil
}

// panicked reports whether err is of a model that panicked. Bubble Tea has then written that to
// the terminal of the process.
func panicked(err error) bool { return errors.Is(err, tea.ErrProgramPanic) }

// newlines returns a writer that has each line start in the first column, as a terminal's driver
// does. Bubble Tea counts on that if it has no terminal, but not on Windows.
func newlines(w io.Writer) io.Writer {
	if windows {
		return w
	}
	return writerFunc(func(p []byte) (int, error) {
		if _, err := w.Write(bytes.ReplaceAll(p, []byte("\n"), []byte("\r\n"))); err != nil {
			return 0, err
		}
		return len(p), nil
	})
}

type writerFunc func([]byte) (int, error)

func (fn writerFunc) Write(p []byte) (int, error) { return fn(p) }
