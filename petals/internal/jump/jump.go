// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package jump binds the keys that go straight to one of several things, such as 1 for
// the first tab.
package jump

import (
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// Handlers returns a handler for each of bs, which runs run with its index. Only the
// first n do something.
//
// Help lists them as a single entry, in place of the first, such as "1…3" for n of 3.
// label says what they do, such as "go to tab".
func Handlers(bs []key.Binding, n int, label string, run func(i int) tea.Cmd) []key.Handler {
	first, last := -1, -1
	for i := range bs {
		if bs[i].Enabled() {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	last = min(last, n-1)
	hs := make([]key.Handler, len(bs))
	for i, b := range bs {
		switch {
		case i != first:
			b.Hidden = true
		case last > first && len(b.Keys) == 1 && len(bs[last].Keys) == 1:
			b = b.WithHelp(key.Format(b.Keys[0]) + "…" + key.Format(bs[last].Keys[0]))
			b.Label = label
		}
		hs[i] = key.Do(b, func() tea.Cmd { return run(i) }).When(func() bool { return i < n })
	}
	return hs
}
