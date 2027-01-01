// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package styled

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
)

// big is as large as a petal's styles can be, so a copy of it that escapes is
// a large allocation.
type big struct {
	n int
	_ [32 << 10]byte
}

func TestRef(t *testing.T) {
	t.Parallel()

	own := func(style.Scope) big { return big{n: 1} }
	more := func(b big, _ style.Scope) big { b.n += 10; return b }
	for name, tt := range map[string]struct {
		set    func(*Styles[big])
		finish bool
		want   int
	}{
		"own":           {func(*Styles[big]) {}, false, 1},
		"own finished":  {func(*Styles[big]) {}, true, 11},
		"set":           {func(s *Styles[big]) { s.Set(big{n: 2}) }, false, 2},
		"set finished":  {func(s *Styles[big]) { s.Set(big{n: 2}) }, true, 12},
		"func":          {func(s *Styles[big]) { s.Func(func(style.Scope) big { return big{n: 3} }) }, false, 3},
		"func finished": {func(s *Styles[big]) { s.Func(func(style.Scope) big { return big{n: 3} }) }, true, 13},
		"reset":         {func(s *Styles[big]) { s.Set(big{n: 2}); s.Reset() }, false, 1},
	} {
		s := New(own)
		if tt.finish {
			s = s.Finish(more)
		}
		tt.set(&s)
		bloom.Render(1, 1, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			// Finishing the styles again must not add up.
			for range 3 {
				if ref, in, get := s.Ref(ctx).n, s.In(ctx).n, s.Get().n; ref != tt.want || in != tt.want || get != tt.want {
					t.Errorf("%s: Ref %d, In %d, Get %d, want %d", name, ref, in, get, tt.want)
				}
			}
			return nil
		}))
	}
}

// Ref doesn't copy the petal's own styles to the heap, and neither does In the
// program's that Finish changes.
func TestAllocates(t *testing.T) {
	s := New(func(style.Scope) big { return big{n: 1} })
	set := New(func(style.Scope) big { return big{} }).Finish(func(b big, _ style.Scope) big { b.n++; return b })
	set.Set(big{n: 1})
	bloom.Render(1, 1, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		n := 0
		if got := testing.AllocsPerRun(100, func() { n += s.Ref(ctx).n }); got != 0 {
			t.Errorf("Ref: %v allocations, want none", got)
		}
		if got := testing.AllocsPerRun(100, func() { n += set.In(ctx).n }); got != 0 {
			t.Errorf("In: %v allocations, want none", got)
		}
		return nil
	}))
}

func TestShare(t *testing.T) {
	t.Parallel()
	made := 0
	s := New(func(style.Scope) int { made++; return made })
	shared := s.Share()
	page, panel := style.Default().Scope, style.Default().On(style.Surface)
	a, n := shared.On(page)
	b, m := shared.On(panel)
	if *a == *b || n == m {
		t.Errorf("got %d (%d) and %d (%d) for two layers", *a, n, *b, m)
	}
	for range 3 {
		if c, k := shared.On(page); c != a || k != n {
			t.Error("the styles for the page were made again")
		}
		if c, k := shared.On(panel); c != b || k != m {
			t.Error("the styles for the panel were made again")
		}
	}
	s.Set(40)
	if c, _ := shared.On(page); *c != *a {
		t.Error("they changed along with those they were made of")
	}
}
