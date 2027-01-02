// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// many returns an editor of 1000 bindings, of 50 widgets. They're registered only for the
// benchmarks, since the other tests have no use for them.
var many = sync.OnceValue(func() *key.Map {
	for w := range 50 {
		var bs []key.Binding
		for i := range 20 {
			bs = append(bs, key.New(fmt.Sprintf("many%d.do-%d", w, i), fmt.Sprintf("do %d", i), fmt.Sprintf("g %c", 'a'+i), fmt.Sprintf("f%d", i+1)))
		}
		key.Register(bs)
	}
	km, _ := key.NewMap(map[string][]string{"many25.do-3": {"f1", "x"}}) //nolint:errcheck // one conflicts
	return km
})

func manyEditor() *Model {
	return New(many()).Only(func(b key.Binding) bool { return strings.HasPrefix(b.ID, "many") })
}

// BenchmarkLayout draws a screen in the middle of many bindings.
func BenchmarkLayout(b *testing.B) {
	m := manyEditor()
	r := bloom.New()
	r.Render(100, 40, m)
	m.SetCursor("many25.do-3")
	b.ReportAllocs()
	for b.Loop() {
		r.Render(100, 40, m)
	}
}

// BenchmarkUpdate handles a message that the editor has no use for.
func BenchmarkUpdate(b *testing.B) {
	m := manyEditor()
	r := bloom.New()
	r.Render(100, 40, m)
	b.ReportAllocs()
	for b.Loop() {
		m.Update(tea.MouseMotionMsg{X: 1, Y: 1}, r.Frame())
	}
}

// BenchmarkSearch searches many bindings.
func BenchmarkSearch(b *testing.B) {
	m := manyEditor()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		m.Search([]string{"do 19", `"g"`}[i%2])
	}
}

// BenchmarkRecord presses a key that's recorded, which looks for what else has it.
func BenchmarkRecord(b *testing.B) {
	m := manyEditor()
	m.SetCursor("many25.do-3")
	b.ReportAllocs()
	for b.Loop() {
		m.Change()
		m.stroke(press("f2"))
	}
}
