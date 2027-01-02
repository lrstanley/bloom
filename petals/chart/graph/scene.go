// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"cmp"
	"image"
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/safe"
)

// group is a [Group] with the nodes in it.
type group struct {
	Group

	members []int
}

// item is what's on screen for a node, a folded group, or the frame around one that isn't.
type item struct {
	key   string
	node  int // or -1
	group int // that it stands for, or -1
	in    int // the group whose frame it's in, or -1

	text, detail, more string
	cut                bool // text or detail didn't fit
	status             Status
	tone               style.Tone

	rect image.Rectangle // counted from the top left of the graph
}

// open reports whether it's the frame of a group.
func (it *item) open(s *scene) bool { return it.group >= 0 && !s.shut[it.group] }

// line is what's drawn for some edges.
type line struct {
	legs  []leg // along is to the right, and across is down
	tip   image.Point
	arrow string // at the tip, if there's one
	edges []int

	a, b int // the items that it goes from and to, for [Free]
}

// scene is where everything is.
type scene struct {
	looks

	flow   Flow
	items  []item // in the order of the nodes
	frames []item
	lines  []line
	shut   []bool         // the groups that are folded
	at     map[string]int // the item with a key
	holder []int          // the item that a node is in
	size   image.Point
	nets   int
}

// link is an edge as the numbers of its nodes. A group has the number after all nodes and the
// groups before it.
type link struct{ from, to int }

// arrange works out where everything is, for the way it's drawn.
func (m *Model) arrange(st *Styles, k looks) {
	s := &scene{
		looks: k, flow: m.flow, at: map[string]int{},
		shut: make([]bool, len(m.groups)), holder: make([]int, len(m.nodes)),
	}
	was := m.scene
	m.scene, m.stale = s, false
	for i := range m.groups {
		s.shut[i] = m.folded[m.groups[i].Key]
	}
	m.itemize(s, st)
	if s.flow == Free {
		m.scatter(was)
		return
	}
	m.layer(s)
}

// itemize makes the items, without their places.
func (m *Model) itemize(s *scene, st *Styles) {
	shown := make([]bool, len(m.groups))
	for i := range m.nodes {
		n := &m.nodes[i]
		it := item{
			key: n.key(), node: i, group: -1, in: -1,
			text: safe.Line(n.Text), detail: safe.Line(n.Detail), status: n.Status, tone: n.tone(),
		}
		if g, ok := m.groupOf[n.Group]; ok && n.Group != "" {
			if it.in = g; s.shut[g] {
				if shown[g] {
					s.holder[i] = s.at[m.groups[g].Key]
					continue
				}
				it = m.folding(g)
			}
			if !s.shut[g] && !shown[g] && s.flow != Free {
				s.frames = append(s.frames, item{key: m.groups[g].Key, node: -1, group: g, in: -1, text: m.groups[g].Text})
			}
			shown[g] = true
		}
		s.holder[i] = len(s.items)
		if _, ok := s.at[it.key]; !ok {
			s.at[it.key] = len(s.items)
		}
		s.measure(&it, st, m.widest)
		s.items = append(s.items, it)
	}
}

// folding returns the item of a folded group.
func (m *Model) folding(g int) item {
	of := &m.groups[g]
	status := cmp.Or(of.Status, sum(m.nodes, of.members))
	return item{
		key: of.Key, node: -1, group: g, in: -1, text: of.Text, detail: safe.Line(of.Detail),
		more: "+" + strconv.Itoa(len(of.members)), status: status, tone: status.Tone(),
	}
}

// before returns what's before the text of an item.
func (it *item) before(st *Styles) (fold, mark string) {
	if it.group >= 0 {
		fold = st.Folded + " "
	}
	if g := st.Glyphs[it.status]; g != "" {
		mark = g + " "
	}
	return fold, mark
}

const moreGap = 2 // before the number of nodes in a folded group

// measure cuts the texts of an item, and sets how large it is.
func (s *scene) measure(it *item, st *Styles, widest int) {
	cut := func(t *string, room int) int {
		w := s.method.StringWidth(*t)
		if w > room {
			*t, it.cut = fit.Clip(*t, room, "…", s.method), true
			w = s.method.StringWidth(*t)
		}
		return w
	}
	fold, mark := it.before(st)
	w := cut(&it.text, widest) + s.method.StringWidth(fold+mark)
	if it.more != "" {
		w += moreGap + len(it.more)
	}
	size := image.Pt(w+2, 1)
	if s.look == Boxed {
		size = image.Pt(w+4, 3)
		if it.detail != "" {
			size = image.Pt(max(w, cut(&it.detail, max(w, widest)))+4, 4)
		}
	}
	it.rect = image.Rectangle{Max: size}
}

// frame is the room that the line around an open group takes, and what's inside of that.
const frame = 1

