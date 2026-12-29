// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timeline

import (
	"strconv"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
)

// big returns n events, one every ten minutes.
func big(n int) []Event {
	out := make([]Event, n)
	for i := range out {
		out[i] = Event{
			Key: strconv.Itoa(i), Time: ago(time.Duration(i) * 10 * time.Minute),
			Actor: "ana", Action: "merged", Target: "#" + strconv.Itoa(i), Tone: style.Tone(i % 7),
			Body: "a first line\nand a second",
		}
	}
	return out
}

// BenchmarkLayout draws timelines of increasing length. Each should cost the
// same, because only the events in sight are laid out.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{10, 10_000, 1_000_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := at(New(big(n)...))
			m.SetCursor(strconv.Itoa(n / 2))
			r := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				r.Render(80, 40, m)
			}
		})
	}
}

// BenchmarkAppend adds a page of 20 events at a time. Only their own rows are
// made, though the collection counts all of its rows again.
func BenchmarkAppend(b *testing.B) {
	for _, n := range []int{20, 100_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m, page := at(New(big(n)...)).More("more"), big(20)
			b.ReportAllocs()
			for b.Loop() {
				m.Append(page...)
			}
		})
	}
}

func BenchmarkSetEvents(b *testing.B) {
	m, events := at(New()), big(100_000)
	b.ReportAllocs()
	for b.Loop() {
		m.SetEvents(events...)
	}
}
