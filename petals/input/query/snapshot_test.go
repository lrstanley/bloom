// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"fmt"
	"testing"

	"bloomfx.dev/petals/input"

	"bloomfx.dev/bloom"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again, run
// the tests with UPDATE_SNAPSHOTS=true.

// scenes returns what's drawn.
func scenes() map[string]func() bloom.Child {
	const text = "status:open label:bug author:!bot age:>7d timeout"
	field := func(l Look) *Model {
		return New(fields()...).Look(l).Label("Issues").Placeholder("Search issues").Count(42, 318).
			History(input.NewHistory("login"))
	}
	typed := func(q *Model, s string) *Model {
		for _, r := range s {
			q.HandleKey(press(r), nil)
		}
		return q
	}
	beside := func(q *Model, naming bool) bloom.Child {
		s := NewSaved(q, Search{"my open bugs", text, 42}, Search{"needs triage", "status:open", 17})
		if naming {
			s.Add()
		}
		return bloom.Row(bloom.Fill(q), bloom.Fixed(26, s))
	}
	out := map[string]func() bloom.Child{
		"empty":    func() bloom.Child { return field(Boxed) },
		"fields":   func() bloom.Child { q := field(Boxed); q.Open(); return q },
		"values":   func() bloom.Child { return typed(field(Boxed), "status:open timeout label:b") },
		"hints":    func() bloom.Child { return typed(field(Boxed), "age:") },
		"no-match": func() bloom.Child { return typed(field(Boxed), "status:zz") },
		"invalid":  func() bloom.Child { return field(Boxed).Count(0, 318).SetText("status:open age:soon timeout") },
		"disabled": func() bloom.Child { return field(Boxed).SetText(text).Disabled(true) },
		"saved":    func() bloom.Child { return beside(field(Boxed).SetText(text), false) },
		"naming":   func() bloom.Child { return beside(field(Boxed).SetText(text), true) },
	}
	for _, l := range []Look{Inset, Boxed, Underline, Inline} {
		out["look-"+l.String()] = func() bloom.Child {
			blurred := field(l).SetText(text)
			blurred.Blur()
			return bloom.Column(bloom.Auto(field(l).SetText(text)), bloom.Fixed(1, nil), bloom.Auto(blurred))
		}
	}
	return out
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		for name, scene := range scenes() {
			for _, size := range [][2]int{{80, 12}, {40, 8}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", name, depth, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, tm.render(size[0], size[1], scene()))
				})
			}
		}
	}
}
