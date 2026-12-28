// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"testing"

	"bloomfx.dev/bloom"
)

func BenchmarkToolbar(b *testing.B) {
	for _, l := range Looks() {
		for name, w := range map[string]int{"wide": 120, "narrow": 14} {
			b.Run(l.String()+"-"+name, func(b *testing.B) {
				ui := bloom.New()
				m := New(format()...).Look(l)
				b.ReportAllocs()
				for b.Loop() {
					ui.Render(w, 3, m)
				}
			})
		}
	}
}
