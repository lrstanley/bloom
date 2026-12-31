// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package escape tells which escape sequences in text are safe to decode and
// to draw.
package escape

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/parser"
)

// PassThrough reports whether seq, a whole escape sequence, is an APC, DCS,
// SOS, or PM command ended by ST. The canvas keeps such a sequence in its
// cells when it parses a string, and writes it to the terminal unchanged.
func PassThrough(seq string) bool {
	if !ansi.HasApcPrefix(seq) && !ansi.HasDcsPrefix(seq) &&
		!ansi.HasSosPrefix(seq) && !ansi.HasPmPrefix(seq) {
		return false
	}
	n := len(seq)
	return n >= 2 && seq[n-2] == ansi.ESC && seq[n-1] == '\\'
}

// IsC1 reports whether glyph, as decoded from a string, is a C1 control
// character encoded as UTF-8. Such a character takes no cells, but a
// terminal may read it as the start of a sequence. For example, U+009F
// starts an APC.
func IsC1(glyph string) bool {
	return len(glyph) >= 2 && glyph[0] == 0xc2 && glyph[1] >= 0x80 && glyph[1] < 0xa0
}

// Overflows reports whether s starts with a control sequence (CSI) or a
// device control string (DCS) with more parameters than an [ansi.Parser]
// holds. Such a sequence must be decoded without a parser, or not at all.
// Decoding it with one panics in x/ansi before v0.12.0, and loses the extra
// parameters in later versions.
func Overflows(s string) bool {
	i := introducer(s)
	if i == 0 {
		return false
	}
	// Read the body as the decoder does: markers first, then parameters. A
	// marker or an intermediate byte after the parameters ends them.
	for i < len(s) && s[i] >= '<' && s[i] <= '?' {
		i++
	}
	seps := 0
	for ; i < len(s) && s[i] >= '0' && s[i] <= ';'; i++ {
		if s[i] == ';' || s[i] == ':' {
			seps++
			if seps >= parser.MaxParamsSize-1 {
				return true
			}
		}
	}
	return false
}

// introducer returns the length of the CSI or DCS introducer that s starts
// with, or 0 if there is none. The introducer is either one byte or an
// escape followed by "[" or "P". The decoder also accepts intermediate bytes
// between those two, as in "\x1b [".
func introducer(s string) int {
	if s != "" && (s[0] == ansi.CSI || s[0] == ansi.DCS) {
		return 1
	}
	if s == "" || s[0] != ansi.ESC {
		return 0
	}
	i := 1
	for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2f {
		i++
	}
	if i < len(s) && (s[i] == '[' || s[i] == 'P') {
		return i + 1
	}
	return 0
}

// DropOverflows returns s without the sequences that [Overflows] reports, so
// that s can be parsed. Sequences are split where the decoder splits them.
// It returns s itself when there is nothing to drop.
func DropOverflows(s string) string {
	if !mayOverflow(s) {
		return s
	}
	out := make([]byte, 0, len(s))
	// cut holds where each unfinished sequence at the end of out starts. The
	// decoder drops an unfinished sequence. But if the sequence after it is
	// removed, it would join the text that follows. For example, the first
	// "\x9b" of "\x9b\x9b;...;A;...;0m" would join ";...;0m".
	var buf [8]int
	cut := buf[:0]
	var state byte
	for i := 0; i < len(s); {
		seq, _, n, next := ansi.DecodeSequence(s[i:], state, nil)
		if n <= 0 {
			seq, n = s[i:i+1], 1
		}
		state = next
		i += n
		switch {
		case Overflows(seq):
			if len(cut) > 0 {
				out = out[:cut[0]]
				cut = cut[:0]
			}
			continue
		case unfinished(seq):
			cut = append(cut, len(out))
		default:
			cut = cut[:0]
		}
		out = append(out, seq...)
	}
	return string(out)
}

// mayOverflow reports whether [Overflows] is true of s from any of its bytes
// on. It checks even bytes inside a character, which costs less than decoding
// the characters, and only means that some strings are decoded for nothing.
func mayOverflow(s string) bool {
	for i := range len(s) {
		if c := s[i]; (c == ansi.ESC || c == ansi.CSI || c == ansi.DCS) && Overflows(s[i:]) {
			return true
		}
	}
	return false
}

// unfinished reports whether seq, as split by the decoder, is a sequence
// that was cut short.
func unfinished(seq string) bool {
	if seq == "" || (seq[0] != ansi.ESC && seq[0] < 0x80) {
		return false
	}
	_, _, n, state := ansi.DecodeSequence(seq, 0, nil)
	return n >= len(seq) && state != 0
}

// OSCEnd returns the index past the end of the operating system command
// (OSC) whose contents start at s[i]. It returns -1 unless the command ends
// with BEL or ST and holds only printable ASCII before that.
func OSCEnd(s string, i int) int {
	for j := i; j < len(s); j++ {
		switch c := s[j]; {
		case c == 0x07:
			return j + 1
		case c == ansi.ESC:
			if j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
			return -1
		case c < 0x20 || c >= 0x7f:
			return -1
		}
	}
	return -1
}

// linkData is how many bytes of a hyperlink a parser from [ansi.GetParser]
// holds. The parser cuts off a longer hyperlink, perhaps inside a character.
const linkData = 4 << 10

// CleanLink reports whether seq, a hyperlink (OSC 8), holds only printable
// characters between its introducer and its terminator, if it has one.
// Writing such a hyperlink to the terminal again cannot end it early or
// start another sequence inside it.
//
// It reports false for a character that has the byte of a one-byte ST in it,
// such as "✛". The decoder reads the whole character, but a terminal that
// goes byte by byte ends the hyperlink there, and takes the rest for a command.
func CleanLink(seq string) bool {
	switch {
	case strings.HasPrefix(seq, "\x1b]"):
		seq = seq[2:]
	case seq != "" && seq[0] == ansi.OSC:
		seq = seq[1:]
	}
	switch {
	case strings.HasSuffix(seq, "\x1b\\"):
		seq = seq[:len(seq)-2]
	case strings.HasSuffix(seq, "\x07"), strings.HasSuffix(seq, "\x9c"):
		seq = seq[:len(seq)-1]
	}
	if len(seq) > linkData || strings.IndexByte(seq, ansi.ST) >= 0 {
		return false
	}
	for i := 0; i < len(seq); {
		c := seq[i]
		if c < utf8.RuneSelf {
			if c < 0x20 || c == 0x7f {
				return false
			}
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(seq[i:])
		if r == utf8.RuneError && n == 1 || r < 0xa0 {
			return false
		}
		i += n
	}
	return true
}
