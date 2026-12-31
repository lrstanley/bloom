// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package syntax

import (
	"context"
	"iter"
	"strconv"
	"strings"
)

// Kind is what a part of the code is, which says how it's drawn.
type Kind uint8

const (
	// Plain is text that is nothing in particular. It needs no token.
	Plain Kind = iota
	Comment
	Keyword
	// Type is the name of a type, and Function that of a function or a macro.
	Type
	Function
	Variable
	// Constant is a value with a name, such as true or nil.
	Constant
	Number
	String
	// Escape is a part of a string that stands for something else, such as \n or
	// %d.
	Escape
	Operator
	// Punctuation is what goes around and between the rest, such as brackets and
	// commas.
	Punctuation
	// Tag is the name of an element in markup, or a key in data. Attribute is the
	// name of an attribute or a field.
	Tag
	Attribute
	// Heading is a title in prose, such as Markdown. Strong, Emphasis and Link are for
	// prose too.
	Heading
	Strong
	Emphasis
	Link
	// Inserted and Deleted are lines of a diff.
	Inserted
	Deleted
	// Invalid is what the language doesn't allow.
	Invalid

	kinds // how many there are
)

var kindNames = [kinds]string{
	"plain", "comment", "keyword", "type", "function", "variable", "constant", "number", "string", "escape",
	"operator", "punctuation", "tag", "attribute", "heading", "strong", "emphasis", "link", "inserted", "deleted",
	"invalid",
}

// String returns the kind's name, such as "keyword".
func (k Kind) String() string {
	if k < kinds {
		return kindNames[k]
	}
	return "kind(" + strconv.Itoa(int(k)) + ")"
}

// Kinds returns every kind.
func Kinds() []Kind {
	out := make([]Kind, kinds)
	for i := range out {
		out[i] = Kind(i)
	}
	return out
}

// Token is a part of a line, and what it is.
type Token struct {
	// Start and End are bytes of the line, with End exclusive.
	Start, End int
	Kind       Kind
}

// State is what a line leaves open for the next one, such as a comment that ends
// on a later line. What the numbers mean is up to the highlighter. Zero is the
// start of a text, and should mean that nothing is open.
type State uint64

// Highlighter finds the tokens of a text, a line at a time.
type Highlighter interface {
	// Line appends the tokens of line to dst, in order and without overlaps, and
	// returns it. Parts that are [Plain] need no token. prev is the state that the
	// line before returned.
	//
	// It returns the state for the line after this one. As long as an edit leaves
	// that the same, no line after it is read again. Line must return the same for the
	// same line and state. It's called while a frame is drawn, so it should be fast.
	Line(prev State, line string, dst []Token) ([]Token, State)
}

// Whole is a highlighter that reads all of a text at once, and returns the tokens
// of each line. A petal calls it in the background, from another goroutine. It
// cancels ctx when the text changes before it's done, since the result isn't needed
// then.
//
// Until it's done, a petal shows the tokens from before. It has only the lines that
// changed read on their own, by [Whole.Line].
//
// In text, a space stands for each carriage return, and a question mark for each byte
// that isn't UTF-8, since lexers differ in what they make of those. Everything else is
// where it is in the petal's text.
type Whole func(ctx context.Context, text string) [][]Token

// Line implements [Highlighter]. It reads the line as if it were all of the text,
// so in the middle of a comment it can be wrong.
func (w Whole) Line(_ State, line string, dst []Token) ([]Token, State) {
	if line == "" {
		return dst, 0
	}
	if lines := w(context.Background(), line); len(lines) > 0 {
		dst = append(dst, lines[0]...)
	}
	return dst, 0
}

// Split returns the tokens of each line of a text, for a [Whole], from the pieces
// that a lexer cuts it into. The pieces are in order, and together they are all of
// the text. Each has the name that the lexer gives it (see [KindOf]). A piece can
// hold several lines.
func Split(pieces iter.Seq2[string, string]) [][]Token {
	var out [][]Token
	var line []Token
	col := 0
	for name, value := range pieces {
		kind := KindOf(name)
		for {
			part, rest, more := strings.Cut(value, "\n")
			if part != "" {
				if n := len(line); n > 0 && line[n-1].Kind == kind && line[n-1].End == col {
					line[n-1].End += len(part)
				} else if kind != Plain {
					line = append(line, Token{Start: col, End: col + len(part), Kind: kind})
				}
				col += len(part)
			}
			if !more {
				break
			}
			out, line, col, value = append(out, line), nil, 0, rest
		}
	}
	return append(out, line)
}

