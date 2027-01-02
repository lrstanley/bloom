// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"errors"
	"io"
	"os"
	"strings"
	"sync"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

var (
	// ErrCanceled is returned if the user left a question, or stopped the work, with
	// esc or ctrl+c, or by interrupting the program.
	ErrCanceled = errors.New("canceled")
	// ErrNoAnswer is returned for a question that has no default, when there's no one
	// to ask. The error that wraps it names the question.
	ErrNoAnswer = errors.New("there's no one to ask, and it has no default")
	// ErrBusy is returned if a question is asked, or work started, while another of
	// the same session is on the screen.
	ErrBusy = errors.New("ask: another question or piece of work is on the screen")
)

// Session asks questions and shows work, one at a time, all in the same look. Make
// one with [New].
type Session struct {
	out    io.Writer
	in     io.Reader
	theme  *style.Theme
	styles styled.Styles[Styles]
	look   Look
	labels int // the width of the column of labels, or 0 for that of the styles
	keys   KeyMap
	lookup key.Lookup
	alone  bool

	mu   sync.Mutex // held while something is on the screen
	last kind       // what was drawn last
	cols int        // how wide the terminal was last

	colors colorprofile.Profile // the colors of out, or Unknown until they're needed
	tty    bool                 // out is taken to be a terminal, for tests
}

// kind is a kind of thing that a session draws. There's a gap between two kinds.
type kind uint8

const (
	nothing kind = iota
	asked
	worked
	lined
	ended
)

// plainWidth is how wide the terminal is taken to be until it's known.
const plainWidth = 80

// New returns a session that draws to stderr and reads from stdin, in the look
// [Columns].
func New() *Session {
	s := &Session{out: os.Stderr, in: os.Stdin, keys: DefaultKeyMap(), cols: plainWidth}
	s.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, s.look) }).
		Finish(func(st Styles, _ style.Scope) Styles {
			if s.labels > 0 {
				st.LabelWidth = s.labels
			}
			return st
		})
	return s
}

// Output sets where the session draws. The default is [os.Stderr], so that what the
// program writes to stdout can be piped. If it isn't a terminal, what's drawn is
// plain lines.
func (s *Session) Output(w io.Writer) *Session { s.out, s.colors = w, colorprofile.Unknown; return s }

// Input sets where the answers are typed. The default is [os.Stdin]. If it isn't a
// terminal, nothing is asked (see [Session.Unattended]).
func (s *Session) Input(r io.Reader) *Session { s.in = r; return s }

// Unattended sets whether the session asks nothing, for a flag such as --yes. Each
// question is then answered with its default, or returns [ErrNoAnswer] if it has
// none. A session without a terminal to ask in is always unattended.
func (s *Session) Unattended(on bool) *Session { s.alone = on; return s }

// Theme sets the theme that everything is drawn with. The default uses the
// terminal's own 16 colors, or none if the terminal or NO_COLOR says so.
func (s *Session) Theme(t *style.Theme) *Session { s.theme = t; return s }

// Look sets how everything is laid out. The default is [Columns].
func (s *Session) Look(l Look) *Session { s.look = l; s.styles.Reset(); return s }

// LabelWidth sets how wide the column of labels is in [Columns], in place of
// [Styles.LabelWidth].
func (s *Session) LabelWidth(cells int) *Session {
	s.labels = max(cells, 0)
	s.styles.Refresh()
	return s
}

// Styles sets how the session looks, whatever the theme. It replaces the styles that
// [Session.Look] makes.
func (s *Session) Styles(st Styles) *Session { s.styles.Set(st); return s }

// StylesFunc sets fn to return the session's styles for drawing on a scope of the
// theme, in place of those that [Session.Look] makes.
func (s *Session) StylesFunc(fn func(sc style.Scope) Styles) *Session { s.styles.Func(fn); return s }

// KeyMap sets the keys of the questions and the work.
func (s *Session) KeyMap(km KeyMap) *Session { s.keys = km; return s }

// Rebind takes the keys from lk, such as the user's keymap, by the IDs of their
// bindings. That includes the keys of the controls that answer a question.
func (s *Session) Rebind(lk key.Lookup) *Session { s.lookup = lk; return s }

// Title writes a title, such as the name of the program, above what comes next.
//
// It does nothing while a question or work is on the screen, and so do
// [Session.Line] and [Session.End]. Work has [Work.Print] instead.
func (s *Session) Title(text string) {
	s.write(lined, text, func(st *Styles) bloom.Child { return st.text(text, st.RailStart, st.Title) })
}

// Line writes a label with a value beside it, such as the address of what was just
// deployed.
func (s *Session) Line(label, value string) {
	s.write(lined, value, func(st *Styles) bloom.Child {
		return st.pair(nil, bloom.Text(label).Style(st.Name), bloom.Text(value).Style(st.Value), s.room())
	})
}

