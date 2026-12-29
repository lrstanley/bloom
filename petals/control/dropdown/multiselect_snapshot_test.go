// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
)

// multiFields lays out a multi-select in look on sc, in each state worth drawing:
// with a placeholder, focused with more than fits, as a list, in order, with an
// error, blocked by its status, and disabled.
func multiFields(sc style.Scope, look Look) bloom.Child {
	var f bloom.Focus
	field := func(label string, picks ...string) *MultiSelect[string] {
		return NewMultiSelect(parts()...).Styles(MultiSelectStylesFor(sc, look)).Label(label).FocusFrom(&f).
			Ordered(label == "Ordered" || label == "Steps").SetValue(picks)
	}
	many := []string{"worker", "api", "web", "cron", "db"}
	focused := field("Focused", many...)
	f.Set(focused.ID())
	invalid := field("Invalid").Required(true)
	invalid.Check()
	rows := []bloom.Child{
		field("Empty"), focused,
		field("List", many...).Display(List),
		field("Ordered", many...),
		field("Steps", many...).Display(List),
		invalid,
		field("Denied", "api", "web").Status(feedback.Denied, "ask an admin"),
		field("Disabled", "api", "web").Disabled(true),
	}
	for i, r := range rows {
		rows[i] = bloom.Auto(r)
	}
	return bloom.Column(rows...).Gap(1)
}

// hiddenFields is multiFields with [MultiSelect.HidePicked].
func hiddenFields(sc style.Scope, look Look) bloom.Child {
	var f bloom.Focus
	field := func(label string, picks ...string) *MultiSelect[string] {
		return NewMultiSelect(parts()...).Styles(MultiSelectStylesFor(sc, look)).Label(label).FocusFrom(&f).
			HidePicked(true).SetValue(picks)
	}
	all := []string{"worker", "api", "web", "cron", "db", "cache", "billing"}
	focused := field("Focused", all...)
	f.Set(focused.ID())
	focused.HandleKey(tea.KeyPressMsg{Code: tea.KeyLeft}, nil) // selects the last tag
	rows := []bloom.Child{
		field("Empty"), focused,
		field("Ordered", all...).Ordered(true),
		field("Denied", all[:4]...).Status(feedback.Denied, "ask an admin"),
		field("Disabled", all[:4]...).Disabled(true),
	}
	for i, r := range rows {
		rows[i] = bloom.Auto(r)
	}
	return bloom.Column(rows...).Gap(1)
}

func TestMultiLooks(t *testing.T) {
	t.Parallel()

	looks := map[string]Look{"inset": Inset, "boxed": Boxed, "underline": Underline, "inline": Inline}
	for name, sc := range depths() {
		for l, look := range looks {
			t.Run(name+"-"+l, func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, bloom.Render(46, 34, multiFields(sc, look)))
			})
			t.Run(name+"-"+l+"-hide", func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, bloom.Render(46, 30, hiddenFields(sc, look)))
			})
		}
	}
}

func TestMultiFrames(t *testing.T) {
	t.Parallel()

	// grouped has groups, details, a hint, an option that can't be picked, and one
	// that's picked and can't be taken away.
	grouped := func(sc style.Scope) *MultiSelect[string] {
		opts := append(regions(), Option[string]{Value: "us-east-1", Label: "Virginia", Group: "Americas", Disabled: true, Why: "home"})
		return NewMultiSelect(opts...).Styles(MultiSelectStylesFor(sc, Boxed)).Label("Regions").Max(3).
			SetValue([]string{"eu-west-1", "us-east-1"})
	}
	for name, sc := range depths() {
		t.Run(name+"-menu", func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, newMultiRig(t, grouped(sc), 44, 19).keys("enter").frame())
		})
		t.Run(name+"-full", func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, newMultiRig(t, grouped(sc).Ordered(true), 44, 19).keys("enter", "down", "space").frame())
		})
		t.Run(name+"-search", func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, newMultiRig(t, grouped(sc), 44, 19).keys("f", "r", "space", "down").frame())
		})
		t.Run(name+"-hide", func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, newMultiRig(t, grouped(sc).HidePicked(true), 44, 19).keys("enter", "enter", "left").frame())
		})
	}
	t.Run("narrow-hide", func(t *testing.T) {
		t.Parallel()
		snapshot.RequireEqual(t, newMultiRig(t, grouped(depths()["16"]).HidePicked(true), 22, 19).keys("enter", "enter").frame())
	})
	t.Run("narrow", func(t *testing.T) {
		t.Parallel()
		// What there's no room for at the menu's edges is left out.
		snapshot.RequireEqual(t, newMultiRig(t, grouped(depths()["16"]), 22, 19).keys("enter").frame())
	})
	t.Run("tiny", func(t *testing.T) {
		t.Parallel()
		snapshot.RequireEqual(t, newMultiRig(t, grouped(depths()["16"]), 12, 10).keys("enter").frame())
	})
}
