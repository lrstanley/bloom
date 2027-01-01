// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"slices"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// entry is a node of a frame that input refers to. It is a node with an ID,
// a key or mouse handler, a hover style, or a tooltip, a node that is
// selectable, or a modal layer.
type entry struct {
	id                      ID
	key                     nodeKey
	rect                    image.Rectangle // where the node was laid out
	vis                     image.Rectangle // the part of rect that is on screen
	block                   image.Rectangle // for a modal layer, the area it blocks events in
	parent                  int             // index of the nearest ancestor entry, or -1
	focusable, scope, modal bool
	muted                   bool // keys go into the node only while the focus is in it
	hoverable               bool // the node has a hover style
	selectable              bool
	cut                     bool // a truncated text node that was cut to fit
	leaving                 bool // inert, or animating out of a presence, so it takes no events
	keysOnly                bool // it is an entry only for keys, so the mouse passes through it
	list                    ListView
	isList                  bool
	vp                      ViewportView
	isVP                    bool
	// For a [ScrollNode], scrollAt is the offsets it was drawn at, and
	// scrollX is whether it scrolls sideways.
	scrollAt          image.Point
	isScroll, scrollX bool
	// scrolled is set for a node inside a scroll that can bring it into
	// sight. Such a node can take focus while it is out of sight.
	//
	// offscreen is set for a node that a scroll moved wholly out of sight.
	// It has an entry only for focus, scopes, and [Frame.Reveal], and takes
	// no input of its own.
	scrolled, offscreen bool
}

// nodeKey identifies a node from one frame to the next. It is the node's ID,
// or for a node without one, its path. The path is where the node is inside
// the nearest node with an ID around it, or in the tree when there is none.
type nodeKey struct {
	id   ID
	path uint64
}

func (b *box) key() nodeKey {
	if !b.meta.id.IsZero() {
		return nodeKey{id: b.meta.id}
	}
	return nodeKey{path: b.path}
}

func (r *renderer) addEntry(i int, vis, clip image.Rectangle, parent int) int {
	b := &r.boxes[i]
	e := entry{
		id: b.meta.id, key: b.key(), rect: b.rect, vis: vis, parent: parent,
		focusable: b.meta.focusable, scope: b.meta.scope, muted: b.meta.muted, modal: b.modal,
		hoverable: b.meta.hover != nil, selectable: b.meta.selectable,
	}
	e.keysOnly = (len(b.meta.keys) > 0 || e.muted) && e.id.IsZero() && !b.modal && len(b.meta.handlers) == 0 &&
		!e.hoverable && !e.selectable && (b.meta.tip == nil || !r.tipsOn)
	if _, ok := b.child.(ListNode); ok {
		e.list, e.isList = b.list, true
	}
	if l := r.viewportOf(i); l != nil {
		e.vp, e.isVP = l.view, true
	}
	// A node drawn straight to the frame is in sight in everything it is
	// inside. In an effect pass, a node around it other than the scroll can
	// cut it off, and then the scroll can't bring it into sight.
	e.scrolled = r.scrolls > 0 && (r.open == 0 || b.rect.Overlaps(r.scrollReach(i)))
	e.scrollAt, e.isScroll, e.scrollX = scrollOf(b)
	if b.modal {
		e.block = clip
	}
	handlers, keys := b.meta.handlers, b.meta.keys
	if b.inert {
		// A node animating out, or in an inert layer, keeps its ID and
		// place, and a modal layer still blocks events (see [Frame.hit]),
		// but it takes no input.
		e.focusable, e.hoverable, e.selectable, e.leaving = false, false, false, true
		handlers, keys = nil, nil
	}
	r.entries = append(r.entries, e)
	r.handlers = append(r.handlers, handlers)
	r.keys = append(r.keys, keys)
	if r.tipsOn && b.meta.tip != nil && !b.inert {
		r.tips = append(r.tips, tipAt{entry: len(r.entries) - 1, tip: b.meta.tip, pinned: b.meta.tipOpen})
	}
	return len(r.entries) - 1
}

// scrollOf returns the offsets box b is drawn at and whether it scrolls
// sideways, with ok set, when b is a [ScrollNode]. For any other box, ok is
// false.
func scrollOf(b *box) (at image.Point, ok, sideways bool) {
	if s, isScroll := b.child.(ScrollNode); isScroll {
		return image.Pt(s.x, s.y), true, s.horizontal
	}
	return image.Point{}, false, false
}