// names are the starts of the names that highlighters use, in lower case and
// without separators, with the kind each stands for. The first that fits is used,
// so the longer ones come before those they start with.
var names = []struct {
	start string
	kind  Kind
}{
	// Pygments and chroma. Names such as LiteralStringEscape.
	{"literalstringescape", Escape},
	{"literalstringinterpol", Escape},
	{"literalstring", String},
	{"literalnumber", Number},
	{"literaldate", Number},
	{"literal", Constant},
	{"commentpreproc", Keyword},
	{"keywordtype", Type},
	{"keywordconstant", Constant},
	{"nameattribute", Attribute},
	{"nameproperty", Attribute},
	{"namebuiltin", Function},
	{"nameclass", Type},
	{"nameexception", Type},
	{"nameconstant", Constant},
	{"namedecorator", Function},
	{"namefunction", Function},
	{"namekeyword", Keyword},
	{"nameoperator", Operator},
	{"nametag", Tag},
	{"namevariable", Variable},
	{"genericheading", Heading},
	{"genericsubheading", Heading},
	{"genericstrong", Strong},
	{"genericemph", Emphasis},
	{"genericinserted", Inserted},
	{"genericdeleted", Deleted},
	{"genericerror", Invalid},
	{"error", Invalid},
	// Tree-sitter, TextMate, and the semantic tokens of language servers. Names such
	// as string.escape and markup.heading.
	{"stringescape", Escape},
	{"stringspecial", Escape},
	{"constantcharacterescape", Escape},
	{"constantnumeric", Number},
	{"constantbuiltin", Constant},
	{"constant", Constant},
	{"boolean", Constant},
	{"enummember", Constant},
	{"comment", Comment},
	{"keywordoperator", Operator},
	{"keyword", Keyword},
	{"modifier", Keyword},
	{"storagetype", Keyword},
	{"storage", Keyword},
	{"type", Type},
	{"class", Type},
	{"struct", Type},
	{"interface", Type},
	{"enum", Type},
	{"namespace", Type},
	{"entitynametype", Type},
	{"entitynamefunction", Function},
	{"entitynametag", Tag},
	{"entityotherattribute", Attribute},
	{"supporttype", Type},
	{"supportfunction", Function},
	{"function", Function},
	{"method", Function},
	{"macro", Function},
	{"decorator", Function},
	{"variableothermember", Attribute},
	{"variable", Variable},
	{"parameter", Variable},
	{"property", Attribute},
	{"attribute", Attribute},
	{"number", Number},
	{"string", String},
	{"regexp", String},
	{"escape", Escape},
	{"operator", Operator},
	{"punctuation", Punctuation},
	{"tag", Tag},
	{"markupheading", Heading},
	{"markupbold", Strong},
	{"markupstrong", Strong},
	{"markupitalic", Emphasis},
	{"markuplink", Link},
	{"markupinserted", Inserted},
	{"markupdeleted", Deleted},
	{"diffplus", Inserted},
	{"diffminus", Deleted},
	{"invalid", Invalid},
}

// KindOf returns the kind that a token's name in another highlighter stands for. It
// knows the names of Pygments and chroma, such as "KeywordType", those of tree-sitter
// and TextMate, such as "string.escape", and the types of semantic tokens in the
// Language Server Protocol, such as "enumMember". A name it doesn't know is [Plain].
func KindOf(name string) Kind {
	var buf [64]byte
	n := 0
	for i := 0; i < len(name) && n < len(buf); i++ {
		switch c := name[i]; {
		case c >= 'A' && c <= 'Z':
			buf[n] = c + 'a' - 'A'
			n++
		case c >= 'a' && c <= 'z':
			buf[n] = c
			n++
		}
	}
	// The conversion doesn't allocate, because the string isn't kept.
	for i := range names {
		if s := names[i].start; len(s) <= n && string(buf[:len(s)]) == s {
			return names[i].kind
		}
	}
	return Plain
}
