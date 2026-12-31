// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chroma_test

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/syntax/chroma"
	"github.com/alecthomas/chroma/v2/styles"
)

func Example() { //nolint:testableexamples // It sets a view up, which has nothing to print.
	v := code.New("(defn hello [] :world)").Highlighter(chroma.For("core.clj"))
	// The colors are those of the theme, unless they're set.
	v.StylesFunc(func(sc style.Scope) code.Styles {
		s := code.DefaultStyles(sc)
		s.Code = chroma.Styles(styles.Get("dracula"))
		return s
	})
	// Return v.Init from the model's Init, and give v.Update every message.
}
