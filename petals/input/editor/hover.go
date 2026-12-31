// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"cmp"
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	tea "charm.land/bubbletea/v2"
)

const (
	// hoverWait is how long the pointer rests on a word before the editor says what it is,
	// and leaveWait how long it has to get from there to what's said.
	hoverWait, leaveWait = 400 * time.Millisecond, 200 * time.Millisecond
)

// hover is what's said about a part of the text.
type hover struct {
	open     bool
	text     string
	problems []code.Diagnostic
	at       bloom.Pos
	mouse    bool  // the pointer asked for it, and not a key
	place    place // of the pointer then
	scroll   int
}

// place is something that the pointer can be on.
type place struct {
	from, to bloom.Pos // a word
	box      bool      // or what's said about it
}

// pointer is where the mouse is.
type pointer struct {
	place

	seq  int
	rest bool // it's been there since it moved, without a key in between
	q    question
}

// restMsg says that the pointer hasn't moved to another place for a while.
type restMsg struct {
	id  bloom.ID
	seq int
	ask bool // it's been long enough to say something
}

func (e *Editor) closeHover() {
	e.pointer.q.cancel()
	e.pointer.rest = false
	e.hover = hover{}
}

// MouseHover sets whether the editor says what's under the pointer once it rests there:
// what the [Assist] knows about it, and what's wrong with it. It's on by default.
func (e *Editor) MouseHover(enabled bool) *Editor {
	e.noMouse = !enabled
	e.closeHover()
	return e
}

// name returns where the name at p starts and ends, or p for both if there's none.
func (e *Editor) name(p bloom.Pos) (from, to bloom.Pos) {
	from, to = e.word(p), p
	for _, r := range e.buf.Text(p.Line)[p.Col:] {
		if !wordy(r) {
			break
		}
		to.Col += utf8.RuneLen(r)
	}
	return from, to
}

// about returns the diagnostics of what's at p.
func (e *Editor) about(p bloom.Pos) (ds []code.Diagnostic) {
	from, to := e.name(p)
	for _, d := range e.view.Problems() {
		in := !p.Before(d.From) && p.Before(d.To)
		if d.From == d.To { // it's about the word there
			in = d.From == p || !d.From.Before(from) && d.From.Before(to)
		}
		if in {
			ds = append(ds, d)
		}
	}
	return ds
}

// hovers reports whether there can be anything to say about the text.
func (e *Editor) hovers() bool { return e.assist.Hover != nil || len(e.view.Problems()) > 0 }

// Hover asks what's known about what's at the caret, and shows it there.
func (e *Editor) Hover() tea.Cmd {
	if !e.hovers() {
		return nil
	}
	return e.hoverAt(e.sel.Head, false)
}

func (e *Editor) hoverAt(p bloom.Pos, mouse bool) tea.Cmd {
	d, problems, fn, q := e.doc(), e.about(p), e.assist.Hover, &e.asking
	d.At = p
	if mouse {
		q = &e.pointer.q
	}
	at := e.pointer.place
	return e.request(q, d, mouse, func(ctx context.Context) (func() tea.Cmd, error) {
		var text string
		var err error
		if fn != nil {
			text, err = fn(ctx, d)
		}
		if len(problems) > 0 {
			err = nil // that's something already
		}
		return func() tea.Cmd {
			text = strings.TrimSpace(text)
			switch {
			case text != "" || len(problems) > 0:
				e.hover = hover{open: true, text: text, problems: problems, at: p, mouse: mouse, place: at}
			case mouse:
				e.hover = hover{}
			default:
				e.Note("nothing is known about this", style.Neutral)
			}
			return nil
		}, err
	})
}

// pointed is told where in the text the pointer is, or that it's not on any.
func (e *Editor) pointed(p bloom.Pos, over bool) tea.Cmd {
	from, to := e.name(p)
	switch {
	case over && p.Before(to):
		return e.point(place{from: from, to: to})
	case over && len(e.about(p)) > 0:
		return e.point(place{from: p, to: e.buf.Next(p)})
	case e.pointer.box:
		return nil // it left the text for what's said about it
	}
	return e.point(place{})
}

