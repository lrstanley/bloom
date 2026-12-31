// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package crayon highlights code with [samouly.fun/crayon], in the petals that show code,
// such as [bloomfx.dev/petals/content/code].
//
//	v := code.New(text).Highlighter(crayon.For("main.go"))
//
// Crayon is young and experimental. It has no releases yet, so this module depends on
// a commit of it, and a later one can change its colors or its API.
//
// It knows about 150 languages, and needs nothing but the standard library. It reads one
// line at a time, like [bloomfx.dev/petals/content/code/lang], so a line has its colors as
// soon as it's typed. Try that package first, which is part of petals, and this one for
// a language it doesn't have. [bloomfx.dev/petals/content/code/syntax/chroma] is older and
// has more languages, but reads all of the text again after each change.
//
// It's a module of its own, so that only programs that use crayon depend on it.
package crayon
