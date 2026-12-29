// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package capital

import "testing"

func TestFirst(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{"": "", "go back": "Go back", "élan": "Élan", "1st": "1st"} {
		if got := First(in); got != want {
			t.Errorf("First(%q) = %q, want %q", in, got, want)
		}
	}
}
