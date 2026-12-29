// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
)

// big returns an array of n objects of nine values each.
func big(n int) Node {
	out := Node{Kind: Array, Children: make([]Node, n)}
	for i := range out.Children {
		id := strconv.Itoa(i)
		out.Children[i] = Node{Kind: Object, Children: []Node{
			{Kind: Number, Key: "id", Value: id},
			{Kind: String, Key: "name", Value: "service-" + id},
			{Kind: Bool, Key: "ready", Value: strconv.FormatBool(i%7 != 0)},
			{Kind: Null, Key: "owner", Value: "null"},
			{Kind: Object, Key: "limits", Children: []Node{
				{Kind: Number, Key: "cpu", Value: strconv.Itoa(i % 5)}, {Kind: String, Key: "memory", Value: "512Mi"},
			}},
			{Kind: Array, Key: "ports", Children: []Node{{Kind: Number, Value: "8080"}}},
		}}
	}
	return out
}

// BenchmarkLayout draws documents of more and more values, all expanded. Each
// should cost about the same, because only the rows in sight are laid out.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{100, 10_000} {
		b.Run(strconv.Itoa(n*10)+"-values", func(b *testing.B) {
			m := New(big(n)).ExpandTo(-1)
			m.Collection().Step(m.Collection().Len() / 2)
			r := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				r.Render(100, 40, m)
			}
		})
	}
}

// BenchmarkOpen shows a new document of a million values, which should cost next
// to nothing for each value.
func BenchmarkOpen(b *testing.B) {
	doc := big(100_000)
	b.ReportAllocs()
	for b.Loop() {
		New(doc)
	}
}

// BenchmarkFilter filters a million values by text and by an expression.
func BenchmarkFilter(b *testing.B) {
	for name, q := range map[string]string{
		"text":  "service-9999",
		"words": "name 9999",
		"path":  ".[] | select(.limits.cpu > 3 and .id < 100)",
		"all":   "select(.id == 5)",
	} {
		b.Run(name, func(b *testing.B) {
			m := New(big(100_000))
			b.ReportAllocs()
			for b.Loop() {
				if err := m.Filter(q).FilterErr(); err != nil {
					b.Fatal(err)
				}
				m.ClearFilter()
			}
		})
	}
}