// End writes a last line, such as how long everything took. It can have styles of its
// own. In the look [Guide], it also ends the guide.
func (s *Session) End(text string) {
	s.write(ended, text, func(st *Styles) bloom.Child { return st.text(text, st.RailEnd, st.End) })
}

// write draws what fn returns for a text, unless something else is on the screen.
func (s *Session) write(k kind, text string, fn func(st *Styles) bloom.Child) {
	if !s.mu.TryLock() {
		return
	}
	defer s.mu.Unlock()
	s.space(k)
	w := s.room()
	for word := range strings.FieldsSeq(text) {
		if ansi.WcWidth.StringWidth(word) > s.cols-s.st().LabelWidth {
			w = 0 // the terminal wraps a long address in a way that it can be clicked
		}
	}
	s.print(s.render(w, fn(s.st())))
}

// space draws the gap before something of kind k.
func (s *Session) space(k kind) {
	st := s.st()
	n := st.Gap
	if s.last != k {
		n = max(n, st.GroupGap)
	}
	if s.last != nothing && n > 0 {
		s.print(s.render(0, st.gap(n)))
	}
	if s.last = k; k == ended {
		s.last = nothing
	}
}

// print writes text, and ends its last line. There's nobody to tell if that fails.
func (s *Session) print(text string) { _, _ = io.WriteString(s.out, text+"\n") }

// render draws children under each other, w cells wide, or each as wide as it is if w is 0.
// The text can be written to the output, and has no spaces at the ends of its lines. Each
// child is drawn by itself, so that a wide one doesn't take room in the others' rows: what
// work printed can have many lines, and a few that are very long.
//
// It's for when no program runs. Bubble Tea turns off grapheme clustering in the terminal
// as one ends, so the text is measured with [ansi.WcWidth].
func (s *Session) render(w int, children ...bloom.Child) string {
	return s.renderBy(ansi.WcWidth, w, children...)
}

// renderBy does what render does for a terminal that measures text with method.
func (s *Session) renderBy(method ansi.Method, w int, children ...bloom.Child) string {
	if w <= 0 {
		method = ansi.GraphemeWidth // as bloom.Measure does, so that nothing is cut
	}
	ui := bloom.New(bloom.WithTheme(s.scope().Theme()), bloom.WithWidthMethod(method))
	var b strings.Builder
	out := colorprofile.Writer{Forward: &b, Profile: s.profile()}
	for i, child := range children {
		if i > 0 {
			b.WriteByte('\n')
		}
		var size bloom.Size
		ui.Render(1, 1, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			size = ctx.Measure(w, 0, child)
			return nil
		}))
		if w > 0 {
			size.W = w
		}
		_, _ = out.WriteString(ui.Render(size.W, size.H, child)) // it writes to memory
	}
	lines := strings.Split(b.String(), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// room returns how wide a line can get, or 0 without a terminal: then nothing is cut or
// wrapped to fit one.
func (s *Session) room() int {
	if s.terminal() {
		return s.cols
	}
	return 0
}

// scope returns what the session draws on.
func (s *Session) scope() style.Scope {
	switch {
	case s.theme != nil:
		return s.theme.Scope
	case s.profile() <= colorprofile.ASCII:
		return colorless().Scope
	}
	return style.Default().Scope
}

// colorless is the theme for a terminal without colors.
var colorless = sync.OnceValue(func() *style.Theme {
	return style.New(style.Derive(style.Colors{}, style.DepthNone))
})

// st returns the session's styles.
func (s *Session) st() *Styles { st := s.styles.On(s.scope()); return &st }

// profile returns the colors that the output can show.
func (s *Session) profile() colorprofile.Profile {
	if s.colors == colorprofile.Unknown { // in tmux, this runs a command
		s.colors = colorprofile.Detect(s.out, os.Environ())
	}
	return s.colors
}

// terminal reports whether the output is a terminal that can be drawn in, rather than
// a pipe or the log of a CI job, which can be a terminal too.
func (s *Session) terminal() bool {
	if s.tty {
		return true
	}
	switch os.Getenv("CI") {
	case "", "0", "false":
		return os.Getenv("TERM") != "dumb" && isTerminal(s.out)
	}
	return false
}

// attended reports whether there's someone to ask.
func (s *Session) attended() bool { return !s.alone && s.terminal() && isTerminal(s.in) }

// isTerminal reports whether f, which is a reader or a writer, is a terminal.
func isTerminal(f any) bool {
	w, ok := f.(*os.File)
	return ok && colorprofile.Detect(w, []string{"TERM=xterm"}) != colorprofile.NoTTY
}

// noteOf lays out a note under a question: its error, or else its help.
func (st *Styles) noteOf(help string, err error) bloom.Child {
	switch {
	case err != nil:
		return bloom.Row(
			bloom.Auto(bloom.Text(st.ErrorMark).Style(st.Error)),
			bloom.Fill(bloom.Text(err.Error()).Style(st.Error)),
		)
	case help != "":
		return bloom.Text(help).Style(st.Help)
	}
	return nil
}
