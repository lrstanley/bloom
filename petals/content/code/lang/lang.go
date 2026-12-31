// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

import (
	"path"
	"slices"
	"strings"
	"sync"

	"bloomfx.dev/petals/content/code/syntax"
)

// Language is how a language is written. It implements [syntax.Highlighter]. Don't change
// one once it's used, or copy it.
//
// Lists of words are separated by spaces.
type Language struct {
	// Name is what the language is called, in lower case, such as "go". Aliases are its
	// other names, such as "golang", for example after ``` in Markdown.
	Name    string
	Aliases []string
	// Files are the patterns of the names of its files (see [path.Match]), such as
	// "*.go". Programs are those that run it, as in a script that starts with
	// "#!/bin/sh".
	Files, Programs []string

	// LineComment starts a comment up to the end of the line, such as "//". An editor
	// also comments lines out with it. LineComments are others that do.
	LineComment  string
	LineComments []string
	// SpacedComments are for a language where a line comment only starts after a space,
	// or at the start of a line.
	SpacedComments bool
	// BlockComments are the starts and ends of comments that can have several lines.
	// NestedComments are for a language where they can be inside each other.
	BlockComments  [][2]string
	NestedComments bool

	// Strings are how strings start and end. If several could start at the same place,
	// the first one does. Prefixes are the words that can go before one, such as "f" in
	// Python. One with an r makes it raw, and one with an f has code between { and } in it.
	Strings  []String
	Prefixes string
	// HereDoc starts a string whose end is named after it, such as "<<".
	HereDoc string
	// Regexps are for a language with patterns such as /a.b/.
	Regexps bool

	// Keywords, Types, Constants and Functions are the names that mean something in the
	// language.
	Keywords, Types, Constants, Functions string
	// FirstKeywords has Keywords only count at the start of a line, as in a Dockerfile.
	FirstKeywords bool
	// NameFunctions and NameTypes are the keywords before a name that's a function's or a
	// type's, such as "func" and "class".
	NameFunctions, NameTypes string
	// IgnoreCase is for a language where "SELECT" is the same as "select".
	IgnoreCase bool
	// NameChars are the characters that names can have, besides letters, digits and "_".
	NameChars string

	// Calls has a name before "(" be a function, Macros one before "!", and Capitals one
	// that starts with a capital a type, or a constant if it's all capitals. Upper only has
	// those in capitals be constants.
	Calls, Macros, Capitals, Upper bool
	// Heads has the name after a "(" be a function, as in Lisp.
	Heads bool
	// TypeBefore is for a language where a type is right before the name of a value, as in
	// "point p", and TypeAfter for one where it's right after it, as in "p point".
	TypeBefore, TypeAfter bool
	// CapitalFunctions is for a language whose functions start with a capital too, such
	// as C#.
	CapitalFunctions bool
	// Variables are the characters that start a variable, such as "$", Attributes those
	// that start an attribute or a decorator, such as "@", and Symbols those that start a
	// name that's a constant, such as ":" in Ruby.
	Variables, Attributes, Symbols string
	// Directive starts a line that's for another program than the compiler, such as "#"
	// in C.
	Directive string
	// Lifetimes are for a language where 'a isn't the start of a string.
	Lifetimes bool
	// Keys are the characters after a name or a string that make it a key, such as ":".
	Keys string
	// Sections has "[name]" on its own line be a heading, and Targets the names before a
	// ":" at the start of a line.
	Sections, Targets bool

	// Indent is a level of indentation in new files. By default, an editor takes it from
	// the text. IndentAfter are the characters at the end of a line that have the next
	// one indented more. The default is "{[(".
	Indent, IndentAfter string

	// firstComments has a line comment only start at the start of a line, and transposes
	// has a ' after a name or a closing bracket not start a string.
	firstComments, transposes bool

	lex   func(l *Language, prev syntax.State, line string, dst []syntax.Token) ([]syntax.Token, syntax.State)
	once  sync.Once
	table *table // made once it's used
}

// String is how a kind of string is written.
type String struct {
	Open, Close string
	// Raw is for one without escapes, and Doubled for one where two of Close stand for
	// one in it.
	Raw, Doubled bool
	// Lines is for one that can have several lines.
	Lines bool
	// Format has a verb such as "%d" be an escape.
	Format bool
	// Variables has the [Language.Variables] in it be variables. Code is the start and the
	// end of code in it, such as "${" and "}", which ends on the same line. Placeholders is
	// for one where that isn't code, but says what's put there, such as "{name:?}" in Rust.
	Variables    bool
	Code         [2]string
	Placeholders bool
}

// Text is text in no language. Nothing in it is highlighted.
var Text = &Language{
	Name: "text", Aliases: []string{"plain", "txt"}, Files: []string{"*.txt"},
	lex: func(_ *Language, _ syntax.State, _ string, dst []syntax.Token) ([]syntax.Token, syntax.State) {
		return dst, 0
	},
}

