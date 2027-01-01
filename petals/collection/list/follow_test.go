// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package list

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Items are added at either end. The list passes it to the collection, which has
// the tests of how it behaves.
func TestFollow(t *testing.T) {
	t.Parallel()

	for _, mode := range []FollowMode{FollowEnd, FollowStart} {
		var src Items
		add := func(n int) Source {
			for range n {
				it := Item{Title: "item" + strconv.Itoa(len(src))}
				if mode == FollowStart {
					src = append(Items{it}, src...)
				} else {
					src = append(slices.Clip(src), it)
				}
			}
			return src
		}
		m := New(nil).Follow(mode)
		u := newUI(t, m)
		m.SetSource(add(30))
		u.draw()
		m.SetSource(add(5))
		if out := u.draw(); !strings.Contains(out, "item34") || cursorKey(m) != "item34" || !m.Following() {
			t.Errorf("%v: the cursor is on %q, want item34 in:\n%s", mode, cursorKey(m), out)
		}
		away := "home"
		if mode == FollowStart {
			away = "end"
		}
		u.keys(away)
		u.draw()
		at := cursorKey(m)
		m.SetSource(add(12))
		if out := u.draw(); !strings.Contains(out, at+" ") || m.Following() || m.Added() != 12 {
			t.Errorf("%v: following %v with %d added, want %s in:\n%s", mode, m.Following(), m.Added(), at, out)
		}
		m.Newest()
		if out := u.draw(); !strings.Contains(out, "item46") {
			t.Errorf("%v: Newest shows:\n%s", mode, out)
		}
		m.PauseFollow(true)
		if m.Following() {
			t.Errorf("%v: follows while it's paused", mode)
		}
	}
}
