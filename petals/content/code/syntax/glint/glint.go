// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glint

import (
	"strings"

	"bloomfx.dev/petals/content/code/syntax"
	"tuios.dev/glint"
)

// For returns a highlighter for the file called name, such as "main.go". It highlights
// nothing if glint doesn't know the file.
func For(name string) syntax.Highlighter { return New(glint.Detect(name, "")) }

// Find returns a highlighter for a language by its name, such as "go". It highlights
// nothing if glint doesn't know the language.
func Find(name string) syntax.Highlighter { return New(glint.ByName(name)) }

// Detect is [For] for a file whose text is known. If its name doesn't tell the language, the
// first line may.
func Detect(name, text string) syntax.Highlighter {
	first, _, _ := strings.Cut(text, "\n")
	return New(glint.Detect(name, strings.TrimSuffix(first, "\r")))
}

// New returns a highlighter for a language of glint. The zero one highlights nothing. Use
// one for each text.
func New(l glint.Lang) syntax.Highlighter {
	var buf []glint.Token
	return syntax.Stateful(func(prev glint.State, line string, dst []syntax.Token) ([]syntax.Token, glint.State) {
		var next glint.State
		next, buf = l.Line(prev, line, buf[:0])
		start := 0
		for _, t := range buf { // as glint.Spans does, which allocates
			end := min(t.End(), len(line))
			trimmed := end
			for trimmed > start && line[trimmed-1] == ' ' {
				trimmed-- // glint has the space after a token be a part of it
			}
			if kind := kindOf(t.Class()); kind != syntax.Plain && trimmed > start {
				dst = append(dst, syntax.Token{Start: start, End: trimmed, Kind: kind})
			}
			start = end
		}
		return dst, next
	})
}

// kinds has the classes that aren't of the same kind as the rest of their category.
var kinds = map[glint.Class]syntax.Kind{ //nolint:exhaustive // The rest go by their category, or are plain.
	glint.Error: syntax.Invalid,

	glint.KeywordConstant: syntax.Constant, glint.KeywordType: syntax.Type,

	glint.NameAttribute: syntax.Attribute, glint.NameProperty: syntax.Attribute, glint.NameDecorator: syntax.Attribute,
	glint.NameBuiltin: syntax.Function, glint.NameFunction: syntax.Function, glint.NameFunctionMagic: syntax.Function,
	glint.NameBuiltinPseudo: syntax.Variable, glint.NameVariable: syntax.Variable, glint.NameVariableClass: syntax.Variable,
	glint.NameVariableGlobal: syntax.Variable, glint.NameVariableInstance: syntax.Variable, glint.NameVariableMagic: syntax.Variable,
	glint.NameClass: syntax.Type, glint.NameException: syntax.Type, glint.NameNamespace: syntax.Type,
	glint.NameConstant: syntax.Constant, glint.NameLabel: syntax.Constant, glint.NameEntity: syntax.Escape, glint.NameTag: syntax.Tag,

	glint.LiteralDate: syntax.Number, glint.StringEscape: syntax.Escape, glint.StringInterpol: syntax.Escape,
	glint.StringSymbol: syntax.Constant, glint.OperatorWord: syntax.Keyword,
	glint.CommentPreproc: syntax.Keyword, glint.CommentPreprocFile: syntax.String,

	glint.GenericDeleted: syntax.Deleted, glint.GenericInserted: syntax.Inserted, glint.GenericEmph: syntax.Emphasis,
	glint.GenericStrong: syntax.Strong, glint.GenericHeading: syntax.Heading, glint.GenericSubheading: syntax.Heading,
	glint.GenericUnderline: syntax.Link, glint.GenericError: syntax.Invalid, glint.GenericPrompt: syntax.Operator,
}

var categories = map[glint.Class]syntax.Kind{ //nolint:exhaustive // The rest go by their category, or are plain.
	glint.Keyword: syntax.Keyword, glint.Literal: syntax.Constant, glint.String: syntax.String, glint.Number: syntax.Number,
	glint.Operator: syntax.Operator, glint.Punctuation: syntax.Punctuation, glint.Comment: syntax.Comment,
}

// byClass is what each class is, worked out once.
var byClass = func() (out [256]syntax.Kind) {
	for i := range out {
		c := glint.Class(i)
		kind, ok := kinds[c]
		if !ok {
			kind = categories[c.Category()]
		}
		out[i] = kind
	}
	return out
}()

func kindOf(c glint.Class) syntax.Kind { return byClass[c] }
