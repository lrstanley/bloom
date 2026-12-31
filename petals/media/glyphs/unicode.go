// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"compress/bzip2"
	_ "embed"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
)

//go:generate go run ./internal/gen

// names are the names of the characters, as package internal/gen writes them. The
// linker leaves them out of a program that uses none of the functions below.
//
//go:embed data/names.bz2
var names string

// symbols are the blocks of [Symbols], in order, with their labels.
var symbols = [...]struct{ name, label string }{
	{"Box Drawing", "Box"},
	{"Block Elements", "Blocks"},
	{"Braille Patterns", "Braille"},
	{"Arrows", ""},
	{"Geometric Shapes", "Shapes"},
	{"Miscellaneous Symbols", "Symbols"},
	{"Dingbats", ""},
	{"Miscellaneous Technical", "Technical"},
	{"Mathematical Operators", "Math"},
	{"General Punctuation", "Punctuation"},
	{"Currency Symbols", "Currency"},
	{"Letterlike Symbols", "Letterlike"},
	{"Number Forms", "Numbers"},
	{"Superscripts and Subscripts", "Scripts"},
	{"Enclosed Alphanumerics", "Enclosed"},
	{"Latin-1 Supplement", "Latin-1"},
	{"Supplemental Arrows-A", "Arrows A"},
	{"Supplemental Arrows-B", "Arrows B"},
	{"Miscellaneous Symbols and Arrows", "Arrows C"},
	{"Symbols for Legacy Computing", "Legacy"},
}

// Symbols returns the blocks of Unicode with what a program for the terminal is
// drawn with, such as lines, blocks, braille, arrows and shapes, and with other
// symbols that many fonts have.
func Symbols() []Set {
	out := make([]Set, 0, len(symbols))
	for _, s := range &symbols {
		if set, ok := Block(s.name); ok {
			set.Label = s.label
			out = append(out, set)
		}
	}
	return out
}

// Block returns the block of Unicode with the given name, such as "Box Drawing", and
// whether the package has it (see [Blocks]).
func Block(name string) (Set, bool) {
	all := blocks()
	if i := slices.IndexFunc(all, func(s Set) bool { return s.Name == name }); i >= 0 {
		return all[i], true
	}
	return Set{}, false
}

// Blocks returns the blocks of Unicode that the package has, in the order of the code
// points: those of symbols, and of the letters of Europe. It leaves out other scripts,
// to stay small, and the blocks of pictures, which are in [Emoji]. Characters without a
// name of their own, such as controls, aren't in it either.
//
// The characters are shared between all that ask for them. Don't change them.
func Blocks() []Set { return slices.Clone(blocks()) }

var (
	reading sync.Once
	known   []Set
)

// blocks reads the names, once. A variable with a [sync.OnceValue] would keep them in
// every program that has the package.
func blocks() []Set {
	reading.Do(func() { known = parse(unpack(names)) })
	return known
}

// unpack decompresses an embedded file. A test checks that each can be read.
func unpack(data string) string {
	var text strings.Builder
	if _, err := io.Copy(&text, bzip2.NewReader(strings.NewReader(data))); err != nil { //nolint:gosec // it's embedded.
		return ""
	}
	return text.String()
}

// parse returns the blocks in text, whose format is that of package internal/gen.
func parse(text string) []Set {
	var out []Set
	// The glyphs of all blocks are in one slice, and those of a block are a part.
	all := make([]Glyph, 0, strings.Count(text, "\n"))
	next, from := rune(0), 0
	end := func() {
		if len(out) > 0 {
			out[len(out)-1].Glyphs = all[from:len(all):len(all)]
		}
		from = len(all)
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		switch line[0] {
		case '=':
			end()
			out = append(out, Set{Name: line[1:]})
		case '>':
			code, err := strconv.ParseInt(line[1:], 16, 32)
			if err != nil {
				return nil
			}
			next = rune(code)
		default:
			name, old, _ := strings.Cut(line, ";")
			all = append(all, Glyph{Text: string(next), Name: name, Keywords: old})
			next++
		}
	}
	end()
	return out
}
