// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"cmp"
	"math"
	"slices"
)

// What's in this file doesn't know which way the graph goes. "Along" is that way, such as to the
// right, and "across" is the other one. Each box is in a layer, and lines only go from one layer
// to the next. One that goes further has a bend, a box without a size, in each layer between.

// spot is a cell.
type spot struct{ along, across int }

// gate is where lines go through the frame around a layout.
type gate uint8

const (
	noGate gate = iota
	entry       // before the first layer
	exit        // after the last
)

// vertex is a box to lay out, or a bend.
type vertex struct {
	along, across int // its size
	in, out       int // where, across it, lines come in, and go out
	back          int // how far from there those of wires that go back are
	stretch       bool
	gate          gate

	bend  bool
	layer int
	at    spot
}

// port returns where, across the layout, the lines of a hop leave or reach the vertex.
func (v *vertex) port(leaves, back bool) int {
	at := v.at.across + v.in
	if leaves {
		at = v.at.across + v.out
	}
	if back {
		at += v.back
	}
	return at
}

// wire joins two boxes.
type wire struct {
	from, to int
	head     bool // it has an arrow where it ends
	back     bool // it goes against the others, as it closes a circle

	hops []int // from the first layer to the last, also if it goes back
}

// leg is a straight line. Those of different nets cross without being joined.
type leg struct {
	from, to spot
	net      int
}

// hop is the part of wires between two layers. Wires from the same box share them.
type hop struct {
	a, b int // vertices, b being in the layer after that of a
	back bool
	net  int
	legs []leg
}

// spacing is how much room there is between what's in a layout.
type spacing struct {
	box, beside, line int // across: between boxes, between a box and a line, and between lines
	// Between layers, lines go straight for lead cells before they turn, and for tail after that.
	// They turn step cells apart. Without any that turn, the layers are bare cells apart.
	lead, tail, step, bare int
}

// layered is a layout in layers.
type layered struct {
	space  spacing
	vs     []vertex
	wires  []wire
	hops   []hop
	layers [][]int // the vertices of each, in their order across

	before, after [][]int // the hops to and from each vertex
	pos           []int   // the place of each vertex in its layer
	starts, sizes []int   // of the layers
	nets          int
	size          spot
}

// against returns which of the wires close a circle, so that without them, all go the same way.
// It goes through the graph from the boxes that nothing leads to, and then in order.
func against(n int, wires []wire) []bool {
	out, fed := make([][]int, n), make([]bool, n)
	for i := range wires {
		out[wires[i].from] = append(out[wires[i].from], i)
		fed[wires[i].to] = true
	}
	back := make([]bool, len(wires))
	type step struct{ v, next int }
	seen, open := make([]bool, n), make([]bool, n)
	var way []step
	visit := func(v int) {
		way = append(way, step{v: v})
		seen[v], open[v] = true, true
		for len(way) > 0 {
			s := &way[len(way)-1]
			if s.next == len(out[s.v]) {
				open[s.v] = false
				way = way[:len(way)-1]
				continue
			}
			i := out[s.v][s.next]
			s.next++
			switch to := wires[i].to; {
			case open[to]:
				back[i] = true
			case !seen[to]:
				seen[to], open[to] = true, true
				way = append(way, step{v: to})
			}
		}
	}
	for _, all := range []bool{false, true} {
		for v := range n {
			if !seen[v] && (all || !fed[v]) {
				visit(v)
			}
		}
	}
	return back
}

// arrange lays out boxes. The wires that go back have to be marked.
func arrange(space spacing, vs []vertex, wires []wire) *layered {
	l := &layered{space: space, vs: vs, wires: wires}
	l.assign()
	l.chain()
	l.order()
	l.place()
	l.route()
	return l
}

// assign puts each box in the first layer that's after all that lead to it.
func (l *layered) assign() {
	n := len(l.vs)
	out, left, fed := make([][]int, n), make([]int, n), make([]bool, n)
	for i := range l.wires {
		a, b := l.ends(i)
		out[a] = append(out[a], b)
		left[b]++
		fed[b] = true
	}
	first := 0
	for i := range l.vs {
		if l.vs[i].gate == entry {
			first = 1
		}
	}
	queue := make([]int, 0, n)
	for v := range n {
		if l.vs[v].gate != entry {
			l.vs[v].layer = first
		}
		if left[v] == 0 {
			queue = append(queue, v)
		}
	}
	last := 0
	for at := 0; at < len(queue); at++ {
		v := queue[at]
		last = max(last, l.vs[v].layer)
		for _, to := range out[v] {
			l.vs[to].layer = max(l.vs[to].layer, l.vs[v].layer+1)
			left[to]--
			if left[to] == 0 {
				queue = append(queue, to)
			}
		}
	}
	for v := range l.vs {
		switch {
		case l.vs[v].gate == exit:
			l.vs[v].layer = l.beyond(last)
		case !fed[v] && l.vs[v].gate == noGate:
			// What nothing leads to goes right before the first that it leads to.
			next := math.MaxInt
			for _, to := range out[v] {
				if l.vs[to].gate == noGate {
					next = min(next, l.vs[to].layer)
				}
			}
			if next != math.MaxInt {
				l.vs[v].layer = next - 1
			}
		}
	}
	l.fill()
}

