// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package chroma highlights code with [github.com/alecthomas/chroma/v2], in the petals
// that show code, such as [bloomfx.dev/petals/content/code].
//
//	v := code.New(text).Highlighter(chroma.For("main.go"))
//
// It's a module of its own, so that only programs that use chroma depend on it. Try
// [bloomfx.dev/petals/content/code/lang] first, which needs nothing, and colors a line as
// soon as it's typed. Chroma knows many more languages, and tells more apart in them. It
// reads all of the text each time, so the petal runs it in the background, and the colors
// follow a moment after the typing.
//
// # Colors
//
// Code is drawn in the colors of the theme. [Styles] returns those of a chroma style
// instead, or of one that chromatint made from a tint:
//
//	v.StylesFunc(func(sc style.Scope) code.Styles {
//		s := code.DefaultStyles(sc)
//		s.Code = chroma.Styles(styles.Get("dracula"))
//		return s
//	})
//
// Either way, the petal changes a color that couldn't be read on what's behind it.
package chroma
