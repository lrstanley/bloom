// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package lexed keeps what a highlighter finds in a text, and keeps up with edits to it.
// The code viewer has one for its text, and the diff viewer several.
package lexed

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code/syntax"
	tea "charm.land/bubbletea/v2"
)

const (
	// lexBytes is how much of a line a highlighter reads. Files made by programs
	// can be a single line.
	lexBytes = 16 << 10
	// lexAhead is how many lines are read for one frame at most, to know how the
	// ones in sight start. It takes about 30ms. Past that, a frame guesses, and the
	// next ones catch up.
	lexAhead = 100_000
	// wholeBytes is how long a text a [syntax.Whole] is given at most.
	wholeBytes = 8 << 20
	// wholeAfter is how long the text stays the same before a [syntax.Whole] reads
	// it again.
	wholeAfter = 120 * time.Millisecond
)

// Text is what a highlighter found in the text of a buffer. The zero value has no
// highlighter, and needs Buf.
type Text struct {
	// Buf holds the text.
	Buf *bloom.Buffer
	// Names are tokens that go on top of the others, by line.
	Names [][]syntax.Token

	h syntax.Highlighter

	// states are the states that the lines leave open. The first known of them are
	// right. Those from settled on follow from each other, but from what was there
	// before an edit. If the line before them turns out to leave the same state as it
	// did then, they're right too.
	states  []syntax.State
	known   int
	settled int
	scratch []syntax.Token

	// whole are the tokens of each line, for a [syntax.Whole]. A line that changed
	// since has nil.
	whole [][]syntax.Token
	stale bool               // whether the text has to be read again
	seq   int                // tells a result from those of the ones before
	stop  context.CancelFunc // stops reading, while it's being read
}

// Msg brings the tokens that a [syntax.Whole] found. Give it to [Text.Took].
type Msg struct {
	of    *Text
	seq   int
	lines [][]syntax.Token
	long  bool // it's too long, and wasn't read
}

// Use sets the highlighter. nil removes it.
func (c *Text) Use(h syntax.Highlighter) {
	c.Reset()
	c.h, c.whole = h, nil
}

// Reset forgets the states, since the text was replaced. The tokens of a
// [syntax.Whole] stay until the new ones are there, unless they're of other lines.
func (c *Text) Reset() {
	c.states, c.known, c.settled = c.states[:0], 0, 0
	c.whole = nil
	c.Dirty()
}

// Dirty has a [syntax.Whole] read the text again.
func (c *Text) Dirty() {
	c.stale = true
	if c.stop != nil {
		c.stop()
		c.stop = nil
	}
}

// Changed says that the lines from from to to were replaced, and that what took
// their place ends on line end.
func (c *Text) Changed(from, to, end int) {
	c.Dirty()
	if c.whole != nil {
		if to < len(c.whole) {
			c.whole = slices.Replace(c.whole, from, to+1, make([][]syntax.Token, end-from+1)...)
		} else {
			c.whole = c.whole[:min(from, len(c.whole))]
		}
	}
	if c.known == len(c.states) {
		c.settled = 0 // the edits before this one have been caught up with
	} else {
		// The states found since then don't lead to the one after them.
		c.settled = max(c.settled, c.known)
	}
	c.known = min(c.known, from)
	if to >= len(c.states) {
		// The states after the change were never found.
		c.states = c.states[:min(from, len(c.states))]
		c.settled = end
		return
	}
	if d := end - to; d > 0 {
		c.states = slices.Insert(c.states, from, make([]syntax.State, d)...)
	} else if d < 0 {
		c.states = slices.Delete(c.states, from, from-d)
	}
	if c.settled > to {
		c.settled += end - to
	}
	c.settled = max(c.settled, end)
}

// Meaning returns the tokens that go on top of those of line i.
func (c *Text) Meaning(i int) []syntax.Token {
	if i < len(c.Names) {
		return c.Names[i]
	}
	return nil
}

