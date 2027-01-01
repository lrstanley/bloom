// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package lang highlights code in more than 100 languages, and says how they're commented and
// indented. It needs nothing but the standard library, and is fast enough to run on every
// key that's typed.
//
//	v := code.New(text).Highlighter(lang.For("main.go"))
//	e := editor.New(text).Language(lang.For("main.go"))
//
// [For] finds the language of a file by its name, [Find] by the name that it goes by, and
// [Detect] also by the first line of the text. A file that isn't in any of them is in
// [Text], which has no colors. [Guess] goes by the text alone, such as for a block of code
// that doesn't say what it's in. The languages that programs ask for the most have a variable,
// such as [Go], and [All] returns every one.
//
// # Add a language
//
// A [Language] is a table: which words are keywords, how strings and comments start and
// end, and so on. That's enough for most languages, so one of your own takes a few lines:
//
//	var ini = &lang.Language{
//		Name: "ini", Files: []string{"*.ini"}, LineComment: ";",
//		Strings:  []lang.String{{Open: `"`, Close: `"`}},
//		Keys:     "=",
//		Sections: true,
//	}
//
// # Long lines
//
// A line takes as long to read as it is long, also if it's a minified file, or one that's
// made to take long. To make sure of that, what a bracket in a string or a pattern needs to
// end is only looked for in the next 1024 bytes.
//
// # What it can't do
//
// It looks at characters and words, and doesn't parse. So it tells a variable from
// a type by their names, or by what's next to them, and code that's only valid in the middle of something
// else can fool it, such as the text between the tags of JSX. It goes by
// the name of a file, so "x.m" is MATLAB and "x.v" is Verilog, though Objective-C and V use
// them too: use [Find] for those. For more, use another highlighter:
// [bloomfx.dev/petals/content/code/syntax/chroma] knows hundreds of languages, and
// [bloomfx.dev/petals/content/code/syntax] says how to use any other, such as tree-sitter.
package lang
