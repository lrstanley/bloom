// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"encoding/binary"
	"slices"
)

// net is the lines between two layers that are joined: those from one box, or if all of them go
// to the same ones, from several. In it, they turn at the same place along the way.
type net struct {
	ins, outs []int // where they come from and go to, across
	lo, hi    int
	track     int // where they turn, or -1 if they don't
	hops      []int

	// If there's no place where it can turn without going over another net's lines, it does so
	// twice. It then goes to mid first, and then is the one in the second half of it.
	second int // or -1
	mid    int
}

func (n *net) span() {
	all := slices.Concat(n.ins, n.outs)
	n.lo, n.hi = slices.Min(all), slices.Max(all)
}

// route finds the way of the lines between the layers, and with that, how far those are apart.
func (l *layered) route() {
	l.starts, l.sizes = make([]int, len(l.layers)), make([]int, len(l.layers))
	for k, layer := range l.layers {
		for _, v := range layer {
			l.sizes[k] = max(l.sizes[k], l.vs[v].along)
		}
	}
	for k := range l.layers {
		for _, v := range l.layers[k] {
			l.vs[v].at.along = l.starts[k]
		}
		if k+1 < len(l.layers) {
			l.starts[k+1] = l.starts[k] + l.sizes[k] + l.channel(k)
		}
	}
	last := len(l.layers) - 1
	l.size.along = l.starts[last] + l.sizes[last]
}

// channel routes the lines after layer k, and returns how wide it is there.
func (l *layered) channel(k int) int {
	nets := l.netsAfter(k)
	nets, l.size.across = split(nets, l.size.across)
	turns := tracks(nets)
	wide := l.space.bare
	if turns > 0 {
		wide = l.space.lead + (turns-1)*l.space.step + 1 + l.space.tail
	}
	from := l.starts[k] + l.sizes[k]
	at := func(n *net) int { return from + l.space.lead + n.track*l.space.step }
	for i := range nets {
		n := &nets[i]
		for _, h := range n.hops {
			p := &l.hops[h]
			a, b := &l.vs[p.a], &l.vs[p.b]
			p.net = l.nets + i
			x0, x1 := l.starts[k]+a.along, from+wide-1
			y0, y1 := a.port(true, p.back), b.port(false, p.back)
			turn := func(x, to int) {
				p.legs = append(p.legs, leg{spot{x0, y0}, spot{x, y0}, p.net}, leg{spot{x, y0}, spot{x, to}, p.net})
				x0, y0 = x, to
			}
			switch {
			case n.second >= 0:
				turn(at(n), n.mid)
				turn(at(&nets[n.second]), y1)
			case y0 != y1:
				turn(at(n), y1)
			}
			p.legs = append(p.legs, leg{spot{x0, y0}, spot{x1, y1}, p.net})
		}
	}
	l.nets += len(nets)
	return wide
}

// netsAfter joins the hops after layer k to nets.
func (l *layered) netsAfter(k int) []net {
	var nets []net
	same := map[string]int{} // by where it goes
	for _, v := range l.layers[k] {
		for _, back := range []bool{false, true} {
			var hops, to []int
			for _, h := range l.after[v] {
				if l.hops[h].back == back {
					hops = append(hops, h)
					to = append(to, l.hops[h].b)
				}
			}
			if len(hops) == 0 {
				continue
			}
			slices.Sort(to)
			key := []byte{0}
			if back {
				key[0] = 1
			}
			for _, t := range to {
				key = binary.AppendUvarint(key, uint64(t)) //nolint:gosec // none is below zero
			}
			i, ok := same[string(key)]
			if !ok {
				i = len(nets)
				same[string(key)] = i
				nets = append(nets, net{second: -1})
				for _, t := range to {
					nets[i].outs = append(nets[i].outs, l.vs[t].port(false, back))
				}
			}
			nets[i].hops = append(nets[i].hops, hops...)
			nets[i].ins = append(nets[i].ins, l.vs[v].port(true, back))
		}
	}
	for i := range nets {
		nets[i].span()
	}
	return nets
}

// first reports whether n has to turn before o does. Otherwise a line that comes into n would go
// over one that goes out of o, as both are in the same row.
func (n *net) first(o *net) bool {
	return slices.ContainsFunc(n.ins, func(at int) bool { return slices.Contains(o.outs, at) })
}

// split splits nets that would each have to turn before the other, or before one that has to
// before the other. It returns them, and how much room there has to be across, which can be a
// little more than there is.
func split(nets []net, wide int) (all []net, across int) {
	taken := map[int]bool{}
	for i := range nets {
		for _, at := range slices.Concat(nets[i].ins, nets[i].outs) {
			taken[at] = true
		}
	}
	for {
		i := circle(nets)
		if i < 0 {
			return nets, wide
		}
		n := &nets[i]
		mid := (n.lo + n.hi) / 2
		for d := 1; mid < 0 || mid > wide || taken[mid]; d++ { // from the middle
			mid += d * (d%2*2 - 1)
		}
		taken[mid] = true
		wide = max(wide, mid+1)
		rest := net{outs: n.outs, second: -1, mid: mid}
		n.outs, n.mid, n.second = nil, mid, len(nets)
		n.lo, n.hi = min(slices.Min(n.ins), mid), max(slices.Max(n.ins), mid)
		rest.lo, rest.hi = min(slices.Min(rest.outs), mid), max(slices.Max(rest.outs), mid)
		nets = append(nets, rest)
	}
}

