// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Glyph is something to pick: a character, or several that show as one, such as
// an emoji or an icon of the program's own.
type Glyph struct {
	// Text is what's picked and copied.
	Text string
	// Name says what it is, such as "BOX DRAWINGS HEAVY VERTICAL".
	Name string
	// Keywords are more words that a search finds it by, with spaces between
	// them.
	Keywords string
	// Toned returns the Text in a skin tone, for an emoji that comes in them. It's nil
	// for any other glyph.
	Toned func(t Tone) string
}

// CodePoints returns the code points of the glyph, such as "U+2503". If it has
// more than one, they have spaces between them.
func (g Glyph) CodePoints() string {
	var b strings.Builder
	for i, r := range g.Text {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%U", r)
	}
	return b.String()
}

// Bytes returns the bytes of the glyph in UTF-8, such as "e2 94 83".
func (g Glyph) Bytes() string { return fmt.Sprintf("% x", g.Text) }

// Width returns how many cells the glyph takes, by [ansi.GraphemeWidth]. It's 0 for a
// mark that goes on the character before it, and for a character that doesn't show.
//
// The terminal has the last word on it. Most agree on single characters, and fewer
// do on those made of several. The picker lays the glyphs out by
// [bloom.Context.WidthMethod], so the width in its details can be another.
func (g Glyph) Width() int { return ansi.StringWidth(g.Text) }

// Set is glyphs that belong together, such as a block of Unicode. The text of each
// must be in it only once.
type Set struct {
	// Name is the heading over the glyphs, such as "Box Drawing".
	Name string
	// Label is a short name, such as "Box", for the set's tab. If it's empty, the
	// tab has the Name.
	Label  string
	Glyphs []Glyph
}

func (s *Set) label() string {
	if s.Label != "" {
		return s.Label
	}
	return s.Name
}

// base is what a mark that goes on another character is shown on.
const base = "◌"

// blank is the pattern of braille without a dot, which is as empty as a space.
const blank = '\u2800'

// split reports whether a terminal in which g takes width cells draws the characters of
// an emoji next to each other, as those do that don't know that they're one.
func (g Glyph) split(width int) bool { return width > 2 && g.Width() <= 2 }

// face returns what shows for g in the grid. stand reports whether that stands in
// for a glyph that doesn't show on its own, or not as one. width is the glyph's.
func (g Glyph) face(st *Styles, width int) (face string, stand bool) {
	if r, n := utf8.DecodeRuneInString(g.Text); n == len(g.Text) {
		switch {
		case r > ' ' && r < unicode.MaxASCII:
			return g.Text, false
		case unicode.Is(unicode.Zs, r), r == blank:
			return st.Space, true
		case unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp):
			return st.Hidden, true
		case unicode.Is(unicode.M, r):
			return base + g.Text, false
		}
	}
	switch {
	case width == 0:
		return st.Hidden, true
	case g.split(width):
		// The first character says the most, such as the hand of one in a skin tone.
		_, n := utf8.DecodeRuneInString(g.Text)
		if strings.HasPrefix(g.Text[n:], "\ufe0f") {
			n += len("\ufe0f")
		}
		return g.Text[:n], true
	}
	return g.Text, false
}
