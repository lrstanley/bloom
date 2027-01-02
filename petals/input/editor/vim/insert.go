// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//nolint:goconst // Keys are clearest by their names.
package vim

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
)

// begin starts the insert mode at p. The text goes in n times.
func (k *Keys) begin(e *editor.Editor, p pos, n int) {
	if e.IsReadOnly() {
		return
	}
	k.mode = Insert
	if !k.insert.open {
		e.Begin()
	}
	k.insert = session{from: p, whole: true, n: n, open: true, prefix: len(k.since), block: k.insert.block, col: k.insert.col, end: k.insert.end, home: k.insert.home}
	k.settle(e, p)
	k.insert.from, k.insert.rev = k.head(e), e.Buffer().Rev()
}

// follow moves where the insert mode started with its text, for edits before it, such as an
// import that a completion adds. Typing at it leaves it there.
func (k *Keys) follow(e *editor.Editor) {
	s := &k.insert
	cs, ok := e.Buffer().Changes(s.rev)
	s.whole = s.whole && ok
	for _, c := range cs {
		from, to, end := c.Span()
		if from.Before(s.from) && !to.Before(s.from) && !end.Before(s.from) {
			continue // a word was completed whose start was there before
		}
		s.from = c.Map(s.from)
	}
	s.from, s.rev = e.Buffer().Clamp(s.from), e.Buffer().Rev()
}

// open has what's done before the insert mode undone with what's typed in it.
func (k *Keys) open(e *editor.Editor) {
	k.insert = session{open: true}
	e.Begin()
}

// leave ends the insert mode.
func (k *Keys) leave(e *editor.Editor) {
	k.follow(e)
	s := k.insert
	k.insert = session{}
	t := text{e.Buffer()}
	p := k.head(e)
	typed := ""
	if s.whole && !p.Before(s.from) && k.mode == Insert {
		typed = t.TextIn(s.from, p)
		if s.n > 1 && typed != "" {
			e.Edit(bloom.Edit{From: p, To: p, Text: repeated(typed, s.n-1)})
			p = e.Caret()
		}
		if len(s.block) > 0 && typed != "" && !strings.Contains(typed, "\n") {
			var edits []bloom.Edit
			cols := columnsOf(e)
			for _, l := range s.block {
				at, pad := cols.At(l, s.col), ""
				if s.end && s.col == endGoal {
					at = t.end(l)
				} else if w := cols.Column(at); w < s.col {
					if !s.end {
						continue // the line is shorter than the block
					}
					pad = strings.Repeat(" ", s.col-w)
				}
				edits = append(edits, bloom.Edit{From: at, To: at, Text: pad + typed})
			}
			e.Edit(edits...)
		}
	}
	if s.open {
		e.End()
	}
	if !k.redoes && s.prefix > 0 && s.prefix <= len(k.since) {
		k.dot.keys = k.since[:s.prefix:s.prefix]
		k.dot.text, k.dot.insert = typed, true
		if k.mode == Replace || !s.whole {
			k.dot.keys, k.dot.insert = k.since, false
		}
	}
	k.since = nil
	k.marks["^"] = p
	k.mode = Normal
	switch {
	case len(s.block) > 0:
		p = s.home
	case p.Col > 0:
		p = t.Prev(p)
	}
	k.settle(e, p)
}

