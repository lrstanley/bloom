// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"fmt"
	"testing"
)

// TestStrings checks the name of the first and last value of each type, and
// the string for the value one past the last.
func TestStrings(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		v    fmt.Stringer
		want string
	}{
		{ChecklistPlain, "plain"},
		{ChecklistBoxed, "boxed"},
		{ChecklistBoxed + 1, "look(3)"},
		{TaskWaiting, "waiting"},
		{TaskFailed, "failed"},
		{TaskFailed + 1, "state(4)"},
		{TasksBlock, "block"},
		{TasksCompact, "compact"},
		{TasksCompact + 1, "look(3)"},
		{Readout(0), "none"},
		{Percent | ETA, "percent|eta"},
		{NoPresence, "none"},
		{Offline, "offline"},
		{Offline + 1, "presence(5)"},
		{Count | 32, "count|readout(32)"},
	} {
		if got := tt.v.String(); got != tt.want {
			t.Errorf("%T: got %q, want %q", tt.v, got, tt.want)
		}
	}
}
