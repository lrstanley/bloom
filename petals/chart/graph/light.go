// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import "slices"

// light is what goes with the selected node.
type light struct {
	of    *scene
	sel   string
	reach Reach

	items []bool
	links []bool
	dims  bool // what isn't lit is dim
}

// lit works out what goes with the selected node.
func (m *Model) lit() *light {
	l, s := &m.light, m.scene
	if l.of == s && l.sel == m.sel && l.reach == m.reach {
		return l
	}
	at, ok := s.at[m.sel]
	*l = light{
		of: s, sel: m.sel, reach: m.reach, items: make([]bool, len(s.items)), links: make([]bool, len(m.links)),
		dims: ok && m.reach != Near,
	}
	if !ok {
		return l
	}
	from := []int{s.items[at].node}
	if g := s.items[at].group; g >= 0 {
		from = m.groups[g].members
	}
	if m.reach == After || m.reach == Around {
		m.spread(from, true)
	}
	if m.reach == Before || m.reach == Around {
		m.spread(from, false)
	}
	if m.reach == Near {
		if g := s.items[at].group; g >= 0 {
			from = append(slices.Clone(from), len(m.nodes)+g)
		}
		for _, n := range from {
			for _, links := range [][]int{m.out[n], m.in[n]} {
				for _, e := range links {
					l.links[e] = true
				}
			}
		}
	}
	l.items[at] = true
	return l
}

// spread lights what comes after some nodes, or what comes before them.
func (m *Model) spread(from []int, after bool) {
	// An edge to a group is to all in it, and one from a group needs all of it. So a group has
	// two places: where edges come in, and where they go out.
	nodes, groups := len(m.nodes), len(m.groups)
	links := m.out
	if !after {
		links = m.in
	}
	seen := make([]bool, nodes+2*groups)
	queue := make([]int, 0, len(from))
	visit := func(n int) {
		if !seen[n] {
			seen[n] = true
			queue = append(queue, n)
		}
	}
	for _, n := range from {
		visit(n)
	}
	l := &m.light
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n >= nodes+groups { // into a group
			for _, i := range m.groups[n-nodes-groups].members {
				visit(i)
			}
			continue
		}
		if n < nodes {
			l.items[m.scene.holder[n]] = true
			if g, ok := m.groupOf[m.nodes[n].Group]; ok {
				visit(nodes + g)
			}
		}
		for _, e := range links[n] {
			l.links[e] = true
			to := m.links[e].to
			if !after {
				to = m.links[e].from
			}
			if to >= nodes {
				to += groups
			}
			visit(to)
		}
	}
}

// has reports whether some of the edges of a line are lit.
func (l *light) has(of *line) bool {
	return slices.ContainsFunc(of.edges, func(e int) bool { return l.links[e] })
}