// hasEntry reports whether box b needs an entry in the frame. A tooltip
// needs one only while tooltips are on.
//
// Text cut to fit can also need an entry, for its full text as a tooltip. It
// is added while the text is painted, once the text is known to be cut. See
// [renderer.noteCut].
func (r *renderer) hasEntry(b *box) bool {
	return !b.meta.id.IsZero() || b.modal || b.meta.muted || len(b.meta.handlers) > 0 || len(b.meta.keys) > 0 ||
		b.meta.hover != nil || b.meta.selectable || (r.tipsOn && b.meta.tip != nil)
}

// isScrollbar reports whether box b is a [ScrollbarNode]. A scrollbar's
// entry covers only the cells it draws, so it is added while the scrollbar
// is painted.
func isScrollbar(b *box) bool {
	_, ok := b.child.(ScrollbarNode)
	return ok
}

// Frame is the geometry of a laid-out frame. It holds where each node with
// an ID went, which nodes can be focused, and what the mouse can hit, along
// with the nodes' mouse and key handlers. A Frame does not change once made,
// so it is safe to keep.
type Frame struct {
	entries  []entry
	handlers [][]on.Handler  // by entry
	keys     [][]key.Handler // by entry
	keyed    []int           // indexes of the entries with key handlers, in order
	tips     []tipAt         // tooltips of the entries that have one, in order
	cursor   *tea.Cursor
	needs    mouseNeeds
}

// mouseNeeds is which mouse events the nodes of a frame need the terminal to
// report.
type mouseNeeds uint8

const (
	needsClicks mouseNeeds = 1 << iota // clicks, the wheel, and drags
	needsMotion                        // the pointer moving with no button down, for example to open tooltips
	needsFocus                         // clicks, to focus a node, when WithFocus is used
)

// needsOf returns which mouse events the nodes of a frame need. A tooltip
// pinned open needs none, because it already shows.
func needsOf(entries []entry, handlers [][]on.Handler, tips []tipAt) mouseNeeds {
	var n mouseNeeds
	if slices.ContainsFunc(tips, func(t tipAt) bool { return !t.pinned && !t.pinOnly }) {
		n |= needsMotion
	}
	for i := range entries {
		e := &entries[i]
		if e.offscreen {
			continue // no part of it is on screen to point at
		}
		switch {
		case e.hoverable || has(handlers[i], hovers):
			n |= needsMotion
		case len(handlers[i]) > 0 || e.selectable:
			n |= needsClicks
		}
		if e.focusable {
			n |= needsFocus
		}
	}
	return n
}

// mouseMode returns the mode that reports the fewest mouse events the frame
// needs. clickFocus says whether clicks move the focus.
func (f *Frame) mouseMode(clickFocus bool) tea.MouseMode {
	switch {
	case f.needs&needsMotion != 0:
		return tea.MouseModeAllMotion
	case f.needs&needsClicks != 0, clickFocus && f.needs&needsFocus != 0:
		return tea.MouseModeCellMotion
	}
	return tea.MouseModeNone
}

// Rect returns where the node with ID id was laid out, and whether it is in
// the frame. The rectangle may be partly off screen. It may be wholly
// scrolled out of sight for a node that can be focused, a scope, or a
// [Scroll].
//
// While a layout animation runs in a [Root], it is the rectangle drawn in
// this frame. A node moving with effects, for example with
// [SlotNode.MoveWith], is the exception: it is laid out at its new place
// from the start.
//
// For the part of the node that is on screen, use [Frame.Visible].
func (f *Frame) Rect(id ID) (image.Rectangle, bool) {
	if i := f.index(id); i >= 0 {
		return f.entries[i].rect, true
	}
	return image.Rectangle{}, false
}

// Visible returns the part of the node with ID id that is on screen, in the
// same coordinates as [Frame.Rect], and whether any of it is. What the nodes
// around it cut off is left out, such as the rows of it that a [Scroll] has
// moved out of sight. A layer drawn over the node makes no difference.
func (f *Frame) Visible(id ID) (image.Rectangle, bool) {
	if i := f.index(id); i >= 0 && !f.entries[i].vis.Empty() {
		return f.entries[i].vis, true
	}
	return image.Rectangle{}, false
}

// Truncated reports whether the [TextNode.Truncate] node with ID id was cut
// to fit, so that it shows "…" in place of the rest of its text. It is false
// for a node that fits, that is not in the frame, or that is not truncated.
// A frame from [Solve] reports whether the node would be cut when drawn.
func (f *Frame) Truncated(id ID) bool {
	i := f.index(id)
	return i >= 0 && f.entries[i].cut
}