// circle returns a net that has to turn before others that have to before it, and that can be
// split, or -1.
func circle(nets []net) int {
	const (
		fresh = iota
		open
		done
	)
	state := make([]uint8, len(nets))
	var way []int
	var visit func(i int) int
	visit = func(i int) int {
		state[i] = open
		way = append(way, i)
		for o := range nets {
			if o == i || nets[o].lo == nets[o].hi || !nets[i].before(&nets[o], o) {
				continue
			}
			switch state[o] {
			case open:
				for _, k := range way[slices.Index(way, o):] {
					if nets[k].second < 0 && len(nets[k].ins) > 0 {
						return k
					}
				}
			case fresh:
				if k := visit(o); k >= 0 {
					return k
				}
			}
		}
		state[i] = done
		way = way[:len(way)-1]
		return -1
	}
	for i := range nets {
		if state[i] == fresh && nets[i].lo < nets[i].hi {
			if k := visit(i); k >= 0 {
				return k
			}
		}
	}
	return -1
}

// before reports whether n has to turn before o, which has the number i.
func (n *net) before(o *net, i int) bool { return n.second == i || n.first(o) }

// cost returns how many lines cross if n turns before o.
func (n *net) cost(o *net) (sum int) {
	touch := func(at int, in *net) {
		switch {
		case at > in.lo && at < in.hi:
			sum++
		case at == in.lo || at == in.hi:
			sum += 3 // it looks as if they were joined
		}
	}
	for _, at := range o.ins {
		touch(at, n)
	}
	for _, at := range n.outs {
		touch(at, o)
	}
	return sum
}

// most is how many nets between two layers are ordered with care, as that takes a while.
const most = 80

// tracks says where each net turns, and returns how many places that are.
func tracks(nets []net) int {
	var turn []int
	for i := range nets {
		if nets[i].track = -1; nets[i].lo < nets[i].hi {
			turn = append(turn, i)
		}
	}
	// Of those that go down, the lower ones are first, and of those that go up, the upper ones.
	slices.SortStableFunc(turn, func(a, b int) int {
		p, q := &nets[a], &nets[b]
		down := func(n *net) bool { return len(n.ins) > 0 && n.ins[0] == n.lo }
		if down(p) && down(q) {
			return q.lo - p.lo
		}
		return p.lo - q.lo
	})
	n := len(turn)
	costs := make([][]int, n)
	for i := range turn {
		costs[i] = make([]int, n)
		for j := range turn {
			if i == j {
				continue
			}
			costs[i][j] = nets[turn[i]].cost(&nets[turn[j]])
			if nets[turn[j]].before(&nets[turn[i]], turn[i]) {
				costs[i][j] += forbidden
			}
		}
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	for round := 0; round < 4 && n <= most; round++ {
		if !improve(order, costs) {
			break
		}
	}
	order = allowed(order, costs)
	all := 0
	for p, i := range order {
		a := &nets[turn[i]]
		a.track = 0
		for _, j := range order[:p] {
			b := &nets[turn[j]]
			if a.lo <= b.hi && b.lo <= a.hi || b.second == turn[i] {
				a.track = max(a.track, b.track+1)
			}
		}
		all = max(all, a.track+1)
	}
	return all
}

// forbidden is what it costs to have two nets turn in an order that they can't.
const forbidden = 1 << 20

// allowed returns the order that's the nearest to one, and that has no net turn before one that
// has to be before it.
func allowed(order []int, costs [][]int) []int {
	out := make([]int, 0, len(order))
	for left := slices.Clone(order); len(left) > 0; {
		next := slices.IndexFunc(left, func(i int) bool {
			return !slices.ContainsFunc(left, func(o int) bool { return o != i && costs[i][o] >= forbidden })
		})
		next = max(next, 0)
		out = append(out, left[next])
		left = slices.Delete(left, next, next+1)
	}
	return out
}

// improve moves each net to where it costs the least, and reports whether one moved.
func improve(order []int, costs [][]int) bool {
	moved := false
	for i := range order {
		// Nets are moved by their number, so that each has its turn.
		at := slices.Index(order, i)
		best, least, sum := at, 0, 0
		for p := at - 1; p >= 0; p-- {
			if sum += costs[i][order[p]] - costs[order[p]][i]; sum < least {
				best, least = p, sum
			}
		}
		sum = 0
		for p := at + 1; p < len(order); p++ {
			if sum += costs[order[p]][i] - costs[i][order[p]]; sum < least {
				best, least = p, sum
			}
		}
		if best != at {
			order = slices.Delete(order, at, at+1)
			order = slices.Insert(order, best, i)
			moved = true
		}
	}
	return moved
}
