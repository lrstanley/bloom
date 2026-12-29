// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"fmt"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// labels draws badges, tags, dots and avatars in each of their looks.
func labels() bloom.Child {
	row := func(cs ...bloom.Child) bloom.Child { return bloom.Fixed(1, bloom.Row(cs...).Gap(1)) }
	var rows []bloom.Child
	for _, v := range style.Variants() {
		var badges []bloom.Child
		for _, t := range style.Tones() {
			badges = append(badges, NewBadge(t.String()).Tone(t).Variant(v))
		}
		rows = append(rows, row(badges...))
	}
	for _, v := range []style.Variant{style.Solid, style.Soft, style.Outline} {
		focused, hovered := NewTag("focused").Variant(v), NewTag("hovered").Variant(v)
		focused.Focus()
		hovered.hovered = true
		rows = append(rows, row(
			NewTag("backend").Variant(v), focused, hovered,
			NewTag("invalid").Variant(v).Tone(style.Danger),
		))
	}
	var dots, live []bloom.Child
	for _, t := range style.Tones() {
		dots = append(dots, NewDot(t.String()).Tone(t))
	}
	for _, at := range []time.Duration{0, breathe / 4, breathe / 2, 3 * breathe / 4} {
		d := NewDot("api").Note("live").Tone(style.Success)
		d.now = func() time.Time { return onEveryPace.Add(at) }
		d.SetLive(true)
		live = append(live, d)
	}
	var people []bloom.Child
	for i, name := range []string{"Liam Stanley", "Mika", "deploy-bot", "Jo Ray", "山田 太郎"} {
		people = append(people, NewAvatar(name).Presence(Presence(i))) //nolint:gosec // it's small.
	}
	return bloom.Column(append(rows,
		row(NewCount(3).Tone(style.Primary).Variant(style.Solid), NewCount(120).Tone(style.Danger), NewCount(120).Max(999)),
		row(dots...), row(live...), row(people...),
	)...)
}

func TestLabels(t *testing.T) {
	t.Parallel()

	for name, sc := range spinDepths() {
		for _, w := range []int{72, 24} {
			t.Run(fmt.Sprintf("%s-%d", name, w), func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, bloom.New().Render(w, 12, bloom.Box(lipgloss.NewStyle(), labels()).Theme(sc)), snapshot.WithSpinners(true))
			})
		}
	}
}