// All returns every language of the package, by name.
func All() []*Language { return slices.Clone(all()) }

// all is sorted by name. It's not a list, since [Markdown] is in it and looks through it.
var all = sync.OnceValue(func() []*Language {
	out := []*Language{
		Text, Go, C, CPP, CSharp, Java, Kotlin, Swift, Rust, Zig, Dart, Scala, JavaScript, TypeScript, PHP, Python,
		Ruby, Lua, Perl, Elixir, Haskell, Shell, PowerShell, SQL, JSON, YAML, TOML, INI, HCL, Nix, Protobuf, GraphQL,
		HTML, XML, CSS, SCSS, Markdown, Diff, Makefile, Dockerfile, R, Julia,
	}
	out = append(out, more()...)
	slices.SortFunc(out, func(a, b *Language) int { return strings.Compare(a.Name, b.Name) })
	return out
})

// Find returns the language called name, such as "go" or "js", or [Text] if there's none.
// Case doesn't matter.
func Find(name string) *Language {
	if l := find(name); l != nil {
		return l
	}
	return Text
}

func find(name string) *Language {
	x := index()
	if l := x.names[name]; l != nil {
		return l
	}
	return x.names[strings.ToLower(name)]
}

// For returns the language of the file called name, such as "src/main.go", or [Text] if
// it's not known. A whole name comes before the end of one, so that "nginx.conf" isn't just
// some "*.conf".
func For(name string) *Language {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	x := index()
	if l := x.exact.find(name); l != nil {
		return l
	}
	if l := x.lower.find(strings.ToLower(name)); l != nil {
		return l
	}
	return Text
}

// files are the names of the files of the languages.
type files struct {
	names    map[string]*Language // whole names
	ends     map[string]*Language // what follows the star of patterns like *.go
	patterns []pattern            // the others
}

type pattern struct {
	of   *Language
	text string
}

func (f *files) add(l *Language, text string) {
	end, starts := strings.CutPrefix(text, "*")
	switch {
	case strings.ContainsAny(end, `*?[\`) || starts && !strings.HasPrefix(end, "."):
		f.patterns = append(f.patterns, pattern{of: l, text: text})
	case starts && f.ends[end] == nil:
		f.ends[end] = l
	case !starts && f.names[text] == nil:
		f.names[text] = l
	}
}

func (f *files) find(name string) *Language {
	if l := f.names[name]; l != nil {
		return l
	}
	for _, p := range f.patterns {
		if ok, _ := path.Match(p.text, name); ok {
			return p.of
		}
	}
	for i := range len(name) {
		if name[i] == '.' && f.ends[name[i:]] != nil {
			return f.ends[name[i:]]
		}
	}
	return nil
}

// finder finds the languages.
type finder struct {
	names        map[string]*Language // with the aliases
	programs     map[string]*Language
	exact, lower files
}

var index = sync.OnceValue(func() *finder {
	x := &finder{
		names: map[string]*Language{}, programs: map[string]*Language{},
		exact: files{names: map[string]*Language{}, ends: map[string]*Language{}},
		lower: files{names: map[string]*Language{}, ends: map[string]*Language{}},
	}
	for _, l := range all() {
		x.names[l.Name] = l
		for _, name := range l.Aliases {
			x.names[name] = l
		}
		for _, program := range l.Programs {
			x.programs[program] = l
		}
		for _, text := range l.Files {
			x.exact.add(l, text)
			x.lower.add(l, strings.ToLower(text))
		}
	}
	return x
})

// Detect is [For] for a file whose text is known. If the name doesn't tell, the first line
// may, such as "#!/usr/bin/env python3" or "<?xml".
func Detect(name, text string) *Language {
	if l := For(name); l != Text {
		return l
	}
	line, _, _ := strings.Cut(text, "\n")
	line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	if script, ok := strings.CutPrefix(line, "#!"); ok {
		for word := range strings.FieldsSeq(script) {
			word = strings.TrimRight(path.Base(word), "0123456789.")
			if l := index().programs[word]; l != nil {
				return l
			}
		}
		return Text
	}
	lower := strings.ToLower(line)
	switch {
	case strings.HasPrefix(lower, "<?xml"):
		return XML
	case strings.HasPrefix(lower, "<!doctype html"), strings.HasPrefix(lower, "<html"):
		return HTML
	case strings.HasPrefix(lower, "<?php"):
		return PHP
	case strings.HasPrefix(line, "diff --git "), strings.HasPrefix(line, "--- a/"):
		return Diff
	case line == dashes, strings.HasPrefix(line, "%YAML"):
		return YAML
	}
	return Text
}

// Line implements [syntax.Highlighter].
func (l *Language) Line(prev syntax.State, line string, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	if l.lex != nil {
		return l.lex(l, prev, line, dst)
	}
	return l.line(prev, line, dst)
}
