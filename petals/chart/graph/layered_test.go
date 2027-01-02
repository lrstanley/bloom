// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"fmt"
	"image"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
)

// random returns a graph that's always the same for a seed. Some of its edges go back, and some
// nodes are in groups.
func random(seed uint64, nodes int) ([]Node, []Edge) {
	r := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // it's to be the same each time
	name := func(i int) string { return fmt.Sprintf("n%d", i) }
	groups := int(seed % 3)
	out := make([]Node, nodes)
	for i := range out {
		out[i] = Node{Text: name(i), Status: Status(r.IntN(7))} //nolint:gosec // it's small
		if r.IntN(3) == 0 {
			out[i].Detail = "some detail"
		}
		if g := r.IntN(4); g < groups {
			out[i].Group = fmt.Sprintf("group %d", g)
		}
	}
	var edges []Edge
	for i := 1; i < nodes; i++ {
		for range 1 + r.IntN(2) {
			edges = append(edges, Edge{name(r.IntN(i)), name(i)})
		}
		if r.IntN(8) == 0 {
			edges = append(edges, Edge{name(i), name(r.IntN(i))})
		}
	}
	if groups > 0 {
		edges = append(edges, Edge{"group 0", name(nodes - 1)}, Edge{name(0), "group 0"})
	}
	return out, edges
}

// cells returns the cells of a leg.
func (g *leg) cells() []image.Point {
	a, b := image.Pt(g.from.along, g.from.across), image.Pt(g.to.along, g.to.across)
	r := image.Rectangle{Min: a, Max: b}.Canon()
	var out []image.Point
	for y := r.Min.Y; y <= r.Max.Y; y++ {
		for x := r.Min.X; x <= r.Max.X; x++ {
			out = append(out, image.Pt(x, y))
		}
	}
	return out
}

// ends returns the items that a line is for, and the groups that they're in.
func (m *Model) ends(ln *line) map[int]bool {
	out := map[int]bool{}
	for _, e := range ln.edges {
		for _, n := range []int{m.links[e].from, m.links[e].to} {
			i := m.scene.holding(m, n)
			out[i] = true
			if in := m.scene.items[i].in; in >= 0 {
				out[-1-in] = true
			}
		}
	}
	return out
}

// check fails if something in the graph is over something else, or a line isn't whole.
func check(t *testing.T, m *Model) {
	t.Helper()
	s := m.arranged()
	all := image.Rectangle{Max: s.size}
	for i := range s.items {
		a := &s.items[i]
		if !a.rect.In(all) {
			t.Errorf("%s is at %v, outside of %v", a.key, a.rect, all)
		}
		for k := range i {
			if b := &s.items[k]; a.rect.Overlaps(b.rect) {
				t.Errorf("%s at %v is over %s at %v", a.key, a.rect, b.key, b.rect)
			}
		}
		for k := range s.frames {
			f := &s.frames[k]
			switch {
			case a.in == f.group:
				if !a.rect.In(f.rect.Inset(1)) {
					t.Errorf("%s at %v isn't in its group at %v", a.key, a.rect, f.rect)
				}
			case a.rect.Overlaps(f.rect):
				t.Errorf("%s at %v is in the group at %v", a.key, a.rect, f.rect)
			}
		}
	}
	type way struct {
		at     image.Point
		across bool
	}
	// Only lines to or from the same box are ever in the same place, or those of boxes that all
	// have an edge to the same ones, which share a net.
	ends := make([]map[int]bool, len(s.lines))
	for i := range s.lines {
		ends[i] = m.ends(&s.lines[i])
	}
	type of struct{ line, net int }
	lines, drawn := map[way][]of{}, map[int]bool{}
	for i := range s.lines {
		ln := &s.lines[i]
		for _, e := range ln.edges {
			drawn[e] = true
		}
		if ln.arrow != "" {
			if !ln.tip.In(all) {
				t.Errorf("an arrow is at %v, outside of %v", ln.tip, all)
			}
		}
		for k := range ln.legs {
			g := &ln.legs[k]
			if g.from.along != g.to.along && g.from.across != g.to.across {
				t.Fatalf("leg %+v isn't straight", *g)
			}
			on := g.cells()
			for _, at := range on {
				for o := range s.items {
					if at.In(s.items[o].rect) {
						t.Errorf("a line of %v goes through %s at %v", ln.edges, s.items[o].key, at)
					}
				}
				if len(on) == 1 {
					continue
				}
				w := way{at, g.from.across == g.to.across}
				for _, o := range lines[w] {
					if o.net != g.net && !slices.ContainsFunc(slices.Collect(maps.Keys(ends[i])), func(e int) bool { return ends[o.line][e] }) {
						t.Errorf("the lines of %v and %v are both at %v", ln.edges, s.lines[o.line].edges, at)
					}
				}
				lines[w] = append(lines[w], of{i, g.net})
			}
		}
	}
	for e, l := range m.links {
		if a, b := s.holding(m, l.from), s.holding(m, l.to); a != b && !drawn[e] && l.from < len(m.nodes) && l.to < len(m.nodes) {
			t.Errorf("edge %d from %s to %s isn't there", e, s.items[a].key, s.items[b].key)
		}
	}
}

func TestLayered(t *testing.T) {
	t.Parallel()
	for _, flow := range []Flow{Right, Down} {
		for _, look := range Looks() {
			for seed := range uint64(150) {
				t.Run(fmt.Sprintf("%s/%s/%d", flow, look, seed), func(t *testing.T) {
					t.Parallel()
					nodes, edges := random(seed, 3+int(seed)%24) //nolint:gosec // it's small
					m := New(nodes, edges).Flow(flow).Look(look)
					check(t, m)
					check(t, m.SetFolded("group 0", true))
				})
			}
		}
	}
}
