// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"image"
	"slices"
	"time"
)

// scatter places the items of a graph that's [Free]. Those that were there before start from
// where they were.
func (m *Model) scatter(was *scene) {
	s, f := m.scene, &m.sim
	old := make(map[string]body)
	// If it's only drawn in another way, they're where they would be had it always been.
	if was != nil && was.flow == Free && (was.looks == s.looks || m.moved || f.left() > 0) {
		for i := range was.items {
			old[was.items[i].key] = f.bodies[i]
		}
	}
	springs := m.springs()
	same := len(old) > 0 && len(was.items) == len(s.items) && slices.Equal(springs, f.springs)
	bodies := make([]body, len(s.items))
	fresh := make([]bool, len(s.items))
	for i := range s.items {
		it := &s.items[i]
		b, ok := old[it.key]
		if same = same && ok && was.items[i].key == it.key; !ok {
			fresh[i] = true
			b.x, b.y = scattered(i)
		}
		b.w, b.h = float64(it.rect.Dx()), 2*float64(it.rect.Dy())
		bodies[i] = b
	}
	f.bodies = bodies
	if same { // only what they show changed, so they go on
		m.follow()
		return
	}
	m.heat = 1
	if len(old) > 0 {
		m.heat = 0.5
		beside(bodies, fresh, springs)
	}
	for i := range bodies {
		bodies[i].vx, bodies[i].vy = 0, 0
	}
	m.start = slices.Clone(bodies)
	f.held, f.heat = -1, m.heat
	f.join(springs)
	f.settle()
	m.follow()
	m.home = s.bounds()
}

// beside moves the fresh bodies to a neighbor that isn't.
func beside(bodies []body, fresh []bool, springs [][2]int) {
	for _, s := range springs {
		for _, e := range [][2]int{s, {s[1], s[0]}} {
			if a, b := e[0], e[1]; fresh[a] && !fresh[b] {
				x, y := scattered(a)
				bodies[a].x, bodies[a].y = bodies[b].x+x/4, bodies[b].y+y/4
				fresh[a] = false
			}
		}
	}
}

// springs returns the items that are joined, and makes the lines between them.
func (m *Model) springs() [][2]int {
	s := m.scene
	known := map[[2]int]int{}
	var out [][2]int
	for e, l := range m.links {
		a, b := s.holding(m, l.from), s.holding(m, l.to)
		if a < 0 || b < 0 || a == b {
			continue
		}
		k := [2]int{a, b}
		i, ok := known[k]
		if !ok {
			i = len(s.lines)
			known[k] = i
			s.lines = append(s.lines, line{a: a, b: b})
			if _, twice := known[[2]int{b, a}]; !twice {
				out = append(out, k)
			}
		}
		s.lines[i].edges = append(s.lines[i].edges, e)
	}
	return out
}

// holding returns the item that an end of a link is in. For a group that isn't folded, it's the
// first one in it.
func (s *scene) holding(m *Model, n int) int {
	if g := n - len(m.nodes); g >= 0 {
		if len(m.groups[g].members) == 0 {
			return -1
		}
		n = m.groups[g].members[0]
	}
	return s.holder[n]
}

// follow moves the items to where the bodies are.
func (m *Model) follow() {
	for i := range m.sim.bodies {
		it := &m.scene.items[i]
		it.rect = m.sim.bodies[i].rect(it.rect.Size())
	}
}

// bounds returns what all items are in.
func (s *scene) bounds() (r image.Rectangle) {
	for i := range s.items {
		r = r.Union(s.items[i].rect)
	}
	return r
}

// carry moves the node that's dragged to a place, and its neighbors with it. It returns for how
// long that goes on.
func (m *Model) carry(x, y float64, now time.Time) time.Duration {
	f := &m.sim
	f.hx, f.hy = x, y
	b := &f.bodies[f.held]
	b.x, b.y = x, y
	if !m.styles.Get().Settle {
		return 0 // the others do once it's let go of
	}
	f.warm(0.35, now)
	return f.left()
}

// drop lets go of it. It stays there, and the others come to rest around it.
func (m *Model) drop(now time.Time) time.Duration {
	f := &m.sim
	if !m.styles.Get().Settle {
		f.heat = 0.35
		f.settle()
		return 0
	}
	f.warm(0.1, now)
	return f.left()
}
