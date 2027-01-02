// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"fmt"
	"testing"
)

// TestStrings checks the names of the first and last value of each type, and
// the string for the value after the last.
func TestStrings(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		v    fmt.Stringer
		want string
	}{
		{Sections, "sections"},
		{Tabbed, "tabbed"},
		{Tabbed + 1, "arrangement(4)"},
		{Lines, "lines"},
		{Grid, "grid"},
		{Grid + 1, "look(4)"},
	} {
		if got := tt.v.String(); got != tt.want {
			t.Errorf("%T: got %q, want %q", tt.v, got, tt.want)
		}
	}
}
