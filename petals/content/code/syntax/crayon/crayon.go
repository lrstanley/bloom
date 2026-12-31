// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package crayon

import (
	"strings"

	"bloomfx.dev/petals/content/code/syntax"
	"samouly.fun/crayon"
)

// For returns a highlighter for the file called name, such as "main.go". It highlights
// nothing if crayon doesn't know the file.
func For(name string) syntax.Highlighter { return New(crayon.Detect(name, "")) }

// Find returns a highlighter for a language by its name, such as "go". It highlights
// nothing if crayon doesn't know the language.
func Find(name string) syntax.Highlighter { return New(crayon.Lookup(name)) }

// Detect is [For] for a file whose text is known. If its name doesn't tell the language, the
// text may.
func Detect(name, text string) syntax.Highlighter {
	if l := crayon.Detect(name, ""); l != nil {
		return New(l)
	}
	return New(crayon.DetectContent(name, text[:min(len(text), detectBytes)]))
}

// detectBytes is how much of a text is looked at for its language.
const detectBytes = 4096

// New returns a highlighter for a language of crayon. A nil one highlights nothing. Use one
// for each text.
func New(l *crayon.Language) syntax.Highlighter {
	s := crayon.NewScanner(l)
	var buf []crayon.Span
	var at crayon.Cursor // where the scanner is
	return syntax.Stateful(func(prev crayon.Cursor, line string, dst []syntax.Token) ([]syntax.Token, crayon.Cursor) {
		if s == nil {
			return dst, prev
		}
		if prev != at {
			s.SetCursor(prev)
		}
		buf = s.ScanLine(buf[:0], strings.TrimSuffix(line, "\r"))
		for _, t := range buf {
			if kind := kindOf(t.Class); kind != syntax.Plain && t.End > t.Start {
				dst = append(dst, syntax.Token{Start: int(t.Start), End: int(t.End), Kind: kind})
			}
		}
		at = s.Cursor()
		return dst, at
	})
}

var kinds = [crayon.ClassCount]syntax.Kind{
	crayon.Keyword: syntax.Keyword, crayon.Directive: syntax.Keyword,
	crayon.Type: syntax.Type, crayon.Key: syntax.Tag, crayon.Tag: syntax.Tag,
	crayon.Function: syntax.Function, crayon.Builtin: syntax.Function, crayon.Macro: syntax.Function,
	crayon.String: syntax.String, crayon.Regex: syntax.String, crayon.Escape: syntax.Escape,
	crayon.Number: syntax.Number, crayon.Constant: syntax.Constant, crayon.Boolean: syntax.Constant, crayon.Label: syntax.Constant,
	crayon.Comment: syntax.Comment, crayon.Doc: syntax.Comment, crayon.Operator: syntax.Operator, crayon.Punct: syntax.Punctuation,
	crayon.Attribute: syntax.Attribute, crayon.Property: syntax.Attribute, crayon.Heading: syntax.Heading,
}

func kindOf(c crayon.Class) syntax.Kind {
	if int(c) >= len(kinds) {
		return syntax.Plain
	}
	return kinds[c]
}
