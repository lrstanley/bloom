// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package crayon_test

import (
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/syntax/crayon"
)

func Example() { //nolint:testableexamples // It sets a view up, which has nothing to print.
	v := code.New("(defn hello [] :world)").Highlighter(crayon.For("core.clj"))
	_ = v // It's a child of a layout, like any other petal.
}