// beyond returns the layer after that of all boxes, which is at least last.
func (l *layered) beyond(last int) int {
	for i := range l.vs {
		if l.vs[i].gate == noGate {
			last = max(last, l.vs[i].layer+1)
		}
	}
	return last
}

// fill puts the boxes in their layers. Those that stretch are as long as the longest in theirs.
func (l *layered) fill() {
	last := 0
	for v := range l.vs {
		last = max(last, l.vs[v].layer)
	}
	l.layers = make([][]int, last+1)
	most := make([]int, last+1)
	for i := range l.vs {
		v := &l.vs[i]
		l.layers[v.layer] = append(l.layers[v.layer], i)
		if v.stretch {
			most[v.layer] = max(most[v.layer], v.along)
		}
	}
	for i := range l.vs {
		if v := &l.vs[i]; v.stretch {
			v.along = most[v.layer]
		}
	}
}

// ends returns the boxes of a wire, the one in the earlier layer first.
func (l *layered) ends(i int) (a, b int) {
	if w := &l.wires[i]; w.back {
		return w.to, w.from
	}
	return l.wires[i].from, l.wires[i].to
}

// chain splits the wires into hops, with bends in the layers that they go through.
func (l *layered) chain() {
	type key struct {
		a, b int
		back bool
	}
	type bend struct {
		from, layer int
		back        bool
	}
	hops, bends := map[key]int{}, map[bend]int{}
	for i := range l.wires {
		w := &l.wires[i]
		first, last := l.ends(i)
		at := first
		for layer := l.vs[first].layer + 1; layer <= l.vs[last].layer; layer++ {
			next := last
			if layer < l.vs[last].layer {
				k := bend{first, layer, w.back}
				v, ok := bends[k]
				if !ok {
					v = len(l.vs)
					bends[k] = v
					l.vs = append(l.vs, vertex{across: 1, bend: true, layer: layer})
					l.layers[layer] = append(l.layers[layer], v)
				}
				next = v
			}
			k := key{at, next, w.back}
			h, ok := hops[k]
			if !ok {
				h = len(l.hops)
				hops[k] = h
				l.hops = append(l.hops, hop{a: at, b: next, back: w.back})
			}
			w.hops = append(w.hops, h)
			at = next
		}
	}
	l.before, l.after = make([][]int, len(l.vs)), make([][]int, len(l.vs))
	for i := range l.hops {
		h := &l.hops[i]
		l.after[h.a] = append(l.after[h.a], i)
		l.before[h.b] = append(l.before[h.b], i)
	}
}

// sweeps is how often the layers are gone through to order and to place what's in them. More
// hardly changes anything.
const sweeps = 12

// order puts what's in each layer in an order in which few lines cross.
func (l *layered) order() {
	l.pos = make([]int, len(l.vs))
	for _, layer := range l.layers {
		l.number(layer)
	}
	best, least := l.copied(), l.crossings()
	for i := range sweeps {
		if least == 0 && i > 0 {
			break
		}
		for k := range l.layers {
			if i%2 == 0 {
				l.sort(l.layers[k], l.before)
			} else {
				l.sort(l.layers[len(l.layers)-1-k], l.after)
			}
		}
		for range 4 {
			if !l.swap() {
				break
			}
		}
		if n := l.crossings(); n < least {
			best, least = l.copied(), n
		}
	}
	l.layers = best
	for _, layer := range l.layers {
		l.number(layer)
	}
}

func (l *layered) copied() [][]int {
	out := make([][]int, len(l.layers))
	for i := range out {
		out[i] = slices.Clone(l.layers[i])
	}
	return out
}

func (l *layered) number(layer []int) {
	for i, v := range layer {
		l.pos[v] = i
	}
}

// other returns the vertex at the other end of hop h than v.
func (l *layered) other(h, v int) int { return l.hops[h].a + l.hops[h].b - v }

// sort orders a layer by where the neighbors on one side are.
func (l *layered) sort(layer []int, hops [][]int) {
	want := make(map[int]float64, len(layer))
	var at []float64
	for i, v := range layer {
		at = at[:0]
		for _, h := range hops[v] {
			o := l.other(h, v)
			at = append(at, (float64(l.pos[o])+0.5)/float64(len(l.layers[l.vs[o].layer])))
		}
		if len(at) == 0 {
			want[v] = (float64(i) + 0.5) / float64(len(layer))
			continue
		}
		want[v] = middle(at)
	}
	slices.SortStableFunc(layer, func(a, b int) int { return cmp.Compare(want[a], want[b]) })
	l.number(layer)
}

// middle returns the median, or the mean of the two in the middle.
func middle(v []float64) float64 {
	slices.Sort(v)
	n := len(v)
	return (v[(n-1)/2] + v[n/2]) / 2
}