// spaces returns how far what's on screen is apart, and how much room there is inside of a
// frame, along and across.
func (f Flow) spaces(l Look) (sp spacing, along, across int) {
	if f == Down {
		return spacing{box: 3, beside: 2, line: 1, lead: 1, tail: 1, step: 1, bare: 2}, 0, 2
	}
	sp = spacing{box: 1, beside: 1, line: 0, lead: 2, tail: 2, step: 2, bare: 4}
	if l == Compact {
		sp.beside = 0
	}
	return sp, 2, 0
}

// vertex returns the box of an item for a layout.
func (s *scene) vertex(it *item) vertex {
	w, h := it.rect.Dx(), it.rect.Dy()
	v := vertex{along: w, across: h, stretch: s.look == Boxed}
	if s.flow == Down {
		v.along, v.across = h, w
		v.in = w / 2
		if v.in+3 < w {
			v.back = 2
		}
	} else if s.look == Boxed {
		v.in = 1
		if h > 3 {
			v.back = 1
		}
	}
	v.out = v.in
	return v
}

// layer places the items in layers. What's in an open group is laid out by itself, and then it's
// a single box for the rest. Edges go through its frame at one place.
func (m *Model) layer(s *scene) {
	// The boxes of the layout are the items that aren't in a frame, and the frames.
	boxes := make([]*item, 0, len(s.items))
	boxOf := make([]int, len(s.items)) // of the item, or of the frame it's in
	frameOf := make([]int, len(m.groups))
	for i := range s.frames {
		frameOf[s.frames[i].group] = -1 - i
	}
	for i := range s.items {
		it := &s.items[i]
		if it.in < 0 || s.shut[it.in] {
			boxOf[i] = len(boxes)
			boxes = append(boxes, it)
			continue
		}
		at := frameOf[it.in]
		if at < 0 { // the first in it
			at = len(boxes)
			boxes = append(boxes, &s.frames[-1-frameOf[it.in]])
			frameOf[it.in] = at
		}
		boxOf[i] = at
	}
	// Edges between the same boxes are one wire.
	outer := newWiring()
	inner := make(map[int]*wiring, len(s.frames)) // by box
	for i := range s.frames {
		inner[frameOf[s.frames[i].group]] = newWiring()
	}
	type crossing struct{ a, b, from, to, edge, wire int }
	var through []crossing
	for e, l := range m.links {
		a, ia := m.end(boxOf, l.from)
		b, ib := m.end(boxOf, l.to)
		switch {
		case a < 0 || b < 0:
		case a == b && ia >= 0 && ib >= 0 && ia != ib:
			inner[a].add(ia, ib, true, false, e)
		case a != b:
			w := outer.add(a, b, ib < 0, false, e)
			if ia >= 0 || ib >= 0 {
				through = append(through, crossing{a, b, ia, ib, e, w})
			}
		}
	}
	back := against(len(boxes), outer.wires)
	for _, c := range through {
		// A wire that goes back leaves a frame where others come in.
		in, out := gateIn, gateOut
		if back[c.wire] {
			in, out = out, in
		}
		if c.from >= 0 {
			inner[c.a].add(c.from, out, false, back[c.wire], c.edge)
		}
		if c.to >= 0 {
			inner[c.b].add(in, c.to, true, back[c.wire], c.edge)
		}
	}

	for i := range outer.wires {
		outer.wires[i].back = back[i]
	}
	s.settle(boxes, boxOf, outer, inner)
}

// end returns the box that an end of an edge is in, and the item in it if that's a frame.
func (m *Model) end(boxOf []int, n int) (box, inner int) {
	s := m.scene
	i := s.holding(m, n)
	if i < 0 {
		return -1, -1
	}
	if it := &s.items[i]; n < len(m.nodes) && it.in >= 0 && !s.shut[it.in] {
		return boxOf[i], i
	}
	return boxOf[i], -1
}

// settle places the boxes, and what's in the frames among them.
func (s *scene) settle(boxes []*item, boxOf []int, outer *wiring, inner map[int]*wiring) {
	sp, _, _ := s.flow.spaces(s.look)
	vs := make([]vertex, len(boxes))
	blocks := map[int]block{}
	for i, it := range boxes {
		if it.open(s) {
			b := s.block(i, boxOf, inner[i])
			blocks[i], vs[i] = b, b.vertex
			continue
		}
		vs[i] = s.vertex(it)
	}
	if len(vs) == 0 {
		return
	}
	l := arrange(sp, vs, outer.wires)
	s.size = s.point(l.size)
	for i, it := range boxes {
		v := &l.vs[i]
		it.rect = s.box(v)
		if b, ok := blocks[i]; ok {
			for _, k := range b.items {
				s.items[k].rect = s.items[k].rect.Add(it.rect.Min)
			}
			for k := b.first; k < b.last; k++ {
				s.lines[k].move(it.rect.Min)
			}
		}
	}
	s.draw(l, outer, image.Point{})
}

