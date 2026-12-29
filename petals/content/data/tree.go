// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"iter"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/collection"
)

// node is a value of the documents, with its place in them. Its children are
// made when they're first asked for, so that a large document costs only what
// has been looked at.
//
// It's also the source of its children's rows (see [collection.Source]).
type node struct {
	m      *Model
	of     *Node
	parent *node // nil for a document
	index  int   // among its parent's children, or the documents
	// dup is how many of the children before it have the same key.
	dup int

	key  string  // see [node.id]
	kids []*node // made by [node.children]
	rows []row   // see [node.Len]

	// hit is set if the filter found the node, and above if it found something
	// inside it.
	hit, above bool
}

// row is a row of a node's children: one of them, or the bracket that closes
// it.
type row struct {
	of     *node
	closer bool
}

// children returns the nodes of the values in n.
func (n *node) children() []*node {
	if n.kids != nil || len(n.of.Children) == 0 {
		return n.kids
	}
	all := make([]node, len(n.of.Children))
	n.kids = make([]*node, len(all))
	for i := range all {
		all[i] = node{m: n.m, of: &n.of.Children[i], parent: n, index: i}
		n.kids[i] = &all[i]
	}
	if n.of.Kind == Object {
		markDuplicates(n.kids)
	}
	return n.kids
}

// markDuplicates sets the dup of nodes that have the key of one before them.
func markDuplicates(ns []*node) {
	if len(ns) <= 8 { // most objects, for which a map costs more
		for i, n := range ns {
			for _, o := range ns[:i] {
				if o.of.Key == n.of.Key {
					n.dup++
				}
			}
		}
		return
	}
	seen := make(map[string]int, len(ns))
	for _, n := range ns {
		n.dup = seen[n.of.Key]
		seen[n.of.Key]++
	}
}

// branch reports whether n has values in it, and so can be expanded.
func (n *node) branch() bool { return len(n.of.Children) > 0 }

// root returns the document n is in.
func (n *node) root() *node {
	for n.parent != nil {
		n = n.parent
	}
	return n
}

// path returns the nodes from n's document down to n.
func (n *node) path() []*node {
	var ns []*node
	for ; n != nil; n = n.parent {
		ns = append(ns, n)
	}
	slices.Reverse(ns)
	return ns
}

// step returns the part of a path that leads from n's parent to n, for example
// ".name", or "[0]". The first step from the document needs a dot even before a
// bracket.
func (n *node) step() string {
	dot := ""
	if n.parent.parent == nil {
		dot = "."
	}
	switch {
	case n.parent.of.Kind == Array:
		return dot + "[" + strconv.Itoa(n.index) + "]"
	case isName(n.of.Key):
		return "." + n.of.Key
	}
	return dot + "[" + quote(n.of.Key) + "]"
}

// String returns the path to n in its document, for example
// ".spec.containers[0].image". It's an expression that finds n, in the filter
// and in jq.
func (n *node) String() string {
	if n.parent == nil {
		return "."
	}
	var b strings.Builder
	for _, at := range n.path()[1:] {
		b.WriteString(at.step())
	}
	return b.String()
}

// id returns the key of n's row, which is different for each node of all the
// documents. It stays the same as long as the path to n does.
func (n *node) id() string {
	if n.key != "" {
		return n.key
	}
	switch p := n.parent; {
	case p == nil && n.index == 0:
		n.key = "."
	case p == nil:
		n.key = strconv.Itoa(n.index) + "."
	default:
		// The document's key ends in the dot that the first step starts with.
		n.key = strings.TrimSuffix(p.id(), ".") + n.step()
		if n.dup > 0 {
			n.key += "\x00" + strconv.Itoa(n.dup)
		}
	}
	return n.key
}

// isName reports whether k can go in a path as it is, after a dot. Any other
// key goes in brackets and quotes.
func isName(k string) bool {
	for i := range len(k) {
		if !isNameByte(k[i], i == 0) {
			return false
		}
	}
	return k != ""
}

// follow returns the node at the place in docs that n has in the documents it's
// from. If there's nothing there, it returns the nearest node above that place,
// or nil if there's no such document. all reports whether it's at the place
// itself.
func (n *node) follow(docs []*node) (at *node, all bool) {
	for _, step := range n.path() {
		if step.parent == nil {
			if step.index >= len(docs) {
				return nil, false
			}
			at = docs[step.index]
			continue
		}
		if at.of.Kind != step.parent.of.Kind {
			return at, false
		}
		kids := at.children()
		same := func(o *node) bool { return o.of.Key == step.of.Key && o.dup == step.dup }
		i := step.index
		if at.of.Kind == Object && (i >= len(kids) || !same(kids[i])) {
			i = slices.IndexFunc(kids, same)
		}
		if i < 0 || i >= len(kids) {
			return at, false
		}
		at = kids[i]
	}
	return at, true
}

