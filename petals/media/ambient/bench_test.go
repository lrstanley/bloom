// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
)

// BenchmarkFrame times a whole frame of each scene, in a large terminal.
func BenchmarkFrame(b *testing.B) {
	for _, s := range Scenes() {
		b.Run(s.String(), func(b *testing.B) {
			ui, back := bloom.New(bloom.WithTheme(truecolor())), New(s)
			back.clock.at = grown * time.Second
			ui.ViewSize(200, 60, back)
			b.ReportAllocs()
			for b.Loop() {
				back.clock.at += back.clock.every
				ui.ViewSize(200, 60, back)
			}
		})
	}
}
