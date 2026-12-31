// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"testing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// BenchmarkLayout draws pickers with more and more glyphs. Each should cost the same,
// because only the glyphs in sight are laid out.
func BenchmarkLayout(b *testing.B) {
	for name, sets := range map[string][]Set{"few": few(), "symbols": Symbols(), "emoji": Emoji()} {
		b.Run(name, func(b *testing.B) {
			m := New(sets...)
			m.Collection().Step(m.total / 2)
			r := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				r.Render(120, 40, m)
			}
		})
	}
}

// BenchmarkSearch is what a key costs while a search is typed.
func BenchmarkSearch(b *testing.B) {
	for name, sets := range map[string][]Set{"symbols": Symbols(), "emoji": Emoji()} {
		b.Run(name, func(b *testing.B) {
			m := New(sets...)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				m.Filter([]string{"arrow l", "arrow le"}[i%2])
			}
		})
	}
}

// BenchmarkStep moves over the glyphs, and draws each move.
func BenchmarkStep(b *testing.B) {
	m := New(Symbols()...)
	r := bloom.New()
	b.ReportAllocs()
	for b.Loop() {
		m.Collection().Step(1)
		r.Render(120, 40, m)
	}
}

// BenchmarkRead is what the first call that needs the names costs.
func BenchmarkRead(b *testing.B) {
	b.Run("names", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			parse(unpack(names))
		}
	})
	b.Run("emoji", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			parseEmoji(unpack(emoji))
		}
	})
}

// BenchmarkPointer moves the pointer over the glyphs, and draws each move.
func BenchmarkPointer(b *testing.B) {
	m := New(Symbols()...)
	r := bloom.New()
	r.Render(200, 50, m)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		msg := tea.MouseMotionMsg{X: i % 190, Y: 2 + i%40}
		r.Update(msg)
		m.Update(msg, r.Frame())
		r.Render(200, 50, m)
	}
}
