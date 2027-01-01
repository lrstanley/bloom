// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package edits finds what was changed between two sequences, such as the lines of two
// texts or the words of two lines.
package edits

// Edit says that a[FromA:ToA] was replaced by b[FromB:ToB]. One of them can be empty.
type Edit struct{ FromA, ToA, FromB, ToB int }

// most is how many edits are looked through at most before a sequence is split where the
// search got the furthest. The result then isn't the shortest, but it's found in time that
// grows with the length alone.
const most = 512

// Between returns the edits that make b of a, in order, with something that's the same
// between any two. It uses as few as it can (Myers), unless there are hundreds.
func Between[T comparable](a, b []T) []Edit { return between(a, b, false) }

// Anchored is [Between], but what's in both a and b only once is taken to be the same
// first, as far as it's in the same order (patience diff). For the lines of code, that
// keeps functions whole, where the shortest edit would match up unrelated brackets and
// blank lines.
func Anchored[T comparable](a, b []T) []Edit { return between(a, b, true) }

func between[T comparable](a, b []T, anchored bool) []Edit {
	// Numbers are faster to compare than strings.
	numbers := make(map[T]int, len(a))
	number := func(s []T) []int {
		out := make([]int, len(s))
		for i, v := range s {
			n, ok := numbers[v]
			if !ok {
				n = len(numbers)
				numbers[v] = n
			}
			out[i] = n
		}
		return out
	}
	d := differ{a: number(a), b: number(b)}
	if anchored {
		d.seen = make([]seen, len(numbers))
	}
	d.run(0, len(a), 0, len(b))
	return d.out
}

type differ struct {
	a, b []int
	seen []seen // by number, or nil to not look for anchors
	out  []Edit
	// ahead and back are how far along a the search got on each diagonal, from the start
	// and from the end.
	ahead, back []int
}

// seen is how often something is in the parts of a and b that are looked at, and where.
type seen struct{ inA, inB, atB int }

// add adds an edit, or extends the last one.
func (d *differ) add(e Edit) {
	if n := len(d.out); n > 0 && d.out[n-1].ToA == e.FromA && d.out[n-1].ToB == e.FromB {
		d.out[n-1].ToA, d.out[n-1].ToB = e.ToA, e.ToB
		return
	}
	d.out = append(d.out, e)
}

// run finds the edits of a[a0:a1] and b[b0:b1].
func (d *differ) run(a0, a1, b0, b1 int) {
	for {
		for a0 < a1 && b0 < b1 && d.a[a0] == d.b[b0] {
			a0, b0 = a0+1, b0+1
		}
		for a0 < a1 && b0 < b1 && d.a[a1-1] == d.b[b1-1] {
			a1, b1 = a1-1, b1-1
		}
		if a0 == a1 && b0 == b1 {
			return
		}
		if a0 == a1 || b0 == b1 {
			d.add(Edit{FromA: a0, ToA: a1, FromB: b0, ToB: b1})
			return
		}
		if anchors := d.anchors(a0, a1, b0, b1); len(anchors) > 0 {
			for _, at := range anchors {
				d.run(a0, at[0], b0, at[1])
				a0, b0 = at[0], at[1]
			}
			// The rest starts with the last anchor.
			continue
		}
		x, y := d.middle(d.a[a0:a1], d.b[b0:b1])
		d.run(a0, a0+x, b0, b0+y)
		a0, b0 = a0+x, b0+y
	}
}

