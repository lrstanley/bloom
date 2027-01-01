// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code/lang"
)

// large returns a file of n lines, where every tenth has changed.
func large(n int) File {
	var changed []int
	for i := 5; i < n; i += 10 {
		changed = append(changed, i)
	}
	return numbered(n, changed...)
}

// BenchmarkLayout draws files of increasing length, scrolled to the middle. Each should cost
// the same, because only the rows in sight are read.
func BenchmarkLayout(b *testing.B) {
	for _, m := range []Mode{Unified, Split} {
		for _, n := range []int{100, 10_000, 200_000} {
			b.Run([]string{"", "unified", "split"}[m]+"/"+strconv.Itoa(n), func(b *testing.B) {
				f := large(n)
				v := New(f).Highlighter(lang.For).Mode(m).Actions(Stage(), Revert())
				r := bloom.New()
				r.Render(140, 50, v)
				v.Go(At{0, len(f.Hunks) / 2})
				for range 5 {
					r.Render(140, 50, v)
				}
				b.ReportAllocs()
				for b.Loop() {
					r.Render(140, 50, v)
				}
			})
		}
	}
}

// BenchmarkScroll scrolls through a file, a row for each frame.
func BenchmarkScroll(b *testing.B) {
	v := New(large(10_000)).Highlighter(lang.For).Mode(Split).Actions(Stage(), Revert())
	r := bloom.New()
	r.Render(140, 50, v)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		v.scroll(i%9000, 0)
		r.Render(140, 50, v)
	}
}

// BenchmarkWrap draws a file with lines that wrap, in one size, and in another for each
// frame, where all of them wrap anew.
func BenchmarkWrap(b *testing.B) {
	var old, text strings.Builder
	for i := range 20_000 {
		s := "line " + strconv.Itoa(i) + strings.Repeat(" has some more words", i%9) + "\n"
		text.WriteString(s)
		if i%10 == 5 {
			s = "before " + s
		}
		old.WriteString(s)
	}
	for _, resize := range []bool{false, true} {
		b.Run("resize="+strconv.FormatBool(resize), func(b *testing.B) {
			v := New(Compare("a", "a", old.String(), text.String())).Highlighter(lang.For).Mode(Split).Wrap(true)
			r := bloom.New()
			r.Render(140, 50, v)
			v.Go(At{0, 1000})
			r.Render(140, 50, v)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				w := 140
				if resize {
					w -= i % 20
				}
				r.Render(w, 50, v)
			}
		})
	}
}

// BenchmarkAdded draws a file that was added, as a patch has it: all of it is one hunk.
func BenchmarkAdded(b *testing.B) {
	for _, n := range []int{100, 100_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			f := Compare("", "a.go", "", strings.Repeat("x := 1\n", n))
			files, err := Parse(f.Patch())
			if err != nil {
				b.Fatal(err)
			}
			v := New(files...).Highlighter(lang.For)
			r := bloom.New()
			r.Render(140, 50, v)
			v.scroll(n/2, 0)
			v.ToggleSplit() // what's at the top has to be looked for
			b.ReportAllocs()
			for b.Loop() {
				r.Render(140, 50, v)
			}
		})
	}
}

// BenchmarkBuild makes the rows of a file, as when a hunk is folded.
func BenchmarkBuild(b *testing.B) {
	for _, wrap := range []bool{false, true} {
		b.Run("wrap="+strconv.FormatBool(wrap), func(b *testing.B) {
			v := New(large(20_000)).Mode(Split).Wrap(wrap)
			r := bloom.New()
			r.Render(140, 50, v)
			b.ReportAllocs()
			for b.Loop() {
				v.changed()
				v.rows()
			}
		})
	}
}

// BenchmarkCompare compares two texts.
func BenchmarkCompare(b *testing.B) {
	f := large(20_000)
	before, after, _ := f.Text()
	b.ReportAllocs()
	for b.Loop() {
		Compare("a", "a", before, after)
	}
}