// List returns which items the [List] with ID id showed, and whether the
// list is in the frame. Use it in Update to page by [ListView.Visible]
// items, less the [ListView.Covered] ones, and to scroll from
// [ListView.First], which is where the list actually was.
func (f *Frame) List(id ID) (ListView, bool) {
	if i := f.index(id); i >= 0 && f.entries[i].isList {
		return f.entries[i].list, true
	}
	return ListView{}, false
}

// Reveal returns the offsets that make the [Scroll] with ID scroll show the
// whole node with ID id. Pass Y as the scroll's offset, and X to
// [ScrollNode.X]. The node moves as little as possible from where the frame
// drew it. Reveal reports false unless both nodes are in the frame, with id
// inside scroll.
//
// A node taller or wider than the scroll is shown from its top or left edge.
// X stays zero for a scroll that doesn't scroll sideways.
//
// The node may be out of sight if it can be focused, because the focus can
// move to such nodes too. To keep the focused node in sight, call Reveal at
// the end of Update when the focus has moved (see [Focus]):
//
//	if !m.focus.Holds(m.seen) {
//		if at, ok := m.ui.Frame().Reveal(paneForm, m.focus.Current()); ok {
//			m.formY = at.Y
//		}
//		m.seen = m.focus.Session()
//	}
func (f *Frame) Reveal(scroll, id ID) (image.Point, bool) {
	s := f.index(scroll)
	if s < 0 || !f.entries[s].isScroll {
		return image.Point{}, false
	}
	i := f.index(id)
	if i < 0 {
		return image.Point{}, false
	}
	rect, in := f.entries[i].rect, f.entries[i].parent
	for in >= 0 && in != s {
		in = f.entries[in].parent
	}
	if in != s {
		return image.Point{}, false
	}
	// view is the part of the scroll that is on screen, because another
	// scroll around it may cut it. If that other scroll moved it wholly out
	// of sight, view is all of it. The other scroll can then reveal it in
	// turn.
	e := &f.entries[s]
	at, view := e.scrollAt, e.vis
	if view.Empty() {
		view = e.rect
	}
	at.Y = max(at.Y+revealBy(view.Min.Y, view.Max.Y, rect.Min.Y, rect.Max.Y), 0)
	if e.scrollX {
		at.X = max(at.X+revealBy(view.Min.X, view.Max.X, rect.Min.X, rect.Max.X), 0)
	}
	return at, true
}

// revealBy returns how far to scroll along an axis, for a view from lo to hi
// to show the whole span from a to b. If the span is longer than the view,
// it is shown from a.
func revealBy(lo, hi, a, b int) int {
	switch {
	case a < lo:
		return a - lo
	case b > hi:
		return min(b-hi, a-lo)
	}
	return 0
}

// Viewport returns where the [Viewport] with ID id was scrolled to, and
// whether the viewport is in the frame. Use it in Update to scroll from
// where the viewport actually was, with the methods of [ViewportView].
func (f *Frame) Viewport(id ID) (ViewportView, bool) {
	if i := f.index(id); i >= 0 && f.entries[i].isVP {
		return f.entries[i].vp, true
	}
	return ViewportView{}, false
}

// Hit returns the IDs of the nodes that mouse events at x, y on screen
// reach, outermost first. The last ID is that of the topmost node hit. Use
// Hit to handle a [tea.MouseMsg] in Update instead of with handlers.
//
// Hit returns nil when nothing with an ID is at x, y. It also returns nil
// when the point is outside a modal layer that blocks events there.
func (f *Frame) Hit(x, y int) []ID {
	if f == nil {
		return nil
	}
	chain, _ := f.under(image.Pt(x, y), nil)
	var path []ID
	for _, i := range slices.Backward(chain) {
		if id := f.entries[i].id; !id.IsZero() {
			path = append(path, id)
		}
	}
	return path
}

// hit returns the topmost entry drawn at point p, or -1. modal is the entry
// of the modal layer that takes p (see [Frame.modalAt]), or -1.
//
// When a modal layer blocks p but p is outside the layer, outside is set and
// the entry is the layer's. Entries that are animating out are skipped,
// except for modal.
func (f *Frame) hit(p image.Point, modal int) (entry int, outside bool) {
	for i := len(f.entries) - 1; i >= 0; i-- {
		e := &f.entries[i]
		if e.leaving {
			if i == modal {
				return i, true
			}
			continue
		}
		if e.keysOnly {
			continue
		}
		if p.In(e.vis) {
			return i, false
		}
		if e.modal && p.In(e.block) {
			return i, true
		}
	}
	return -1, false
}

