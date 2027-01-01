// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package edits

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

// apply makes b of a with the edits, and checks that they are in order and apart.
func apply[T comparable](t *testing.T, a, b []T, es []Edit) (out []T, cost int) {
	t.Helper()
	at, atB := 0, 0
	for i, e := range es {
		if e.FromA < at || e.FromA > e.ToA || e.FromB > e.ToB || i > 0 && e.FromA == at || e.FromA-at != e.FromB-atB {
			t.Fatalf("edit %d of %v is out of order", i, es)
		}
		out = append(append(out, a[at:e.FromA]...), b[e.FromB:e.ToB]...)
		at, atB = e.ToA, e.ToB
		cost += e.ToA - e.FromA + e.ToB - e.FromB
	}
	return append(out, a[at:]...), cost
}

// shortest returns how many have to be dropped and added at least.
func shortest(a, b []byte) int {
	row := make([]int, len(b)+1)
	for i := range a {
		diag := 0
		for j := range b {
			up := row[j+1]
			if a[i] == b[j] {
				row[j+1] = diag + 1
			} else {
				row[j+1] = max(up, row[j])
			}
			diag = up
		}
	}
	return len(a) + len(b) - 2*row[len(b)]
}

func TestBetween(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(1, 2))
	text := func(n, letters int) []byte {
		out := make([]byte, n)
		for i := range out {
			out[i] = 'a' + byte(rng.IntN(letters))
		}
		return out
	}
	for range 20_000 {
		letters := 1 + rng.IntN(8)
		a, b := text(rng.IntN(14), letters), text(rng.IntN(14), letters)
		got, cost := apply(t, a, b, Between(a, b))
		if want := shortest(a, b); !slices.Equal(got, b) || cost != want {
			t.Fatalf("%s to %s: got %s with %d changes, want %d", a, b, got, cost, want)
		}
		if got, _ = apply(t, a, b, Anchored(a, b)); !slices.Equal(got, b) {
			t.Fatalf("%s to %s with anchors: got %s", a, b, got)
		}
	}
}

func TestAnchored(t *testing.T) {
	t.Parallel()
	a := strings.Split("func a {;x;};;func b {;y;}", ";")
	b := strings.Split("func b {;y;};;func a {;x;};;func c {;z;}", ";")
	es := Anchored(a, b)
	got, _ := apply(t, a, b, es)
	if !slices.Equal(got, b) {
		t.Fatalf("got %q", got)
	}
	// One of the functions stays whole.
	kept := map[string]bool{}
	at := 0
	for _, e := range append(es, Edit{FromA: len(a)}) {
		for _, l := range a[at:e.FromA] {
			kept[l] = true
		}
		at = e.ToA
	}
	if (!kept["func a {"] || !kept["x"]) && (!kept["func b {"] || !kept["y"]) {
		t.Errorf("kept %v", kept)
	}
}

// TestLong checks that texts with nothing or little in common don't take long.
func TestLong(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(3, 4))
	const n = 50_000
	a, b := make([]int, n), make([]int, n)
	for i := range a {
		a[i], b[i] = rng.IntN(100), rng.IntN(100)
	}
	start := time.Now()
	for _, diff := range []func(a, b []int) []Edit{Between[int], Anchored[int]} {
		if got, _ := apply(t, a, b, diff(a, b)); !slices.Equal(got, b) {
			t.Fatal("the edits don't make b of a")
		}
	}
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("it took %v", took)
	}
}

func BenchmarkAnchored(b *testing.B) {
	rng := rand.New(rand.NewPCG(5, 6))
	from := make([]int, 20_000)
	for i := range from {
		from[i] = rng.IntN(10_000)
	}
	to := slices.Clone(from)
	for range 500 {
		to[rng.IntN(len(to))] = -rng.IntN(1000)
	}
	b.ReportAllocs()
	for b.Loop() {
		Anchored(from, to)
	}
}
