// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards

import (
	"fmt"
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// big returns n items, in groups of 100 under headings.
func big(n int) Items {
	out := make(Items, 0, n+n/100)
	for i := range n {
		if i%100 == 0 {
			out = append(out, Heading("group "+strconv.Itoa(i/100)))
		}
		out = append(out, Item{
			Key: strconv.Itoa(i), Title: fmt.Sprintf("service-%d", i), Meta: "eu-west · 3 pods",
			Badges: []Badge{{Text: "● running", Tone: style.Success}},
		})
	}
	return out
}

// BenchmarkLayout draws grids of increasing length. Each should cost the same,
// because only the cards in sight are laid out.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{10, 10_000, 1_000_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := New(big(n)).Actions(Action{Key: key.New("test.edit", "edit", "e"), Run: func(Event) tea.Cmd { return nil }})
			m.Collection().Step(n / 2)
			r := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				r.Render(120, 40, m)
			}
		})
	}
}

func BenchmarkStepLines(b *testing.B) {
	m := New(big(1_000_000))
	r := bloom.New()
	r.Render(120, 40, m)
	b.ReportAllocs()
	for b.Loop() {
		m.Collection().StepLines(1)
	}
}
