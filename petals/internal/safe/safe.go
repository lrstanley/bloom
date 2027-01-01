// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package safe makes text that can come from anywhere, such as a file's name or
// a server's error, safe to show.
package safe

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Line returns s as one line that is safe to show and that hides nothing.
// A control character becomes its symbol, such as "␛" for escape, so no
// terminal command or style in s has an effect. A character that reorders the
// text around it, or that can't be seen, becomes its code, such as "<U+202E>".
// Bytes that aren't UTF-8 become "�".
func Line(s string) string { return clean(s, false) }

// Lines is [Line], but leaves line breaks and tabs as they are.
func Lines(s string) string { return clean(s, true) }

var (
	// sgr matches the sequences that style text.
	sgr = regexp.MustCompile("\x1b\\[[0-9;:]*m")
	// styledCR matches the end of a line of a file from Windows, if a style ends in it.
	styledCR = regexp.MustCompile("\r((?:\x1b\\[[0-9;:]*m)+\n)")
)

// Styled is [Lines], but leaves styles as they are too. Only the sequences of
// styles are kept, not those of links or anything else.
func Styled(s string) string {
	s = styledCR.ReplaceAllString(s, "$1")
	var b strings.Builder
	from := 0
	for _, at := range sgr.FindAllStringIndex(s, -1) {
		b.WriteString(Lines(s[from:at[0]]))
		b.WriteString(s[at[0]:at[1]])
		from = at[1]
	}
	if from == 0 {
		return Lines(s)
	}
	b.WriteString(Lines(s[from:]))
	return b.String()
}

// Reason returns err in a few words, without the path it's about, which the
// screen already shows.
func Reason(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "took too long to read"
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case errors.Is(err, fs.ErrNotExist):
		return "not found"
	}
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		err = pe.Err
	}
	return Line(err.Error())
}

// clean is Line, or with lines set, Lines.
func clean(s string, lines bool) string {
	if plain(s, lines) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 16)
	for i, r := range s {
		switch {
		case lines && (r == '\n' || r == '\t'):
			b.WriteRune(r)
		case lines && r == '\r' && strings.HasPrefix(s[i+1:], "\n"):
			// The end of a line of a file from Windows.
		case r < 0x20:
			b.WriteRune('\u2400' + r)
		case r == 0x7f:
			b.WriteRune('\u2421')
		case deceives(r):
			fmt.Fprintf(&b, "<U+%04X>", r)
		default:
			b.WriteRune(r) // utf8.RuneError for a byte that isn't UTF-8
		}
	}
	return b.String()
}

// plain reports whether clean would leave s as it is. Nearly all text is.
func plain(s string, lines bool) bool {
	for i, r := range s {
		switch {
		case r >= 0x20 && r < 0x7f, lines && (r == '\n' || r == '\t'):
		case r < 0xa0, deceives(r):
			return false
		case r == utf8.RuneError:
			if _, n := utf8.DecodeRuneInString(s[i:]); n == 1 {
				return false
			}
		}
	}
	return true
}

// deceives reports whether r makes text look like other text: a C1 control
// character, which some terminals take as a command, one that changes the
// direction of the text, or one that can't be seen. Those that join letters and
// emoji are left alone, because ordinary text needs them.
func deceives(r rune) bool {
	switch {
	case r < 0x80:
		return false
	case r < 0xa0,
		r == 0x200b, r == 0xfeff, // spaces without a width
		r == 0x2028, r == 0x2029, // breaks that only some programs make
		r >= 0x2060 && r <= 0x2064,
		r >= 0xe0000 && r <= 0xe007f: // tags, which can spell out hidden text
		return true
	}
	return unicode.Is(unicode.Bidi_Control, r)
}
