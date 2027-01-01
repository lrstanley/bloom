// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lexed

import "testing"

func TestLexable(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"a\rb\ncaf\xe9 \xff\xfe\n": "a b\ncaf? ??\n",
		"é\r\u202e\ufffd":          "é \u202e\ufffd",
		"as it is\n\x1b":           "as it is\n\x1b",
	} {
		if got := lexable(in); got != want || len(got) != len(in) {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}