// opened returns the branches in ns, and those inside them, that are expanded. It
// looks through the nodes that have been made so far, as only those can be.
func opened(ns []*node) iter.Seq[*node] {
	return func(yield func(*node) bool) { eachOpened(ns, yield) }
}

func eachOpened(ns []*node, yield func(*node) bool) bool {
	for _, n := range ns {
		if (n.branch() && n.open() && !yield(n)) || !eachOpened(n.kids, yield) {
			return false
		}
	}
	return true
}

// open reports whether n shows its children.
func (n *node) open() bool { return n == n.m.hidden || n.m.rows.Expanded(n.id()) }

// within reports whether n shows because the filter found it, or found a node
// it's in that's expanded. All of its children then show, if it's expanded.
func (n *node) within() bool {
	hit := n
	for !hit.hit { // look for that first, because it's cheaper than open
		if hit = hit.parent; hit == nil {
			return false
		}
	}
	for ; n != hit; n = n.parent {
		if !n.parent.open() {
			return false
		}
	}
	return true
}

// Len implements [collection.Source]. It returns how many rows the children of
// n have, not counting those inside them.
//
// The collection asks for it each time it works out the rows, so this is where
// they're chosen. An expanded child has a second row for the bracket that
// closes it. While there's a filter, no brackets show, because what's between
// them isn't all there. The children that the filter leaves out have no rows
// either, so that the collection doesn't walk through them.
func (n *node) Len() int { return n.m.choose(&n.rows, n.children(), n) }

// Item implements [collection.Source].
func (n *node) Item(i int) collection.Item { return itemOf(n.children(), n.rows, i) }

// documents is the source of the top level of rows.
type documents struct{ m *Model }

// Len implements [collection.Source].
func (d *documents) Len() int { return d.m.choose(&d.m.top, d.m.docs, nil) }

// Item implements [collection.Source].
func (d *documents) Item(i int) collection.Item { return itemOf(d.m.docs, d.m.top, i) }

// choose stores the rows of kids, the children of parent, in rows, and returns
// how many there are. If each child has one row, it leaves rows nil.
func (m *Model) choose(rows *[]row, kids []*node, parent *node) int {
	*rows = (*rows)[:0]
	filter := m.rows.Query() != ""
	if !filter {
		m.forget() // it was cleared
	}
	switch {
	case filter && (parent == nil || !parent.open() || !parent.within()):
		for _, k := range kids {
			if k.hit || k.above {
				*rows = append(*rows, row{of: k})
			}
		}
		if len(*rows) == 0 {
			return 0
		}
	case !filter && m.syntax == JSON:
		for i, k := range kids {
			closes := k.branch() && k.open()
			if closes && len(*rows) == 0 {
				for _, before := range kids[:i] {
					*rows = append(*rows, row{of: before})
				}
			}
			if closes || len(*rows) > 0 {
				*rows = append(*rows, row{of: k})
			}
			if closes {
				*rows = append(*rows, row{of: k, closer: true})
			}
		}
	}
	if len(*rows) == 0 {
		*rows = nil
		return len(kids)
	}
	return len(*rows)
}

// rowAt returns row i of kids, whose rows are rows, or one each if rows is nil.
func rowAt(kids []*node, rows []row, i int) row {
	if rows == nil {
		return row{of: kids[i]}
	}
	return rows[i]
}

func itemOf(kids []*node, rows []row, i int) collection.Item {
	r := rowAt(kids, rows, i)
	id := r.of.id()
	if r.closer {
		return collection.Item{Key: id + "\x00}", Disabled: true}
	}
	it := collection.Item{Key: id, Text: id}
	if r.of.branch() {
		it.Children, it.Branch = r.of, true
	}
	return it
}

// rowOf returns what row i of src is.
func rowOf(src collection.Source, i int) row {
	switch s := src.(type) {
	case *node:
		return rowAt(s.children(), s.rows, i)
	case *documents:
		return rowAt(s.m.docs, s.m.top, i)
	}
	return row{}
}
