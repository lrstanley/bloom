// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package syntax is how a highlighter colors the code in a petal, such as
// [bloomfx.dev/petals/content/code].
//
// A [Highlighter] says what the parts of a line are: this is a keyword, that's a
// string. It says nothing about colors. A petal draws each [Kind] in [Styles],
// which come from the theme, so code matches the rest of a program, and stays
// readable when the theme changes.
//
// # Use a highlighter of your own
//
// There are a few ways to write one, and a petal takes them all:
//
//   - A lexer that can go on from one line to the next implements [Highlighter].
//     It keeps what a line leaves open, such as a comment, in a [State]. A petal
//     then reads only the lines in sight and those before them, and after an
//     edit, only the lines that it changed. That's fast enough to do while
//     typing.
//   - One that keeps something else than a number between lines, such as a stack, is
//     a function for [Stateful], which gives each of its states a number.
//   - A lexer that needs all of the text is a [Whole]. A petal runs it in the
//     background, and keeps the colors from before until it's done. This fits
//     tree-sitter, for example.
//
// [Split] and [KindOf] turn what a lexer returns into tokens. They know the names that
// Pygments, chroma, tree-sitter, TextMate and language servers have for them:
//
//	v.Highlighter(syntax.Whole(func(_ context.Context, text string) [][]syntax.Token {
//		return syntax.Split(func(yield func(name, value string) bool) {
//			for _, t := range mylexer.Tokens(text) {
//				if !yield(t.Name, t.Value) { // "string.escape" and "\\n", for example
//					return
//				}
//			}
//		})
//	}))
//
// # Highlighters that exist
//
// [bloomfx.dev/petals/content/code/lang] has highlighters for more than 100 languages.
// The packages in this directory have those of other libraries, and each is a module of
// its own: [bloomfx.dev/petals/content/code/syntax/chroma],
// [bloomfx.dev/petals/content/code/syntax/glint] and
// [bloomfx.dev/petals/content/code/syntax/crayon]. The last two are young and
// experimental.
package syntax