// modalAt returns the entry of the topmost modal layer that takes p, or -1.
// A layer animating out takes p only when no other modal layer does. It
// keeps events from what is beneath it until it is gone, but a click right
// after closing the top dialog of a stack reaches the next dialog.
func (f *Frame) modalAt(p image.Point) int {
	leaving := -1
	for i := len(f.entries) - 1; i >= 0; i-- {
		if e := &f.entries[i]; e.modal && p.In(e.block) {
			if !e.leaving {
				return i
			}
			if leaving < 0 {
				leaving = i
			}
		}
	}
	return leaving
}

// under appends to chain the entries that events at p reach, innermost
// first. These are the entry hit and the entries around it, up to the modal
// layer that takes p. floor is the index of that layer, or 0 when there is
// none. No entry before floor takes events at p.
func (f *Frame) under(p image.Point, chain []int) (_ []int, floor int) {
	modal := f.modalAt(p)
	floor = max(modal, 0)
	i, outside := f.hit(p, modal)
	if outside {
		return chain, floor
	}
	for ; i >= floor; i = f.entries[i].parent {
		chain = append(chain, i)
	}
	return chain, floor
}

// underIn appends to chain the entry at p that is entry in or inside it, and
// the entries around that one, innermost first. What is drawn over entry in
// without being inside it is passed by. Like [Frame.under], it stops at the
// modal layer that takes p, and finds nothing beneath one.
func (f *Frame) underIn(in int, p image.Point, chain []int) []int {
	floor := max(f.modalAt(p), 0)
	if in < floor {
		return chain
	}
	// An entry comes before those inside it.
	for i := len(f.entries) - 1; i >= in; i-- {
		if e := &f.entries[i]; e.leaving || e.keysOnly || !p.In(e.vis) || !f.within(i, in) {
			continue
		}
		for ; i >= floor; i = f.entries[i].parent {
			chain = append(chain, i)
		}
		break
	}
	return chain
}

// checkIDs panics when two nodes of a frame with entries have the same ID.
// IDs must be unique in a frame, because two nodes with the same ID can't be
// told apart, and neither can the nodes inside them. Nodes animating out of
// a presence are skipped, because an entering node may have the same ID.
//
// It is only called in test binaries, where the panic fails the test that
// drew the frame.
func checkIDs(entries []entry) {
	var seen map[ID]bool
	for i := range entries {
		e := &entries[i]
		if e.id.IsZero() || e.leaving {
			continue
		}
		if seen == nil {
			seen = make(map[ID]bool)
		}
		if seen[e.id] {
			panic("bloom: two nodes in the frame have the ID " + debugID(e.id) + "; IDs must be unique in a frame: make them with NewID, and the IDs of their parts with ID.Sub")
		}
		seen[e.id] = true
	}
}

// find returns the entry of the node with key k, or -1.
func (f *Frame) find(k nodeKey) int { return findKey(f.entries, k) }

// findKey returns the entry of the node with key k, or -1. A node that a
// scroll moved wholly out of sight is not found, because it takes no input.
// A hover, a drag, or a tooltip follows its node by key, so it treats such a
// node as having left the frame.
func findKey(entries []entry, k nodeKey) int {
	for i := range entries {
		if entries[i].key == k && !entries[i].offscreen {
			return i
		}
	}
	return -1
}

// inScope reports whether entry i is inside the scope with ID scope. It is
// always false for the empty ID, which is the ID of a modal layer without
// one.
func (f *Frame) inScope(i int, scope ID) bool {
	if scope.IsZero() {
		return false
	}
	for ; i >= 0; i = f.entries[i].parent {
		if e := &f.entries[i]; e.scope && e.id == scope {
			return true
		}
	}
	return false
}

// nearestID returns the ID of entry i, or of its nearest ancestor with an
// ID. It is empty when there is none.
func (f *Frame) nearestID(i int) ID {
	for ; i >= 0; i = f.entries[i].parent {
		if id := f.entries[i].id; !id.IsZero() {
			return id
		}
	}
	return ""
}

// index returns the entry with ID id, or -1.
func (f *Frame) index(id ID) int {
	if f != nil && !id.IsZero() {
		for i := range f.entries {
			if f.entries[i].id == id {
				return i
			}
		}
	}
	return -1
}