// swap swaps neighbors in a layer where that has fewer lines cross, and reports whether any were.
func (l *layered) swap() bool {
	some := false
	for _, layer := range l.layers {
		for i := 1; i < len(layer); i++ {
			a, b := layer[i-1], layer[i]
			if l.crossed(b, a) < l.crossed(a, b) {
				layer[i-1], layer[i] = b, a
				l.pos[a], l.pos[b] = i, i-1
				some = true
			}
		}
	}
	return some
}

// crossed returns how many lines of a and b cross if a is before b.
func (l *layered) crossed(a, b int) (n int) {
	for _, hops := range [][][]int{l.before, l.after} {
		for _, p := range hops[a] {
			for _, q := range hops[b] {
				if l.pos[l.other(p, a)] > l.pos[l.other(q, b)] {
					n++
				}
			}
		}
	}
	return n
}

// crossings returns how many lines cross.
func (l *layered) crossings() (n int) {
	var ends, tree []int
	for k, layer := range l.layers[:len(l.layers)-1] {
		tree = append(tree[:0], make([]int, len(l.layers[k+1])+1)...)
		total := 0
		for _, v := range layer {
			ends = ends[:0]
			for _, h := range l.after[v] {
				ends = append(ends, l.pos[l.hops[h].b])
			}
			// Those before that end further on.
			for _, e := range ends {
				n += total
				for i := e + 1; i > 0; i &= i - 1 {
					n -= tree[i]
				}
			}
			for _, e := range ends {
				for i := e + 1; i < len(tree); i += i & -i {
					tree[i]++
				}
			}
			total += len(ends)
		}
	}
	return n
}

// gap returns the room between two neighbors in a layer.
func (l *layered) gap(a, b int) int {
	switch p, q := l.vs[a].bend, l.vs[b].bend; {
	case p && q:
		return l.space.line
	case p || q:
		return l.space.beside
	}
	return l.space.box
}

// place puts what's in the layers where the lines are as straight as can be, without changing
// the order.
func (l *layered) place() {
	for _, layer := range l.layers {
		at := 0
		for i, v := range layer {
			if i > 0 {
				at += l.gap(layer[i-1], v)
			}
			l.vs[v].at.across = at
			at += l.vs[v].across
		}
	}
	var best []int
	least := math.Inf(1)
	for range sweeps {
		for _, v := range slices.Backward(l.layers) {
			l.align(v, l.after, false)
		}
		for _, layer := range l.layers {
			l.align(layer, l.before, true)
		}
		if b := l.bent(); b < least-1e-9 {
			least, best = b, best[:0]
			for i := range l.vs {
				best = append(best, l.vs[i].at.across)
			}
		}
	}
	first := slices.Min(best)
	for i := range l.vs {
		v := &l.vs[i]
		v.at.across = best[i] - first
		l.size.across = max(l.size.across, v.at.across+v.across)
	}
}

// bent returns how far the lines are from straight.
func (l *layered) bent() (sum float64) {
	for i := range l.hops {
		h := &l.hops[i]
		a, b := &l.vs[h.a], &l.vs[h.b]
		if off := math.Abs(float64(a.port(true, h.back) - b.port(false, h.back))); off > 0 {
			sum += (off + 2) * l.weight(h)
		}
	}
	return sum
}

// weight returns how much it matters that a hop is straight. Long lines matter the most.
func (l *layered) weight(h *hop) float64 {
	switch a, b := l.vs[h.a].bend, l.vs[h.b].bend; {
	case a && b:
		return 8
	case a || b:
		return 2
	}
	return 1
}

// align moves what's in a layer to its neighbors on one side, as near as the order allows: with
// the least squares of how far each is from there.
func (l *layered) align(layer []int, hops [][]int, before bool) {
	type block struct {
		at, weight float64
		n          int
	}
	blocks := make([]block, 0, len(layer))
	var at []float64
	offset := 0
	offsets := make([]int, len(layer))
	for i, v := range layer {
		if i > 0 {
			offset += l.vs[layer[i-1]].across + l.gap(layer[i-1], v)
		}
		offsets[i] = offset
		to, weight := float64(l.vs[v].at.across), 0.05
		if len(hops[v]) > 0 {
			at, weight = at[:0], 0
			for _, h := range hops[v] {
				p, o := &l.hops[h], &l.vs[l.other(h, v)]
				own := l.vs[v].port(!before, p.back) - l.vs[v].at.across
				at = append(at, float64(o.port(before, p.back)-own))
				weight = max(weight, l.weight(p))
			}
			to = middle(at)
		}
		blocks = append(blocks, block{to - float64(offset), weight, 1})
		for k := len(blocks) - 1; k > 0 && blocks[k-1].at > blocks[k].at; k-- {
			p, q := blocks[k-1], blocks[k]
			w := p.weight + q.weight
			blocks[k-1] = block{(p.at*p.weight + q.at*q.weight) / w, w, p.n + q.n}
			blocks = blocks[:k]
		}
	}
	i := 0
	for _, b := range blocks {
		for range b.n {
			l.vs[layer[i]].at.across = int(math.Round(b.at)) + offsets[i]
			i++
		}
	}
}