// anchors returns the longest run of pairs, in order, of what's in both parts only once.
func (d *differ) anchors(a0, a1, b0, b1 int) [][2]int {
	if d.seen == nil {
		return nil
	}
	for _, n := range d.a[a0:a1] {
		d.seen[n].inA++
	}
	for i, n := range d.b[b0:b1] {
		d.seen[n].inB++
		d.seen[n].atB = b0 + i
	}
	// tails[i] is the pair that the best run of i+1 pairs ends in, and before the one that
	// comes before each pair.
	var pairs [][2]int
	var tails, before []int
	for i, n := range d.a[a0:a1] {
		s := d.seen[n]
		if s.inA != 1 || s.inB != 1 {
			continue
		}
		lo, hi := 0, len(tails)
		for lo < hi {
			if m := (lo + hi) / 2; pairs[tails[m]][1] < s.atB {
				lo = m + 1
			} else {
				hi = m
			}
		}
		prev := -1
		if lo > 0 {
			prev = tails[lo-1]
		}
		if lo == len(tails) {
			tails = append(tails, 0)
		}
		tails[lo] = len(pairs)
		pairs, before = append(pairs, [2]int{a0 + i, s.atB}), append(before, prev)
	}
	for _, n := range d.a[a0:a1] {
		d.seen[n] = seen{}
	}
	for _, n := range d.b[b0:b1] {
		d.seen[n] = seen{}
	}
	if len(tails) == 0 {
		return nil
	}
	out := make([][2]int, len(tails))
	for i, p := len(tails)-1, tails[len(tails)-1]; p >= 0; i, p = i-1, before[p] {
		out[i] = pairs[p]
	}
	return out
}

// unreached is on a diagonal that the search can't be on.
const unreached = -1 << 40

// middle returns a point that the shortest way from the start to the end of a and b goes
// through, which is neither of them. Both must have something, and differ at both ends.
// It searches from both sides until they meet, as Myers' algorithm in linear space.
func (d *differ) middle(a, b []int) (x, y int) {
	n, m := len(a), len(b)
	delta, zero := n-m, n+m+1
	size := 2*zero + 1
	if len(d.ahead) < size {
		d.ahead, d.back = make([]int, size), make([]int, size)
	}
	ahead := search{v: d.ahead[:size], n: n, m: m, same: func(x, y int) bool { return a[x] == b[y] }}
	back := search{v: d.back[:size], n: n, m: m, same: func(x, y int) bool { return a[n-1-x] == b[m-1-y] }}
	ahead.v[zero+1], back.v[zero+1] = 0, 0
	odd := delta%2 != 0
	for cost := 0; ; cost++ {
		for k := -cost; k <= cost; k += 2 {
			x = ahead.step(cost, k)
			if o := delta - k; odd && x >= 0 && o > -cost && o < cost && x+back.v[zero+o] >= n {
				return x, x - k
			}
		}
		for k := -cost; k <= cost; k += 2 {
			x = back.step(cost, k)
			if o := delta - k; !odd && x >= 0 && o >= -cost && o <= cost && x+ahead.v[zero+o] >= n {
				return n - x, m - (x - k)
			}
		}
		if cost == most {
			return ahead.furthest(cost)
		}
	}
}

// search is how far a search got on each diagonal, where x-y is the same, from one end of
// two lists of n and m.
type search struct {
	v    []int // the x on diagonal k, at the middle of v + k
	n, m int
	same func(x, y int) bool
}

// step goes one edit further on diagonal k, and then along what's the same.
func (s *search) step(cost, k int) int {
	at := len(s.v)/2 + k
	x := unreached
	if cost == 0 {
		x = 0
	} else {
		if k > -cost && s.v[at-1] < s.n { // drop one of the first list
			x = s.v[at-1] + 1
		}
		if k < cost && s.v[at+1] > x && s.v[at+1]-k <= s.m { // add one of the second
			x = s.v[at+1]
		}
	}
	if x < 0 {
		x = unreached
	}
	for x >= 0 && x < s.n && x-k < s.m && s.same(x, x-k) {
		x++
	}
	s.v[at] = x
	return x
}

// furthest returns the point that's the furthest from the start.
func (s *search) furthest(cost int) (x, y int) {
	best := unreached
	for k := -cost; k <= cost; k += 2 {
		if at := s.v[len(s.v)/2+k]; at >= 0 && 2*at-k > best {
			best, x, y = 2*at-k, at, at-k
		}
	}
	return x, y
}
