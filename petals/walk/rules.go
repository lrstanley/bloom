// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package walk

import (
	"io"
	"io/fs"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The names that git gives a meaning.
const (
	gitDir         = ".git"
	ignoreFile     = ".gitignore"
	attributesFile = ".gitattributes"
)

// mostRules is how many bytes of a .gitignore or .gitattributes file are read.
const mostRules = 1 << 20

// rules are the patterns that apply to what's in a directory: those of the files in it, and
// then those of the directories above it. A nil one has none.
type rules struct {
	up     *rules
	prefix int // how much of a path goes before what the patterns are matched to
	ignore []pattern
	attrs  []attrs
	// unsets is whether one of attrs here or above turns an attribute off.
	unsets bool
}

// state is whether an attribute is on, off, or not mentioned.
type state int8

const (
	off state = iota - 1
	unset
	on
)

// attrs are the attributes in a line of a .gitattributes file.
type attrs struct {
	pattern

	generated, vendored state
}

// with returns r with the patterns of the files in dir added, of those that are there.
func (r *rules) with(fsys fs.FS, dir string, ignore, attributes bool) *rules {
	if !ignore && !attributes {
		return r
	}
	next := &rules{up: r, unsets: r != nil && r.unsets}
	if dir != "." {
		next.prefix = len(dir) + 1
	}
	if ignore {
		for line := range strings.Lines(readStart(fsys, join(dir, ignoreFile), mostRules)) {
			if p, ok := parseIgnore(line); ok {
				next.ignore = append(next.ignore, p)
			}
		}
	}
	if attributes {
		for line := range strings.Lines(readStart(fsys, join(dir, attributesFile), mostRules)) {
			if a, ok := parseAttributes(line); ok {
				next.attrs = append(next.attrs, a)
				next.unsets = next.unsets || a.generated == off || a.vendored == off
			}
		}
	}
	return next
}

// ignored reports whether the path p is ignored. The last pattern that matches decides, and
// those in the directories below go before those above.
func (r *rules) ignored(p, name string, dir bool) bool {
	for ; r != nil; r = r.up {
		rel := p[r.prefix:]
		for i := len(r.ignore) - 1; i >= 0; i-- {
			if r.ignore[i].matches(rel, name, dir) {
				return !r.ignore[i].not
			}
		}
	}
	return false
}

// attributes reports whether p is generated or vendored, and on its own, whether it's
// generated.
func (r *rules) attributes(p, name string, dir bool) (marked bool, generated state) {
	if r == nil || dir && r.unsets {
		// The patterns are for files. One that ends in "/**" covers all of a directory, but
		// only as long as no other takes some of it out.
		return false, unset
	}
	vendored := unset
	for ; r != nil && (generated == unset || vendored == unset); r = r.up {
		rel := p[r.prefix:]
		for i := len(r.attrs) - 1; i >= 0; i-- {
			a := &r.attrs[i]
			if !a.matches(rel, name, dir) || dir && !strings.HasSuffix(a.text, "/**") {
				continue
			}
			if generated == unset {
				generated = a.generated
			}
			if vendored == unset {
				vendored = a.vendored
			}
		}
	}
	return generated == on || vendored == on, generated
}

// pattern is a pattern of git's, ready to match.
type pattern struct {
	text string
	kind kind
	not  bool // what matches isn't ignored
	dirs bool // it's only for directories
	path bool // it's for the whole path, rather than the name
}

// kind is how a pattern is matched. Most are names or extensions, which don't need glob.
type kind uint8

const (
	isGlob kind = iota
	isText      // text is all of it
	isEnd       // text comes after a "*"
)

// parseIgnore returns the pattern in a line of a .gitignore file, if there's one.
func parseIgnore(line string) (pattern, bool) {
	line = strings.TrimRight(line, "\r\n")
	// Spaces at the end don't count, unless there's a backslash before them.
	for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, `\ `) {
		line = line[:len(line)-1]
	}
	if line == "" || line[0] == '#' {
		return pattern{}, false
	}
	text, not := strings.CutPrefix(line, "!")
	p, ok := newPattern(text)
	p.not = not
	return p, ok
}

// parseAttributes returns what a line of a .gitattributes file says, if it's about an
// attribute that matters here.
func parseAttributes(line string) (attrs, bool) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' || strings.HasPrefix(line, "[attr]") {
		return attrs{}, false
	}
	var text, rest string
	if q, err := strconv.QuotedPrefix(line); err == nil {
		text, err = strconv.Unquote(q)
		if rest = line[len(q):]; err != nil {
			return attrs{}, false
		}
	} else if i := strings.IndexAny(line, " \t"); i >= 0 {
		text, rest = line[:i], line[i:]
	}
	var a attrs
	for field := range strings.FieldsSeq(rest) {
		st := on
		if name, ok := strings.CutPrefix(field, "-"); ok {
			field, st = name, off
		}
		name, value, _ := strings.Cut(field, "=")
		if value == "false" {
			st = off
		}
		switch name {
		case "linguist-generated":
			a.generated = st
		case "linguist-vendored":
			a.vendored = st
		}
	}
	if a.generated == unset && a.vendored == unset {
		return attrs{}, false
	}
	p, ok := newPattern(text)
	a.pattern = p
	return a, ok && !p.dirs // git gives a pattern for directories no meaning here
}

