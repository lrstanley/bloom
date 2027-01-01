// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tree

import (
	"strconv"
	"strings"
	"testing"
)

// What's added to the last branch is followed while it's expanded.
func TestFollow(t *testing.T) {
	t.Parallel()

	steps := func(n int) Source {
		var kids Items
		for i := range n {
			kids = append(kids, Item{Text: "step" + strconv.Itoa(i)})
		}
		return Items{{Text: "build", Children: Items{{Text: "done"}}}, {Text: "test", Children: kids}}
	}
	m := New(steps(20)).SetExpanded("test", true).Follow(FollowEnd)
	u := newUI(t, m)
	u.view()
	m.SetSource(steps(25))
	if out := u.view(); !strings.Contains(out, "step24") || cursorKey(m) != "step24" {
		t.Errorf("the cursor is on %q, want step24 in:\n%s", cursorKey(m), out)
	}

	u.keys("home")
	before := u.view()
	m.SetSource(steps(28))
	if out := u.view(); out != before || m.Following() || m.Added() != 3 {
		t.Errorf("following %v with %d added, and shows:\n%s\nwant:\n%s", m.Following(), m.Added(), out, before)
	}
	m.Newest()
	if out := u.view(); !strings.Contains(out, "step27") || !m.Following() {
		t.Errorf("Newest shows:\n%s", out)
	}
	m.PauseFollow(true)
	if m.Following() {
		t.Error("follows while it's paused")
	}
}
