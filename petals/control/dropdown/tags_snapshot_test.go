// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"getsteep.dev/steep/snapshot"
)

// tagFields lays out a field for tags in look on sc, in each state worth
// drawing: with a placeholder, focused with a tag selected, with an invalid tag
// and its error, full with a notice, and disabled.
func tagFields(sc style.Scope, look Look) bloom.Child {
	var f bloom.Focus
	field := func(label string, tags ...string) *Tags {
		return NewTags().Styles(TagsStylesFor(sc, look)).Label(label).FocusFrom(&f).
			Counter(true).Max(5).Validate(noSpaces).SetValue(tags)
	}
	selected := field("Selected", "go", "tui", "cli")
	f.Set(selected.ID())
	selected.sel = 1
	invalid := field("Invalid", "go", "bubble tea")
	invalid.Check()
	full := field("Full", "ana", "raj", "li", "sofia", "tom")
	full.add("ana")
	rows := []bloom.Child{
		field("Empty").Placeholder("Add topics"),
		selected, invalid, full,
		field("Disabled", "go", "tui").Disabled(true),
	}
	for i, r := range rows {
		rows[i] = bloom.Auto(r)
	}
	return bloom.Column(rows...).Gap(1)
}

func TestTagsLooks(t *testing.T) {
	t.Parallel()

	looks := map[string]Look{"inset": Inset, "boxed": Boxed, "underline": Underline, "inline": Inline}
	for name, sc := range depths() {
		for l, look := range looks {
			t.Run(name+"-"+l, func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, bloom.Render(46, 24, tagFields(sc, look)))
			})
		}
	}
}

func TestTagsFrames(t *testing.T) {
	t.Parallel()

	mockup := func(sc style.Scope) *Tags {
		return NewTags(topics()...).Styles(TagsStylesFor(sc, Boxed)).Label("Topics").Max(5).Counter(true).
			Validate(noSpaces).SetValue([]string{"go", "tui", "bubble tea"})
	}
	for name, sc := range depths() {
		t.Run(name+"-menu", func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, newTagsRig(t, mockup(sc), 48, 9).keys("lip").frame())
		})
	}
	t.Run("edit", func(t *testing.T) {
		t.Parallel()
		// The input is where the tag was, between the others.
		r := newTagsRig(t, mockup(depths()["16"]), 48, 5)
		snapshot.RequireEqual(t, r.keys("left", "left", "enter", "s").frame())
	})
	t.Run("narrow", func(t *testing.T) {
		t.Parallel()
		// The tags go on as many lines as they need, and one that's too wide is
		// cut.
		r := newTagsRig(t, mockup(depths()["16"]).SetValue([]string{"go", "tui", "terminal-user-interface", "x"}), 20, 14)
		snapshot.RequireEqual(t, r.keys("lipgl").frame())
	})
}
