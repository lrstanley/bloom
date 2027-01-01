// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"math/rand/v2"
	"testing"
)

func TestHeights(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // It has to be the same each time.
	var h heights
	var want []int
	check := func(what string) {
		t.Helper()
		sum := 0
		for i, n := range want {
			if got := h.above(i); got != sum {
				t.Fatalf("%s: above(%d) = %d, want %d of %v", what, i, got, sum, want)
			}
			for sub := range n {
				if u, s := h.at(sum + sub); u != i || s != sub {
					t.Fatalf("%s: at(%d) = %d, %d, want %d, %d of %v", what, sum+sub, u, s, i, sub, want)
				}
			}
			sum += n
		}
		if h.total() != sum {
			t.Fatalf("%s: total %d, want %d", what, h.total(), sum)
		}
	}
	for range 200 {
		switch n := r.IntN(4); {
		case n < 2 || len(want) == 0:
			rows := r.IntN(4)
			want = append(want, rows)
			h.add(rows)
			check("add")
		case n == 2:
			i, rows := r.IntN(len(want)), r.IntN(6)
			want[i] = rows
			h.set(i, rows)
			check("set")
		case r.IntN(4) == 0:
			i := r.IntN(len(want) + 1)
			want = want[:i]
			h.cut(i)
			check("cut")
		}
	}
	h.reset(len(want))
	h.fill(func(i int) int { return want[i] })
	check("fill")
}
