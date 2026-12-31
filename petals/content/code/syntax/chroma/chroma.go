// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chroma

import (
	"context"

	"bloomfx.dev/petals/content/code/syntax"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// For returns a highlighter for the file called name, such as "main.go". It highlights
// nothing if chroma doesn't know the file.
func For(name string) syntax.Highlighter { return New(lexers.Match(name)) }

// Find returns a highlighter for a language by its name, such as "go". It highlights
// nothing if chroma doesn't know the language.
func Find(name string) syntax.Highlighter { return New(lexers.Get(name)) }

// Detect is [For] for a file whose text is known. If its name doesn't tell the language, the
// text may.
func Detect(name, text string) syntax.Highlighter {
	l := lexers.Match(name)
	if l == nil {
		l = lexers.Analyse(text)
	}
	return New(l)
}

// New returns a highlighter that uses a lexer of chroma. A nil lexer highlights nothing.
func New(l chroma.Lexer) syntax.Highlighter {
	if l == nil {
		l = lexers.Fallback
	}
	l = chroma.Coalesce(l)
	return syntax.Whole(func(ctx context.Context, text string) [][]syntax.Token {
		it, err := l.Tokenise(nil, text)
		if err != nil {
			return nil
		}
		return syntax.Split(func(yield func(name, value string) bool) {
			for t := it(); t != chroma.EOF; t = it() {
				if ctx.Err() != nil || !yield(t.Type.String(), t.Value) {
					return
				}
			}
		})
	})
}

// types are what stands for each kind in a style of chroma.
var types = map[syntax.Kind]chroma.TokenType{ //nolint:exhaustive // The rest is plain text.
	syntax.Comment: chroma.Comment, syntax.Keyword: chroma.Keyword, syntax.Type: chroma.KeywordType,
	syntax.Function: chroma.NameFunction, syntax.Variable: chroma.NameVariable, syntax.Constant: chroma.KeywordConstant,
	syntax.Number: chroma.LiteralNumber, syntax.String: chroma.LiteralString, syntax.Escape: chroma.LiteralStringEscape,
	syntax.Operator: chroma.Operator, syntax.Punctuation: chroma.Punctuation, syntax.Tag: chroma.NameTag,
	syntax.Attribute: chroma.NameAttribute, syntax.Heading: chroma.GenericHeading, syntax.Strong: chroma.GenericStrong,
	syntax.Emphasis: chroma.GenericEmph, syntax.Link: chroma.GenericUnderline, syntax.Inserted: chroma.GenericInserted,
	syntax.Deleted: chroma.GenericDeleted, syntax.Invalid: chroma.Error,
}

// Styles returns the colors and attributes of a style of chroma, by kind. It leaves out
// the backgrounds, so that code is drawn on what the petal draws it on. Chroma has more
// kinds of tokens than [syntax.Kind], so what differs between two of the same kind is lost.
func Styles(st *chroma.Style) syntax.Styles {
	out := make(syntax.Styles, len(syntax.Kinds()))
	plain := st.Get(chroma.Text).Colour
	for kind, t := range types {
		e := st.Get(t)
		s := lipgloss.NewStyle()
		if e.Colour.IsSet() && e.Colour != plain {
			s = s.Foreground(lipgloss.Color(e.Colour.String()))
		}
		if e.Bold == chroma.Yes {
			s = s.Bold(true)
		}
		if e.Italic == chroma.Yes {
			s = s.Italic(true)
		}
		if e.Underline == chroma.Yes || kind == syntax.Link {
			s = s.Underline(true)
		}
		out[kind] = s
	}
	return out
}
