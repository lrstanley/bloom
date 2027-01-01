// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// big returns n items with keys and texts like those of a listing of files.
func big(n int) Items {
	out := make(Items, n)
	for i := range out {
		out[i] = Item{Key: strconv.Itoa(i), Text: fmt.Sprintf("internal/pkg%d/file_%d_config.go", i%97, i)}
	}
	return out
}

func BenchmarkLayout(b *testing.B) {
	m := New(big(1_000_000))
	r := bloom.New()
	m.Step(500_000)
	b.ReportAllocs()
	for b.Loop() {
		r.Render(80, 40, m)
	}
}

// BenchmarkLayoutSticky draws the middle of a long group, whose heading is a
// long way above.
func BenchmarkLayoutSticky(b *testing.B) {
	src := big(1_000_000)
	for i := 0; i < len(src); i += 100_000 {
		src[i].Inert = true
	}
	m := New(src).Sticky(true)
	r := bloom.New()
	m.Step(550_000)
	b.ReportAllocs()
	for b.Loop() {
		r.Render(80, 40, m)
	}
}

// BenchmarkLayoutGrid fills a large screen with small items, each in a node of its own
// and a line at a time.
func BenchmarkLayoutGrid(b *testing.B) {
	for name, m := range map[string]*Model{
		"items": New(numbers(100_000)).Grid(Grid{MinWidth: 6}),
		"lines": New(numbers(100_000)).Grid(Grid{MinWidth: 6}).RenderLine(inLines),
	} {
		b.Run(name, func(b *testing.B) {
			r := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				r.Render(200, 50, m)
			}
		})
	}
}

func BenchmarkSetSource(b *testing.B) {
	src := big(1_000_000)
	m := New(src)
	b.ReportAllocs()
	for b.Loop() {
		m.SetSource(src)
	}
}

func BenchmarkFilter(b *testing.B) {
	m := New(big(100_000))
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		// The query grows by a letter each time, as if typed, then starts
		// over.
		q := "pkg9cfg"[:1+i%7]
		m.Filter(q)
		i++
	}
}

func BenchmarkStep(b *testing.B) {
	m := New(big(1_000_000))
	bloom.New().Render(80, 40, m)
	b.ReportAllocs()
	for b.Loop() {
		m.Step(1)
		m.Step(-1)
	}
}

// BenchmarkMove moves the cursor a row and draws every frame that follows, as
// a program does: one without a glide, and one for each 60th of a second of
// it with one.
func BenchmarkMove(b *testing.B) {
	theme := style.New(style.Derive(style.Colors{
		Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"),
		Paint: true,
	}, style.DepthTrue))
	for _, glide := range []bool{false, true} {
		b.Run(fmt.Sprintf("glide=%v", glide), func(b *testing.B) {
			st := DefaultStyles(theme.Scope)
			if glide {
				st.Glide = style.Transition{Duration: 120 * time.Millisecond, Ease: anim.InOutQuad, Move: true}
			}
			now := time.Unix(0, 0)
			m := New(big(1_000_000)).Styles(st)
			m.now = func() time.Time { return now }
			r := bloom.New(bloom.WithTheme(theme))
			r.Render(120, 50, m)
			frames, dir := 0, 1
			b.ReportAllocs()
			for b.Loop() {
				m.Step(dir)
				dir = -dir
				for {
					r.Render(120, 50, m)
					frames++
					if _, ok := m.glide.at(now); !ok {
						break
					}
					now = now.Add(time.Second / 60)
				}
			}
			b.ReportMetric(float64(frames)/float64(b.N), "frames/op")
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(frames), "ns/frame")
		})
	}
}

// BenchmarkFollow adds a row, drops the oldest, and draws the rest, at the end and
// while scrolled up.
func BenchmarkFollow(b *testing.B) {
	for _, n := range []int{1_000, 100_000} {
		for _, up := range []bool{false, true} {
			b.Run(fmt.Sprintf("%d/up=%v", n, up), func(b *testing.B) {
				src := big(n + 1_000_000)
				m := New(src[:n]).Follow(FollowEnd)
				r := bloom.New()
				r.Render(80, 40, m)
				if up {
					m.Step(-n / 10)
					r.Render(80, 40, m)
				}
				i := 0
				b.ReportAllocs()
				for b.Loop() {
					i = (i + 1) % 1_000_000
					m.SetSource(src[i : i+n])
					r.Render(80, 40, m)
				}
			})
		}
	}
}
