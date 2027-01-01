// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package findbar draws the line that a petal's text is searched from: what's looked
// for, how many matches there are, and the buttons beside it.
package findbar

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Look is how the bar is drawn. Sign goes before the field, in Label. Option is the
// style of the buttons, and OptionOn that of an option that's on.
type Look struct {
	Sign                                  string
	Label, Option, OptionOn, Count, Error lipgloss.Style
}

// Bar is what the line shows and does.
type Bar struct {
	// ID is the petal's ID, which those of the buttons are made from.
	ID   bloom.ID
	Look Look
	// Field is the input with what's looked for, and OnField runs when it's pressed, to
	// put the typing there.
	Field   *input.Text
	OnField func()
	// Err is why the query can't be looked for. Otherwise, At is the number of the match
	// that was gone to, from 1, or 0, of the Total there are. If Max isn't 0, there can be more once there are as many.
	Err            error
	At, Total, Max int
	// Busy is set while there can be more matches that weren't found yet.
	Busy bool
	// Case, Word, Regexp and Bytes are the options of the query. One that's nil has no
	// button. Changed runs when one is switched.
	Case, Word, Regexp, Bytes *bool
	Changed                   func() tea.Cmd
	// Move goes to the next match or the one before.
	Move  func(next bool) tea.Cmd
	Close func()
}

// NewField returns an input for a bar, which shows hint while it's empty. The keys that a
// bar has bindings of its own for do nothing in it.
func NewField(hint string) *input.Text {
	km := input.DefaultTextKeyMap()
	for _, b := range []*key.Binding{&km.Accept, &km.Submit, &km.Clear, &km.Older, &km.Newer} {
		*b = b.WithDisabled(true)
	}
	in := input.NewText().KeyMap(km).Look(input.Inline).Placeholder(hint)
	in.Blur()
	return in
}

// Label returns text that a bar has beside a field.
func Label(s string, look lipgloss.Style) bloom.Child { return bloom.Text(s).Style(look).NoWrap() }

// Button returns a button of the petal with ID owner.
func Button(owner bloom.ID, id, s, tip string, look lipgloss.Style, fn func() tea.Cmd) bloom.Child {
	return bloom.Auto(bloom.Box(lipgloss.NewStyle(), Label(s, look)).ID(owner.Sub(id)).On(on.Down(fn)).Tooltip(tip))
}

// Field returns the slot of in, which takes the room that's left. fn runs when it's
// pressed.
func Field(in *input.Text, fn func()) bloom.Child {
	return bloom.Fill(bloom.Box(lipgloss.NewStyle(), in).On(on.Down(func() tea.Cmd {
		fn()
		return on.Pass
	})))
}

// Row returns the bar.
func (b *Bar) Row() bloom.Child {
	look := &b.Look
	row := []bloom.Child{
		bloom.Fixed(1, Label(look.Sign, look.Label)),
		Field(b.Field, b.OnField),
		bloom.Auto(b.count()),
	}
	toggle := func(id, s, tip string, set *bool) {
		if set == nil {
			return
		}
		st := look.Option
		if *set {
			st = look.OptionOn
		}
		row = append(row, Button(b.ID, id, s, tip, st, func() tea.Cmd { *set = !*set; return b.Changed() }))
	}
	toggle("case", "Aa", "Match case", b.Case)
	toggle("word", "W", "Whole words", b.Word)
	toggle("regexp", ".*", "Regular expression", b.Regexp)
	toggle("bytes", "0x", "Bytes, in hexadecimal", b.Bytes)
	return bloom.Row(append(row,
		Button(b.ID, "prev-match", "↑", "Previous match", look.Option, func() tea.Cmd { return b.Move(false) }),
		Button(b.ID, "next-match", "↓", "Next match", look.Option, func() tea.Cmd { return b.Move(true) }),
		Button(b.ID, "close-find", "×", "Close", look.Option, func() tea.Cmd { b.Close(); return nil }),
	)...).Gap(1)
}

// count returns how many matches there are, or why there are none.
func (b *Bar) count() bloom.Child {
	switch {
	case b.Err != nil:
		return Label("invalid", b.Look.Error)
	case b.Field.Value() == "":
		return Label("", b.Look.Count)
	case b.Total == 0 && b.Busy:
		return Label("…", b.Look.Count)
	case b.Total == 0:
		return Label("no matches", b.Look.Error)
	}
	total := strconv.Itoa(b.Total)
	if b.Busy || b.Max > 0 && b.Total >= b.Max {
		total += "+"
	}
	if b.At > 0 {
		total = strconv.Itoa(b.At) + " of " + total
	}
	return Label(total, b.Look.Count)
}
