// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"bytes"
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
)

// BenchmarkLayout draws data of increasing size, scrolled to the middle. Each should cost the
// same, because only the rows in sight are read.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{1 << 10, 1 << 20, 1 << 28} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			v := New(make([]byte, n)).Inspect(true).Ranges(Range{From: n / 2, To: n/2 + 40}).Go(n / 2)
			r := bloom.New()
			r.Render(140, 50, v)
			b.ReportAllocs()
			for b.Loop() {
				r.Render(140, 50, v)
			}
		})
	}
}

// BenchmarkScroll scrolls through the data, a row for each frame.
func BenchmarkScroll(b *testing.B) {
	v := New(bytes.Repeat(elf(), 1000))
	r := bloom.New()
	r.Render(140, 50, v)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		v.scroll(i % 5000)
		r.Render(140, 50, v)
	}
}

// BenchmarkFind looks for what is there often, and for what isn't, in either case and in one.
func BenchmarkFind(b *testing.B) {
	data := bytes.Repeat([]byte("The quick brown fox jumps over the lazy dog. "), 1<<20/45)
	for _, q := range []Query{{Text: "fox"}, {Text: "the end"}, {Text: "the end", Case: true}, {Text: "00", Bytes: true}} {
		b.Run(q.Text+"/case="+strconv.FormatBool(q.Case), func(b *testing.B) {
			v := New(data)
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				_ = v.Find(q)
			}
		})
	}
}
