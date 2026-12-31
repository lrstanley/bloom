// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package scope

import (
	"testing"

	"bloomfx.dev/bloom"
)

func TestLeave(t *testing.T) {
	t.Parallel()

	open := func() *bloom.Focus {
		f := new(bloom.Focus)
		f.Set("page")
		for _, id := range []bloom.ID{"first", "second"} {
			f.Push(id)
			f.Set(id.Sub("button"))
		}
		return f
	}

	f := open()
	Leave(f, "second")
	if !f.Is("first/button") {
		t.Errorf("left the top one, and the focus is on %q", f.Current())
	}

	f = open()
	Leave(f, "first")
	if !f.Is("second/button") {
		t.Errorf("left the one below, and the focus is on %q", f.Current())
	}
	Leave(f, "second")
	if !f.Is("page") || f.Scope() != "" {
		t.Errorf("left both, and the focus is on %q in %q", f.Current(), f.Scope())
	}

	Leave(f, "second") // again
	Leave(nil, "second")
	if !f.Is("page") {
		t.Errorf("left it again, and the focus is on %q", f.Current())
	}
}
