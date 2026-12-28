// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again,
// run the tests with UPDATE_SNAPSHOTS=true.

// bars draws toolbars in st, over a few rows. They have items of every kind,
// and the focus is on an item in each state.
func bars(st Styles) bloom.Child {
	bar := func(focus int, items ...Item) *Model {
		m := New(items...).Styles(st)
		if focus >= 0 {
			m.cursor = stop{i: focus}
			m.Focus()
		}
		return m
	}
	return bloom.Column(
		bar(0, ranges()...),
		bar(1, ranges()...),
		bar(-1, append(merge(), Separator(),
			Item{Label: "Copy"},
			Item{Label: "Delete", Danger: true},
			Item{Label: "Lock", Status: feedback.Denied},
		)...),
		bar(2, format()...),
	)
}

func TestLooks(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		for _, look := range Looks() {
			for _, w := range []int{64, 28} {
				t.Run(fmt.Sprintf("%s-%s-%d", depth, look, w), func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, bloom.New().Render(w, 0, bars(StylesFor(sc, look, style.Primary))))
				})
			}
		}
	}
}

// The button whose menu is open looks pressed, and the menu lines up with it.
func TestOpen(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		for _, look := range Looks() {
			for name, w := range map[string]int{"split": 60, "more": 14} {
				t.Run(fmt.Sprintf("%s-%s-%s", depth, look, name), func(t *testing.T) {
					t.Parallel()
					items := format()
					if name == "split" {
						items = append(ranges(), merge()...)
					}
					r := newRig(t, New(items...).Styles(StylesFor(sc, look, style.Primary)), w, 10)
					if name == "split" {
						r.keys("end", "left")
					} else {
						r.keys("end")
					}
					r.keys("enter")
					snapshot.RequireEqual(t, r.render())
				})
			}
		}
	}
}