// point keeps where the pointer is, and says something about it, or no longer does, once
// it has been there for a moment.
func (e *Editor) point(at place) tea.Cmd {
	m := &e.pointer
	if at == m.place && (m.rest || at == place{}) {
		return nil
	}
	m.q.cancel()
	m.place, m.rest = at, true
	m.seq++
	leave, ask := restMsg{id: e.ID(), seq: m.seq}, restMsg{id: e.ID(), seq: m.seq, ask: true}
	var cmds []tea.Cmd
	if e.hover.open && e.hover.mouse && !at.box && at != e.hover.place {
		cmds = append(cmds, tea.Tick(leaveWait, func(time.Time) tea.Msg { return leave }))
	}
	if at != (place{}) && !at.box && at != e.hover.place {
		cmds = append(cmds, tea.Tick(hoverWait, func(time.Time) tea.Msg { return ask }))
	}
	return tea.Batch(cmds...)
}

// rested is run once the pointer has been where it is for a moment.
func (e *Editor) rested(msg restMsg) tea.Cmd {
	m := &e.pointer
	switch {
	case msg.seq != m.seq:
		return nil
	case !msg.ask:
		if e.hover.mouse {
			e.hover = hover{}
		}
		return nil
	case !m.rest || e.menuOpen() || e.ask.open || m.from == m.to || e.noMouse:
		return nil
	}
	// A server looks at the middle of a word as at its start, but the start can also be the
	// end of what's before it.
	return e.hoverAt(m.from, true)
}

// call is what's said about the arguments that are typed.
type call struct {
	Signatures

	open bool
	at   bloom.Pos // where the caret was when it opened
	mode string    // of the keys then
	q    question
}

func (e *Editor) closeCall() {
	e.call.q.cancel()
	e.call = call{q: e.call.q}
}

// Signatures asks how the function is called whose arguments the caret is in, and shows
// that above it, until the caret leaves them.
func (e *Editor) Signatures() tea.Cmd { return e.signatures("", false) }

func (e *Editor) signatures(trigger string, silent bool) tea.Cmd {
	fn := e.assist.Signatures
	if fn == nil {
		return nil
	}
	if !e.call.open {
		e.call.mode = e.keys.State().Mode
	}
	d := e.doc()
	return e.request(&e.call.q, d, silent, func(ctx context.Context) (func() tea.Cmd, error) {
		got, err := fn(ctx, d, trigger)
		return func() tea.Cmd {
			if len(got.All) == 0 {
				e.closeCall()
				if !silent {
					e.Note("not in a call", style.Neutral)
				}
				return nil
			}
			c := &e.call
			if !c.open {
				c.open, c.at = true, d.At
			}
			c.Signatures = got
			c.Active = min(max(got.Active, 0), len(got.All)-1)
			return nil
		}, err
	})
}

// recall keeps up with where the caret is among the arguments. fresh is what was typed.
func (e *Editor) recall(fresh string) tea.Cmd {
	c := &e.call
	starts := fresh != "" && strings.Contains(e.assist.SignatureTriggers, fresh)
	open := c.open || c.q.stop != nil
	switch {
	case open && !starts && c.mode != e.keys.State().Mode:
		e.closeCall()
	case starts:
		return e.signatures(fresh, true)
	case open && c.q.at != e.sel.Head:
		return e.signatures("", true)
	}
	return nil
}

// param returns the parameter that the caret's argument is for.
func (s *Signatures) param() (Param, bool) {
	sig := &s.All[s.Active]
	if s.Param < 0 || s.Param >= len(sig.Params) {
		return Param{}, false
	}
	p := sig.Params[s.Param]
	return p, p.From >= 0 && p.From < p.To && p.To <= len(sig.Label)
}

// about returns what to say about the signature, in a sentence: about the parameter if there
// is something, and otherwise about the function.
func (s *Signatures) about() string {
	p, ok := s.param()
	doc := s.All[s.Active].Doc
	if ok {
		doc = cmp.Or(strings.TrimSpace(p.Doc), doc)
	}
	paragraphs := strings.Split(strings.TrimSpace(doc), "\n\n")
	first := strings.TrimSpace(paragraphs[0])
	if i := strings.Index(first, ". "); i >= 0 {
		first = first[:i+1]
	}
	return first
}
