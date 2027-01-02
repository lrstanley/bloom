// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package plural

import "testing"

func TestOf(t *testing.T) {
	t.Parallel()

	for n, want := range map[int]string{0: "0 keys", 1: "1 key", 2: "2 keys"} {
		if got := Of(n, "key"); got != want {
			t.Errorf("Of(%d) = %q, want %q", n, got, want)
		}
	}
}
