// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"fmt"
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/input"
)

// lots returns n options, which are services with a few kinds of names.
func lots(n int) []Option[string] {
	kinds := []string{"api", "worker", "indexer", "proxy", "bench"}
	out := make([]Option[string], n)
	for i := range out {
		v := fmt.Sprintf("svc-%d-%s", i, kinds[i%len(kinds)])
		out[i] = Option[string]{Value: v, Detail: "ns-" + strconv.Itoa(i%40)}
	}
	return out
}

// BenchmarkComboType measures a typed key: matching the options to what's
// typed, and drawing the menu. It runs with more and more options.
func BenchmarkComboType(b *testing.B) {
	for _, n := range []int{100, 10_000, 100_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			c := NewCombo(lots(n)...)
			r := bloom.New()
			queries := []string{"s", "sv", "svc1", "svc1w", "idx"}
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				c.in.SetValue(queries[i%len(queries)])
				c.edited(input.ChangeMsg{})
				r.Render(60, 14, c)
				i++
			}
		})
	}
}

// BenchmarkTags measures drawing a field with more and more tags in it.
func BenchmarkTags(b *testing.B) {
	for _, n := range []int{5, 50} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			tags := make([]string, n)
			for i := range tags {
				tags[i] = "tag-" + strconv.Itoa(i)
			}
			m := NewTags(lots(100)...).Look(Boxed).SetValue(tags)
			r := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				r.Render(60, 14, m)
			}
		})
	}
}