// The ends of wires that go through a frame.
const (
	gateIn  = -1
	gateOut = -2
)

// wiring is the wires of a layout, by the items or boxes they join.
type wiring struct {
	wires []wire
	edges [][]int
	known map[pair]int
}

type pair struct {
	a, b int
	back bool
}

func newWiring() *wiring { return &wiring{known: map[pair]int{}} }

// add adds an edge to the wire from a to b.
func (w *wiring) add(a, b int, head, back bool, edge int) int {
	k := pair{a, b, back}
	i, ok := w.known[k]
	if !ok {
		i = len(w.wires)
		w.known[k] = i
		w.wires = append(w.wires, wire{from: a, to: b, back: back})
		w.edges = append(w.edges, nil)
	}
	w.wires[i].head = w.wires[i].head || head
	w.edges[i] = append(w.edges[i], edge)
	return i
}

// block is an open group, laid out.
type block struct {
	vertex

	items       []int
	first, last int // its lines
}

// block lays out what's in a frame.
func (s *scene) block(box int, boxOf []int, in *wiring) block {
	sp, along, across := s.flow.spaces(s.look)
	b := block{first: len(s.lines)}
	number := map[int]int{}
	var vs []vertex
	for i, of := range boxOf {
		if of == box {
			number[i] = len(vs)
			vs = append(vs, s.vertex(&s.items[i]))
			b.items = append(b.items, i)
		}
	}
	for i := range in.wires {
		for _, end := range []*int{&in.wires[i].from, &in.wires[i].to} {
			if _, ok := number[*end]; !ok { // only a gate has none yet
				number[*end] = len(vs)
				g := vertex{across: 1, gate: entry}
				if *end == gateOut {
					g.gate = exit
				}
				vs = append(vs, g)
			}
			*end = number[*end]
		}
	}
	// Those that go through the frame are marked already.
	var inside []wire
	var which []int
	for i := range in.wires {
		if w := &in.wires[i]; vs[w.from].gate == noGate && vs[w.to].gate == noGate {
			inside = append(inside, *w)
			which = append(which, i)
		}
	}
	for i, back := range against(len(vs), inside) {
		in.wires[which[i]].back = back
	}
	l := arrange(sp, vs, in.wires)

	// The gates are in the line of the frame.
	off := spot{frame + along, frame + across}
	if _, ok := number[gateIn]; ok {
		off.along = 0
	}
	b.along, b.across = off.along+l.size.along, 2*off.across+l.size.across
	if _, ok := number[gateOut]; !ok {
		b.along += frame + along
	}
	b.in = b.across / 2
	if s.flow != Down {
		b.in = min(frame+1, b.across-2)
	}
	b.out = b.in
	for i := range l.vs {
		v := &l.vs[i]
		v.at.along += off.along
		v.at.across += off.across
		switch v.gate {
		case entry:
			b.in = v.at.across
		case exit:
			b.out = v.at.across
		case noGate:
			if i < len(b.items) {
				s.items[b.items[i]].rect = s.box(v)
			}
		}
	}
	s.draw(l, in, s.point(off))
	b.last = len(s.lines)
	return b
}

func (s *scene) point(p spot) image.Point {
	if s.flow == Down {
		return image.Pt(p.across, p.along)
	}
	return image.Pt(p.along, p.across)
}

// box returns the cells of a vertex.
func (s *scene) box(v *vertex) image.Rectangle {
	at := s.point(v.at)
	return image.Rectangle{Min: at, Max: at.Add(s.point(spot{v.along, v.across}))}
}

// draw adds the lines of a layout that's at a place.
func (s *scene) draw(l *layered, of *wiring, at image.Point) {
	arrows := [2]string{"▸", "◂"}
	if s.flow == Down {
		arrows = [2]string{"▾", "▴"}
	}
	for i := range l.wires {
		w := &l.wires[i]
		if len(w.hops) == 0 {
			continue
		}
		ln := line{edges: of.edges[i]}
		for _, h := range w.hops {
			for _, g := range l.hops[h].legs {
				a, b := s.point(g.from), s.point(g.to)
				ln.legs = append(ln.legs, leg{spot{a.X, a.Y}, spot{b.X, b.Y}, s.nets + g.net})
			}
		}
		if w.head {
			end, arrow := ln.legs[len(ln.legs)-1].to, arrows[0]
			if w.back {
				end, arrow = ln.legs[0].from, arrows[1]
			}
			ln.tip, ln.arrow = image.Pt(end.along, end.across), arrow
		}
		ln.move(at)
		s.lines = append(s.lines, ln)
	}
	s.nets += l.nets
}

func (l *line) move(by image.Point) {
	for i := range l.legs {
		for _, p := range []*spot{&l.legs[i].from, &l.legs[i].to} {
			p.along += by.X
			p.across += by.Y
		}
	}
	l.tip = l.tip.Add(by)
}