func newPattern(text string) (pattern, bool) {
	var p pattern
	text, p.dirs = strings.CutSuffix(text, "/")
	// A name matches at any depth, and so does one after "**/".
	for strings.HasPrefix(text, "**/") && strings.IndexByte(text[3:], '/') < 0 {
		text = text[3:]
	}
	p.path = strings.IndexByte(text, '/') >= 0
	text = strings.TrimPrefix(text, "/")
	const special = `*?[\`
	switch end := strings.TrimPrefix(text, "*"); {
	case text == "":
		return p, false
	case !strings.ContainsAny(text, special):
		p.kind = isText
	case !p.path && !strings.ContainsAny(end, special):
		p.kind, text = isEnd, end
	}
	p.text = text
	return p, true
}

// matches reports whether p matches the path rel, whose last part is name.
func (p *pattern) matches(rel, name string, dir bool) bool {
	if p.dirs && !dir {
		return false
	}
	if p.path {
		name = rel
	}
	switch p.kind {
	case isText:
		return name == p.text
	case isEnd:
		return strings.HasSuffix(name, p.text)
	case isGlob:
	}
	return glob(p.text, name)
}

// glob reports whether pattern matches all of s. A "*" stands for anything but a slash, a
// "?" for one character, and "[a-z]" for one of several. A "**" in place of a directory
// stands for any number of them, and at the end, for anything.
//
// When the rest doesn't match, only the last "*" and the last "**" take in more, because one
// before those can't help. So however many there are, it takes at most as many steps as the
// lengths of both multiplied.
func glob(pattern, s string) bool {
	const none = -1
	star, starAt := none, 0 // after the last "*", and how much of s it took in
	deep, deepAt := none, 0 // and for "**/"
	for p, i := 0, 0; ; {
		if p < len(pattern) {
			c := pattern[p]
			if c == '*' {
				first := p == 0 || pattern[p-1] == '/'
				switch {
				case first && pattern[p:] == "**":
					return true
				case first && strings.HasPrefix(pattern[p:], "**/"):
					p += 3
					deep, deepAt, star = p, i, none
				default:
					p++
					star, starAt = p, i
				}
				continue
			}
			if i < len(s) {
				if n, size := one(pattern[p:], s[i:]); n > 0 {
					p += n
					i += size
					continue
				}
			}
		} else if i == len(s) {
			return true
		}
		switch {
		case star != none && starAt < len(s) && s[starAt] != '/':
			starAt++
			p, i = star, starAt
		case deep != none:
			next := strings.IndexByte(s[deepAt:], '/')
			if next < 0 {
				return false
			}
			deepAt += next + 1
			p, i, star = deep, deepAt, none
		default:
			return false
		}
	}
}

// one matches the first character of s with what the pattern starts with. It returns how long
// both are, or 0 if they don't match.
func one(pattern, s string) (n, size int) {
	switch pattern[0] {
	case '?':
		if s[0] == '/' {
			return 0, 0
		}
		_, size = utf8.DecodeRuneInString(s)
		return 1, size
	case '[':
		return set(pattern, s)
	case '\\':
		if len(pattern) > 1 && pattern[1] == s[0] {
			return 2, 1
		}
		return 0, 0
	}
	if pattern[0] == s[0] {
		return 1, 1
	}
	return 0, 0
}

// set is [one] for a pattern that starts with characters in brackets.
func set(pattern, s string) (n, size int) {
	r, size := utf8.DecodeRuneInString(s)
	n = 1
	not := n < len(pattern) && (pattern[n] == '!' || pattern[n] == '^')
	if not {
		n++
	}
	next := func() rune {
		if pattern[n] == '\\' && n+1 < len(pattern) {
			n++
		}
		c, w := utf8.DecodeRuneInString(pattern[n:])
		n += w
		return c
	}
	found := false
	for first := n; ; {
		if n >= len(pattern) {
			return 0, 0 // it isn't closed
		}
		if pattern[n] == ']' && n > first {
			break
		}
		lo := next()
		hi := lo
		if n+1 < len(pattern) && pattern[n] == '-' && pattern[n+1] != ']' {
			n++
			hi = next()
		}
		found = found || lo <= r && r <= hi
	}
	if found == not || r == '/' {
		return 0, 0
	}
	return n + 1, size
}

// readStart returns at most the first most bytes of a file, or what can be read of them, without
// the mark that some editors put before UTF-8.
func readStart(fsys fs.FS, name string, most int64) string {
	f, err := fsys.Open(name)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, most))
	return strings.TrimPrefix(string(b), "\ufeff")
}
