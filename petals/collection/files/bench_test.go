// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"fmt"
	"io/fs"
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
)

// large returns a browser of a directory with n files, which has been read.
func large(n int) *Model {
	m := New(project()).Multiple(true)
	es := make([]Entry, n)
	for i := range es {
		name := fmt.Sprintf("file%06d.go", i)
		es[i] = Entry{Path: name, Name: name, Mode: fs.FileMode(0o644), Size: int64(i)}
	}
	m.dirs["."] = &listing{entries: es, read: true}
	m.show()
	return m
}

// BenchmarkFrame draws a frame, which must not depend on how many files there
// are.
func BenchmarkFrame(b *testing.B) {
	for _, n := range []int{100, 50_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := large(n)
			r := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				r.Render(110, 30, m)
			}
		})
	}
}

// BenchmarkShow fills the rows from a directory that was read.
func BenchmarkShow(b *testing.B) {
	m := large(50_000)
	b.ReportAllocs()
	for b.Loop() {
		m.show()
	}
}
