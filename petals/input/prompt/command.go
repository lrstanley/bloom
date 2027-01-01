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
)

// Command is an item in the text of a [Message] that isn't a chip, such as /review.
type Command struct {
	// Trigger is that of its [Source], and tells /review apart from $review.
	Trigger string
	// Name is the name of the [Item], and Data its data.
	Name string
	Data any
	// Args is all of the text after it, without the space around it.
	Args string
	// At is where its trigger starts in the message's Text, in bytes.
	At int
}

// Command returns the command that the message starts with. Its Name is empty if there's none.
func (m Message) Command() Command {
	if len(m.Commands) == 0 {
		return Command{}
	}
	c := m.Commands[0]
	if strings.TrimSpace(m.Text[:min(c.At, len(m.Text))]) != "" {
		return Command{}
	}
	return c
}

// What can be around a word without being part of it, such as the brackets in (/review).
const (
	openers = "([{\"'`"
	closers = ")]}\"'`.,;:!?"
)

// taken is the key of an item that was picked in the menu.
type taken struct {
	source int
	name   string
}

// placed is a command and the bytes of its line that it's at.
type placed struct {
	source     int
	item       Item
	start, end int
}

// lead returns where the text starts, after any space.
func (m *Model) lead() textedit.Pos {
	ed := m.area.Editor()
	for i := range ed.Len() {
		line := ed.Line(i)
		if text := strings.TrimLeftFunc(line, unicode.IsSpace); text != "" {
			return textedit.Pos{Line: i, Col: len(line) - len(text)}
		}
	}
	return textedit.Pos{Line: ed.Len()}
}

// masked returns a line of the text with the bytes of its chips replaced with fill, so that what
// looks for words doesn't look in them.
func (m *Model) masked(at int, chips []textedit.PlacedChip, fill byte) string {
	line := m.area.Editor().Line(at)
	var out []byte
	for _, c := range chips {
		if c.From.Line != at {
			continue
		}
		if out == nil {
			out = []byte(line)
		}
		for i := c.From.Col; i < c.To.Col; i++ {
			out[i] = fill
		}
	}
	if out == nil {
		return line
	}
	return string(out)
}

// commandsIn returns the commands in a line of the text, in order. What's in a chip isn't
// one. lead is what [Model.lead] returns.
func (m *Model) commandsIn(at int, lead textedit.Pos, chips []textedit.PlacedChip) []placed {
	var out []placed
	line := m.masked(at, chips, ' ')
	for from := 0; from < len(line); {
		r, size := utf8.DecodeRuneInString(line[from:])
		if unicode.IsSpace(r) || strings.ContainsRune(openers, r) {
			from += size
			continue
		}
		end := len(line)
		if i := strings.IndexFunc(line[from:], unicode.IsSpace); i >= 0 {
			end = from + i
		}
		if c, ok := m.command(line[from:end], lead == textedit.Pos{Line: at, Col: from}); ok {
			c.start += from
			c.end += from
			out = append(out, c)
		}
		from = end
	}
	return out
}

// command returns the command that word is. leads says whether it starts the message.
func (m *Model) command(word string, leads bool) (placed, bool) {
	for i := range m.sources {
		s := &m.sources[i]
		name, ok := strings.CutPrefix(word, s.Trigger)
		if !ok || s.Chip || s.Trigger == "" || s.First && !leads {
			continue
		}
		for name != "" {
			it, known := m.taken[taken{i, name}]
			if j := slices.IndexFunc(s.Items, func(it Item) bool { return it.Name == name }); j >= 0 {
				it, known = s.Items[j], true
			}
			if known {
				return placed{source: i, item: it, end: len(s.Trigger) + len(name)}, true
			}
			if strings.IndexByte(closers, name[len(name)-1]) < 0 {
				break
			}
			name = name[:len(name)-1]
		}
	}
	return placed{}, false
}

// commands returns the commands in the composer. text is its value from byte skip on, without
// the space at its end.
func (m *Model) commands(text string, skip int) []Command {
	var out []Command
	ed := m.area.Editor()
	chips, lead := ed.Chips(), m.lead()
	start := -skip // of the line, in text
	for i := range ed.Len() {
		// A chip is its label in the line, and what it stands for in text.
		col := func(c int) int {
			at := start + c
			for _, chip := range chips {
				if chip.From.Line == i && chip.To.Col <= c {
					at += len(chip.Text) - (chip.To.Col - chip.From.Col)
				}
			}
			return at
		}
		for _, c := range m.commandsIn(i, lead, chips) {
			out = append(out, Command{
				Trigger: m.sources[c.source].Trigger, Name: c.item.Name, Data: c.item.Data,
				Args: strings.TrimSpace(text[col(c.end):]), At: col(c.start),
			})
		}
		start = col(len(ed.Line(i))) + 1
	}
	return out
}
