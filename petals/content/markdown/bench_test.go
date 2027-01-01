// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"regexp"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
)

// book is a document of about 1.2 MB, with more than 14,000 blocks.
func book(b *testing.B) string { return strings.Repeat(guide(b), 1000) }

// A frame of a book costs what one of a page does.
func BenchmarkFrame(b *testing.B) {
	for name, text := range map[string]string{"page": guide(b), "book": book(b)} {
		b.Run(name, func(b *testing.B) {
			v := New(text).Boxed(true).Sidebar(Left)
			r := bloom.New()
			r.Render(120, 40, v)
			b.ReportAllocs()
			for b.Loop() {
				r.Render(120, 40, v)
			}
		})
	}
}

func BenchmarkScroll(b *testing.B) {
	v := New(book(b)).Boxed(true)
	r := bloom.New()
	r.Render(120, 40, v)
	b.ReportAllocs()
	for b.Loop() {
		if !v.scrollTo(v.top() + 3) {
			v.ScrollToTop()
		}
		r.Render(120, 40, v)
	}
}

// Another width has every block measured again.
func BenchmarkResize(b *testing.B) {
	v := New(book(b))
	r := bloom.New()
	i := 0
	for b.Loop() {
		i++
		r.Render(100+i%2, 40, v)
	}
}

// BenchmarkAppend is what a word costs at the end of an answer of a few pages, as it's
// written.
func BenchmarkAppend(b *testing.B) {
	text := strings.Repeat(guide(b), 4)
	r := bloom.New()
	v := New(text).Follow(true)
	n := 0
	for b.Loop() {
		n++
		if n%500 == 0 {
			v.SetText(text)
		}
		v.Append(" word")
		r.Render(100, 40, v)
	}
}

func BenchmarkParse(b *testing.B) {
	text := guide(b)
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		parse(text)
	}
}

func BenchmarkSearch(b *testing.B) {
	v := New(book(b))
	re := regexp.MustCompile("(?i)column")
	for b.Loop() {
		v.Search(re)
	}
}
