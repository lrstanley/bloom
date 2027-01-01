// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/safe"
)

// Arg is what goes after a command, or after the argument before it: a word, or more than one
// in double quotes. It can have suggestions of its own.
type Arg struct {
	// Name says what it is, such as "name". It shows as <name>, or if it's optional,
	// as [name].
	Name     string
	Optional bool
	// Items are what there is to suggest for it. Without them, or From, the user types
	// it with no menu.
	Items []Item
	// From returns what else to suggest, for when that depends on the arguments before
	// it, which are in before, without their quotes. It runs as the menu opens, so what
	// takes time goes in the Load or Find of the [Source] it returns. Any source will
	// do, such as [Files], but its Trigger, First and Chip aren't used.
	From func(before []string) Source
}

// String returns the argument as the menu shows it, such as "<name>" or "[focus]".
func (a Arg) String() string {
	if a.Optional {
		return "[" + safe.Line(a.Name) + "]"
	}
	return "<" + safe.Line(a.Name) + ">"
}

// source returns what to suggest for the argument.
func (a Arg) source(before []string) Source {
	s := Source{}
	if a.From != nil {
		s = a.From(before)
	}
	s.Items = slices.Concat(a.Items, s.Items)
	s.Trigger, s.First, s.Chip = "", false, false
	if s.Title == "" {
		s.Title = a.String()
	}
	return s
}

// allOptional reports whether a command can go without args.
func allOptional(args []Arg) bool {
	for i := range args {
		if !args[i].Optional {
			return false
		}
	}
	return true
}

// Fields returns the arguments in Args, which are separated by space. One in double quotes can
// have space in it, and is returned without the quotes.
func (c Command) Fields() []string {
	var out []string
	for _, f := range fieldsOf(c.Args) {
		out = append(out, unquoted(c.Args[f.from:f.to]))
	}
	return out
}

// span is a part of a line, in bytes.
type span struct{ from, to int }

// fieldsOf returns where the arguments in s are.
func fieldsOf(s string) []span {
	var out []span
	for at := 0; at < len(s); {
		if r, size := utf8.DecodeRuneInString(s[at:]); unicode.IsSpace(r) {
			at += size
			continue
		}
		end := len(s)
		if s[at] == '"' {
			if i := strings.IndexByte(s[at+1:], '"'); i >= 0 {
				end = at + 1 + i + 1
			}
		} else if i := strings.IndexFunc(s[at:], unicode.IsSpace); i >= 0 {
			end = at + i
		}
		out = append(out, span{at, end})
		at = end
	}
	return out
}

func unquoted(s string) string {
	if in, ok := strings.CutPrefix(s, `"`); ok {
		return strings.TrimSuffix(in, `"`)
	}
	return s
}

// quoted returns s in quotes if there's a space in it.
func quoted(s string) string {
	if strings.ContainsFunc(s, unicode.IsSpace) {
		return `"` + s + `"`
	}
	return s
}

// argPlace returns the argument at the caret, if it's one of a command earlier in the line.
func (m *Model) argPlace(at textedit.Pos) place {
	none := place{source: -1}
	ed := m.area.Editor()
	lead, chips := m.lead(), ed.Chips()
	var cmd placed
	for _, c := range m.commandsIn(at.Line, lead, chips) {
		if c.end < at.Col {
			cmd = c
		}
	}
	args := cmd.item.Args
	if len(args) == 0 {
		return none
	}
	// A chip is one word, whatever is in its label.
	rest := m.masked(at.Line, chips, 0)[cmd.end:]
	p := place{
		source: cmd.source, from: at, to: at,
		cmd: cmd.item, leads: lead == textedit.Pos{Line: at.Line, Col: cmd.start},
	}
	for _, f := range fieldsOf(rest) {
		from, to := cmd.end+f.from, cmd.end+f.to
		if at.Col < from {
			break
		}
		word := rest[f.from:f.to]
		if at.Col > to {
			text := ed.CopyText(textedit.Pos{Line: at.Line, Col: from}, textedit.Pos{Line: at.Line, Col: to})
			p.before = append(p.before, unquoted(text)) // with what its chips stand for
			continue
		}
		if strings.IndexByte(word, 0) >= 0 {
			return none
		}
		p.from.Col, p.to.Col = from, to
		p.typed = unquoted(rest[f.from : at.Col-cmd.end])
		if word[0] == '"' && (len(word) == 1 || word[len(word)-1] != '"') {
			p.to = at // it isn't closed yet, so what's after the caret may be something else
		}
		break
	}
	p.arg = len(p.before) + 1
	if p.arg > len(args) {
		return none
	}
	if a := &args[p.arg-1]; len(a.Items) == 0 && a.From == nil {
		return none
	}
	return p
}

// done reports whether enter can send the message once the argument or command at p has been
// picked. typed says that it was there in full already, and didn't have to be completed.
func (m *Model) done(p *place, item *Item, typed bool) bool {
	rest := item.Args
	if p.arg > 0 {
		rest = p.cmd.Args[p.arg:]
	}
	if len(rest) > 0 && (!typed || !allOptional(rest)) {
		return false
	}
	ed := m.area.Editor()
	at := ed.Cursor()
	if p.arg == 0 {
		return typed || m.lead() == p.from && blankAfter(ed, at)
	}
	return p.leads && blankAfter(ed, at)
}

// blankAfter reports whether there's nothing but space after at.
func blankAfter(ed *textedit.Model, at textedit.Pos) bool {
	if strings.TrimSpace(ed.Line(at.Line)[at.Col:]) != "" {
		return false
	}
	for i := at.Line + 1; i < ed.Len(); i++ {
		if strings.TrimSpace(ed.Line(i)) != "" {
			return false
		}
	}
	return true
}

// takes reports whether enter takes what's under the menu's cursor. Before anything is typed
// for an argument that can be left out, it sends the message, unless the user has moved the
// cursor.
func (m *Model) takes() bool {
	c := &m.complete
	if !m.menuOpen() {
		return false
	}
	return c.arg == 0 || c.typed != "" || c.moved || c.leads && !c.cmd.Args[c.arg-1].Optional
}