// typed handles a key in the insert mode and the replace mode.
func (k *Keys) typed(e *editor.Editor, msg tea.KeyPressMsg, s string) (tea.Cmd, bool) {
	k.follow(e)
	t, p := text{e.Buffer()}, e.Caret()
	if len(k.pending) > 0 { // ctrl+r waits for the name of a register
		k.pending = nil
		if r := []rune(s); len(r) == 1 {
			e.Insert(k.registers[r[0]].text)
		}
		return nil, true
	}
	switch s {
	case "esc", "ctrl+c":
		k.leave(e)
		return nil, true
	case "enter", "shift+enter", "ctrl+j":
		k.enter(e, func() { e.Newline() })
		return nil, true
	case "backspace", "ctrl+h", "shift+backspace":
		if k.mode == Replace {
			k.typedBack(e)
			return nil, true
		}
		e.Backspace()
		k.insert.whole = k.insert.whole && !e.Caret().Before(k.insert.from)
		return nil, true
	case "delete":
		k.insert.whole = false
		e.Delete(p, t.Next(p))
		return nil, true
	case "ctrl+w", "ctrl+u":
		from := pos{Line: p.Line}
		if s == "ctrl+w" {
			from = t.wordBack(p, false)
		}
		if p.Col == 0 {
			from = t.Prev(p)
		}
		if from.Before(k.insert.from) && k.insert.from.Before(p) {
			from = k.insert.from
		}
		e.Delete(from, p)
		k.insert.whole = k.insert.whole && !e.Caret().Before(k.insert.from)
		return nil, true
	case "ctrl+t", "ctrl+d":
		k.insert.whole = false
		e.Indent(p.Line, p.Line, map[string]int{"ctrl+t": 1, "ctrl+d": -1}[s])
		return nil, true
	case "tab":
		e.InsertTab()
		return nil, true
	case "ctrl+r":
		k.pending = []string{"ctrl+r"}
		return nil, true
	case "ctrl+n", "ctrl+p", "ctrl+space", "ctrl+@":
		return e.Complete(), true
	case "ctrl+k":
		return e.Signatures(), true
	case "left", "right", "up", "down", "home", "end", "pgup", "pgdown", "ctrl+left", "ctrl+right":
		k.insert.whole = false
		k.arrow(e, s)
		return nil, true
	}
	if !key.IsText(msg) {
		return nil, false
	}
	if k.mode == Replace {
		if p != t.end(p.Line) {
			next := t.Next(p)
			k.insert.over = append(k.insert.over, t.TextIn(p, next))
			e.Edit(bloom.Edit{From: p, To: next, Text: msg.Text})
			e.MoveTo(pos{Line: p.Line, Col: p.Col + len(msg.Text)}, false)
			return nil, true
		}
		k.insert.over = append(k.insert.over, "")
		e.Insert(msg.Text)
		return nil, true
	}
	k.enter(e, func() { e.Typed(msg.Text) })
	return nil, true
}

// enter runs fn, which types something. A bracket or a new line can take the indent before
// it, and then what's typed isn't all that changed.
func (k *Keys) enter(e *editor.Editor, fn func()) {
	rev := e.Buffer().Rev()
	fn()
	cs, _ := e.Buffer().Changes(rev)
	for _, c := range cs {
		if from, _, _ := c.Span(); from.Before(k.insert.from) {
			k.insert.whole = false
		}
	}
}

// typedBack puts back what the last key was typed over.
func (k *Keys) typedBack(e *editor.Editor) {
	t, p := text{e.Buffer()}, e.Caret()
	n := len(k.insert.over)
	if p.Col == 0 || n == 0 {
		if p.Col > 0 {
			e.MoveTo(t.Prev(p), false)
		}
		return
	}
	from := t.Prev(p)
	e.Edit(bloom.Edit{From: from, To: p, Text: k.insert.over[n-1]})
	k.insert.over = k.insert.over[:n-1]
	e.MoveTo(from, false)
}

func (k *Keys) arrow(e *editor.Editor, s string) {
	t, p := text{e.Buffer()}, e.Caret()
	switch s {
	case "left":
		p = t.Prev(p)
	case "right":
		p = t.Next(p)
	case "ctrl+left":
		p = t.wordBack(p, false)
	case "ctrl+right":
		p = t.wordForward(p, false)
	case "home":
		p.Col = 0
	case "end":
		p = t.end(p.Line)
	case "up":
		e.MoveRows(-1, false)
		return
	case "down":
		e.MoveRows(1, false)
		return
	case "pgup":
		e.Page(-1, false)
		return
	case "pgdown":
		e.Page(1, false)
		return
	}
	e.MoveTo(p, false)
}
