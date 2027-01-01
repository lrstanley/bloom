// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package safe

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	zwnj      = 0x200c  // keeps letters from joining, in Persian for example
	zwj       = 0x200d  // joins letters, and emoji into one
	blackFlag = 0x1f3f4 // starts the flag of a part of a country
	endTag    = 0xe007f
)

// flags are the tags after a [blackFlag] that make a flag: England's, Scotland's
// and Wales's. They're the only ones there are.
var flags = []string{tags("gbeng"), tags("gbsct"), tags("gbwls")}

// tags returns s in tag characters, with the one that ends them.
func tags(s string) string {
	var b strings.Builder
	for _, r := range s {
		b.WriteRune(0xe0000 + r)
	}
	b.WriteRune(endTag)
	return b.String()
}

// Visible returns s without the characters that can't be seen, and how many those
// were. They can hide text from someone who pastes it, such as instructions to
// a language model. Those that change the direction of the text go too, since they
// can show it in another order than it's in.
//
// What ordinary text needs stays: the joiners and selectors in emoji and in scripts
// such as Arabic and Hindi, if they come after a character that they can act on. So
// does a control character, which isn't what this is about.
//
// prev is the character that s goes after, or 0 if there's none.
func Visible(s string, prev rune) (seen string, dropped int) {
	if !strings.ContainsFunc(s, unseen) {
		return s, 0
	}
	var b strings.Builder
	b.Grow(len(s))
	n := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == blackFlag {
			if f := flag(s[i+size:]); f != "" {
				b.WriteString(s[i : i+size+len(f)])
				i, prev = i+size+len(f), endTag
				continue
			}
		}
		if unseen(r) && !needed(r, prev) {
			n++
		} else {
			b.WriteString(s[i : i+size]) // not r, which isn't what an invalid byte was
			prev = r
		}
		i += size
	}
	return b.String(), n
}

// flag returns the tags that s starts with, if they make a flag.
func flag(s string) string {
	for _, f := range flags {
		if strings.HasPrefix(s, f) {
			return f
		}
	}
	return ""
}

// unseen reports whether r is a character without a look of its own.
func unseen(r rune) bool {
	switch {
	case r < 0x80, unicode.IsControl(r):
		return false
	case r == 0x034f, // joins what's sorted together
		r == 0x115f, r == 0x1160, r == 0x3164, r == 0xffa0, // fillers, which are letters
		r == 0x17b4, r == 0x17b5, // vowels that aren't written
		r == 0x2800: // a pattern of braille without a dot
		return true
	}
	return unicode.In(r, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point) && !written(r)
}

// written reports whether r is one of the format characters that are drawn, such as
// the sign before a number in Arabic.
func written(r rune) bool { return unicode.Is(unicode.Prepended_Concatenation_Mark, r) }

// needed reports whether r, which can't be seen, does something after prev.
func needed(r, prev rune) bool {
	switch {
	case r == zwj:
		return pictured(prev) || joins(prev)
	case r == zwnj:
		return joins(prev)
	case r == 0xfe0e || r == 0xfe0f: // as text, or as an emoji
		return pictured(prev) && prev != 0xfe0f || prev == '#' || prev == '*' || prev >= '0' && prev <= '9'
	case r >= 0xe0100 && r <= 0xe01ef: // another form of the character
		return unicode.Is(unicode.Han, prev)
	case r >= 0x180b && r <= 0x180f:
		return unicode.Is(unicode.Mongolian, prev) && !unseen(prev)
	}
	return false
}

// pictured reports whether r can be in an emoji, before a joiner or a selector.
func pictured(r rune) bool {
	return r == 0xfe0f || r >= 0x80 && unicode.In(r, unicode.So, unicode.Sm, unicode.Po, unicode.Pd) ||
		r >= 0x1f3fb && r <= 0x1f3ff || // the skin tones
		r == 0xa9 || r == 0xae || r >= 0x2190 && r <= 0x21ff || r >= 0x25a0 && r <= 0x25ff
}

// joins reports whether r is of a script whose letters are written joined, or is a mark on one.
func joins(r rune) bool {
	return unicode.In(r, unicode.Arabic, unicode.Syriac, unicode.Mongolian, unicode.Nko, unicode.Mandaic, unicode.Adlam,
		unicode.Hanifi_Rohingya, unicode.Devanagari, unicode.Bengali, unicode.Gurmukhi, unicode.Gujarati, unicode.Oriya,
		unicode.Tamil, unicode.Telugu, unicode.Kannada, unicode.Malayalam, unicode.Sinhala, unicode.Khmer, unicode.Myanmar,
		unicode.Tibetan, unicode.Balinese, unicode.Javanese) && !unseen(r)
}