// Move moves the names with the text. Those that the change touched are dropped.
func (c *Text) Move(change bloom.Change) {
	from, to, end := change.Span()
	if from.Line >= len(c.Names) {
		return
	}
	var first, last []syntax.Token
	for _, t := range c.Names[from.Line] {
		if t.End < from.Col {
			first = append(first, t)
		}
	}
	if to.Line < len(c.Names) {
		for _, t := range c.Names[to.Line] {
			if t.Start > to.Col {
				last = append(last, syntax.Token{Start: t.Start - to.Col + end.Col, End: t.End - to.Col + end.Col, Kind: t.Kind})
			}
		}
	}
	lines := make([][]syntax.Token, end.Line-from.Line+1)
	lines[0] = first
	lines[len(lines)-1] = append(lines[len(lines)-1], last...)
	c.Names = slices.Replace(c.Names, from.Line, min(to.Line+1, len(c.Names)), lines...)
}

// Clip returns the part of a line that a highlighter reads.
func Clip(line string) string { return line[:min(len(line), lexBytes)] }

// before returns the state that line i starts in. It reads the lines before that it
// has to.
func (c *Text) before(i int) syntax.State {
	for n := 0; c.known < i; n++ {
		if n == lexAhead {
			return 0
		}
		c.lex(c.known)
	}
	if i == 0 {
		return 0
	}
	return c.states[i-1]
}

// lex reads line i, whose start is known, and returns its tokens.
func (c *Text) lex(i int) []syntax.Token {
	var prev, open syntax.State
	if i > 0 {
		prev = c.states[i-1]
	}
	c.scratch, open = c.h.Line(prev, Clip(c.Buf.Text(i)), c.scratch[:0])
	switch {
	case i < c.known:
	case i == len(c.states):
		c.states = append(c.states, open)
		c.known++
	case i >= c.settled && c.states[i] == open:
		c.known = len(c.states) // the rest follows from this line, as before
	default:
		c.states[i] = open
		c.known++
	}
	return c.scratch
}

// Line returns the tokens of line i. They're valid until the next call.
func (c *Text) Line(i int) []syntax.Token {
	w, ok := c.h.(syntax.Whole)
	switch {
	case c.h == nil:
		return nil
	case ok && w == nil:
		return nil
	case ok:
		if i >= len(c.whole) {
			return nil // the first read isn't done, or the line was just added
		}
		if c.whole[i] == nil {
			c.whole[i], _ = w.Line(0, lexable(Clip(c.Buf.Text(i))), []syntax.Token{})
		}
		return c.whole[i]
	}
	if open := c.before(i); c.known < i {
		c.scratch, _ = c.h.Line(open, Clip(c.Buf.Text(i)), c.scratch[:0])
		return c.scratch
	}
	return c.lex(i)
}

// Read returns the command that has a [syntax.Whole] read the text, if it has
// changed since the last time.
func (c *Text) Read() tea.Cmd {
	w, ok := c.h.(syntax.Whole)
	if !ok || w == nil || !c.stale {
		return nil
	}
	c.stale = false
	if c.stop != nil {
		c.stop()
	}
	ctx, stop := context.WithCancel(context.Background())
	c.stop = stop
	c.seq++
	seq, text, wait := c.seq, c.Buf.Snapshot(), time.Duration(0)
	if c.whole != nil {
		wait = wholeAfter
	}
	return func() tea.Msg {
		defer stop()
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		s := text.String()
		if len(s) > wholeBytes {
			return Msg{of: c, seq: seq, long: true}
		}
		lines := w(ctx, lexable(s))
		if ctx.Err() != nil {
			return nil
		}
		for i := range lines {
			if lines[i] == nil {
				lines[i] = []syntax.Token{} // nil is for a line that changed
			}
		}
		return Msg{of: c, seq: seq, lines: lines}
	}
}

// lexable returns s with a space for each carriage return, and a question mark for each
// byte that isn't UTF-8. Many lexers take a return for the end of a line, or an odd byte
// for a longer character, and then everything after it would have the wrong colors. Every
// byte of the rest stays where it is.
func lexable(s string) string {
	if strings.IndexByte(s, '\r') < 0 && utf8.ValidString(s) {
		return s
	}
	b := []byte(s)
	for i := 0; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		switch {
		case r == '\r':
			b[i] = ' '
		case r == utf8.RuneError && n == 1:
			b[i] = '?'
		}
		i += n
	}
	return string(b)
}

// Took reports whether msg is for this text, and keeps its tokens, unless the text has
// changed since they were asked for.
func (c *Text) Took(msg Msg) bool {
	if msg.of != c {
		return false
	}
	if msg.seq == c.seq && !c.stale && !msg.long {
		c.whole, c.stop = msg.lines, nil
	}
	return true
}
