// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"image"
	"math"
)

// ListEnd is the offset of a [List] scrolled to its end, with its last item at
// the bottom. A list with this offset stays at the end as items are added. To have
// it stay there while it's scrolled there, as tail -f does, set this offset once
// what scrolls the list gets to the end:
//
//	on.Scroll(func(_, dy int) tea.Cmd {
//		v, _ := m.ui.Frame().List(paneItems)
//		m.offset = max(v.First+dy*3, 0)
//		if m.offset+v.Visible >= v.Count {
//			m.offset = bloom.ListEnd
//		}
//		return nil
//	})
//
// [ListView.AtEnd] reports whether a list is at its end.
const ListEnd = math.MaxInt

// ListNode shows as many items of a list as fit in the space it is given. It
// lays out and draws only those items, however many there are. Build one
// with [List].
type ListNode struct {
	meta

	count    int
	item     func(i int) Child
	itemText func(i int) string
	offset   int
	keep     int // -1 for none
	gap      int
	above    func(i int) int   // which item each item is under; nil when none stick
	stuck    func(i int) Child // draws an item that sticks; nil for item
}

// List returns a list of count items, shown top to bottom. item returns the
// node for item i. It is called only for items that may be shown, so a list
// of a million rows costs no more to draw than the rows on screen.
//
// Each item is as wide as the list and as tall as it wants. The list shows
// items from the first one, set with [ListNode.Offset], and cuts off the
// last one if it does not fit. It never leaves space below its last item
// while there are items before the first that would fill it.
//
// [Frame.List] reports which items a frame showed. To make a scrollbar for
// the list, in items, pass the list's ID to [ScrollbarOf]. In space of
// unbounded height, for example inside a [Scroll], every item from the first
// is laid out.
//
// item is also called outside of a frame, in Update, to read the text of a
// selection in the list (see [ListNode.Selectable]). [Root.Selection],
// [Root.CopySelection], and the Root when it sends a [SelectionMsg] all need
// that text. They build the selected items that the last frame did not
// build, at the width the list was laid out at.
//
// Until the next frame, item must therefore return the items of the list as
// it was drawn, for any index below count. That applies even after the
// program has changed what the list holds. If item panics then, for example
// with an index out of range, the panic is raised again with a message
// explaining this.
func List(count int, item func(i int) Child) ListNode {
	return ListNode{count: max(count, 0), item: item, keep: -1}
}

// Offset sets the first item shown. An offset past the last item shows the last
// items, and [ListEnd] stays there as more are added.
func (n ListNode) Offset(i int) ListNode { n.offset = i; return n }

// Keep scrolls the list so that item i is shown whole, moving it as little
// as possible from its offset. Use it, for example, for the item under a
// cursor. An item taller than the list is shown from its top.
//
// While Keep is given, the list cannot be scrolled away from item i. To let
// the wheel do that, move i along with the offset, or stop calling Keep.
func (n ListNode) Keep(i int) ListNode { n.keep = i; return n }

// Gap sets how many empty cells go between items.
func (n ListNode) Gap(cells int) ListNode { n.gap = max(cells, 0); return n }

// Sticky keeps the headings of the first item in sight at the top of the
// list, over the items scrolled beneath them. above returns the item that item
// i is under, such as the heading of its group, or -1 for none. It must come
// before i. It can be under another item itself, and then both stay, one below
// the other. The first item after everything under a heading pushes it off the
// top.
//
// item returns the node for a heading that is kept at the top. If it is nil,
// the heading is drawn as it is in its usual place. Either way it is the same
// node to the mouse, so a click on it does the same.
//
// The items beneath the headings are cut off there, and take no input.
// [ListNode.Keep] keeps its item clear of them. Headings that would take more
// than half of the list are left out, the innermost first.
//
// above is called only for items near the top of the list, and for those they
// are under. It should find its answer without going through the items between,
// for example with a binary search of the headings.
//
// The headings kept at the top are not part of the text of a selection. In
// their usual place, they are.
func (n ListNode) Sticky(above func(i int) int, item func(i int) Child) ListNode {
	n.above, n.stuck = above, item
	return n
}

// ItemText sets a function that returns the text of item i for a selection.
// The list uses it for an item that is selected whole and that the list did
// not build, for example because it is scrolled out of sight. Without
// ItemText, the list builds the item to read its text.
//
// text must return what selecting all of the item would give. That is the
// text of the item's nodes, joined as a selection joins them: one line for
// each row, and a space between nodes side by side. The items that a
// selection starts and ends in are always built, because the selection
// starts and ends at a place within their layout.
//
// Like item, text is called outside of a frame (see [List]). It is called
// for each such item every time the selected text is read.
func (n ListNode) ItemText(text func(i int) string) ListNode { n.itemText = text; return n }

// ListView is the part of a [List] that a frame showed. [Frame.List] returns
// it.
type ListView struct {
	// First is the first item shown. This is where the list was scrolled to
	// after its offset was clamped and [ListNode.Keep] was applied. Use it
	// as the offset to scroll from.
	First int
	// Visible is how many items from First were shown whole. A last item
	// that was cut off is not counted. Visible is 1 when even the first item
	// is too tall to be shown whole. A page is Visible items long, less the
	// Covered ones.
	Visible int
	// Count is how many items the list has.
	Count int
	// Covered is how many items from First are beneath the headings that
	// [ListNode.Sticky] keeps at the top, wholly or in part. Visible counts
	// them too, so First+Covered is the first item in full view.
	Covered int
}

// AtEnd reports whether the list was scrolled to its end, with its last item in
// sight. A list that is too short to scroll is at its end. A list whose last
// item is nil never is, because nothing shows it.
func (v ListView) AtEnd() bool { return v.First+v.Visible >= v.Count }

// listRec is an item of a list being expanded. box is the item's box, or -1
// for a nil item, and h is its height.
type listRec struct{ box, h int }

// listWindow holds the items of a list that are built while the list, n, box
// i, is expanded at a width of w cells.
//
// Items are built outward from the anchor without skipping any, so each is
// stored by its distance from the anchor. The anchor and the items after it
// are in the engine's listUp arena, from index up. The items before it are
// in the listDown arena, from index down, nearest first. Lists inside the
// items use the arenas past these while they are measured, and remove what
// they added.
type listWindow struct {
	i                   int
	n                   ListNode
	w, anchor, up, down int
	// stuck and heads are where the window's items start in the engine's
	// listStuck and listHeads arenas. listStuck has the boxes of the headings
	// to keep at the top, from the outermost in. listHeads has each heading
	// built so far. They are built apart from the other items, which are only
	// those near the anchor.
	stuck, heads int
}

// listAt is where a list's children go. The first stuck of them are headings
// kept at the top, which cover the first cover rows. The next starts at row
// top.
type listAt struct{ stuck, cover, top int }

// listHead is a heading built to be kept at the top of a list.
type listHead struct {
	listRec

	item int
}

// listItem returns item j of the list of win. It builds and measures the
// item the first time it is asked for.
func (e *engine) listItem(win *listWindow, j int) listRec {
	arena, at := &e.listUp, win.up+j-win.anchor
	if j < win.anchor {
		arena, at = &e.listDown, win.down+win.anchor-1-j
	}
	if at < len(*arena) {
		return (*arena)[at]
	}
	r := e.buildItem(win, j, win.n.item)
	*arena = append(*arena, r)
	return r
}

// buildItem builds and measures the node that item returns for item j of the
// list of win.
func (e *engine) buildItem(win *listWindow, j int, item func(i int) Child) listRec {
	r := listRec{box: -1}
	var c Child
	if e.apart {
		c = itemApart(win.n.count, j, item)
	} else {
		c = item(j)
	}
	if c != nil && !absent(c) {
		// The item's index is its slot, so that as the list scrolls, the
		// item is identified by its index and not by where it is on screen.
		r.box = e.build(c, win.i, j)
		r.h = e.measure(r.box, Size{W: win.w, H: unbounded}).H
	}
	return r
}

// itemApart calls fn for item j outside of a frame, to read the text of a
// selection. fn is the item function of a list as it was last drawn, with
// count items, or the function given to [ListNode.ItemText].
//
// The program may have changed what the list holds since then, so fn may
// panic, for example with an index out of range. itemApart then panics with
// an [itemError], which explains the cause.
func itemApart[T any](count, j int, fn func(i int) T) T {
	defer func() {
		if v := recover(); v != nil {
			panic(itemError{item: j, count: count, value: v})
		}
	}()
	return fn(j)
}

// itemError is the panic of a list's item function that was called outside
// of a frame. It holds the item asked for, the list's count of items, and
// the value the function panicked with.
type itemError struct {
	item, count int
	value       any
}

func (p itemError) Error() string {
	return fmt.Sprintf("bloom: a List's item function panicked for item %d, called outside of a frame to read the "+
		"selected text: %v. The list was last drawn with %d items, and until the next frame its functions are "+
		"called for any of those: read the selection before changing what the list holds, or return nil for an "+
		"index it no longer has", p.item, p.value, p.count)
}

// Unwrap returns the value the function panicked with if it is an error, or
// nil.
func (p itemError) Unwrap() error {
	err, _ := p.value.(error)
	return err
}

// listSpan returns how many rows item j of the list of win takes: its height
// and the gap after it, or 0 for a nil item. A run of items fits in h rows
// when their spans add up to at most h plus one gap, because the last item
// needs no gap after it.
func (e *engine) listSpan(win *listWindow, j int) int {
	if r := e.listItem(win, j); r.box >= 0 {
		return r.h + win.n.gap
	}
	return 0
}

// listFirst returns the first item that the list of win shows in h rows.
// This is the list's offset, clamped. It is moved as little as needed to
// show the kept item whole, and moved back to fill any space below the last
// item.
func (e *engine) listFirst(win *listWindow, h int) int {
	n, room := win.n, h+win.n.gap
	first := min(max(n.offset, 0), n.count-1)
	if k := win.anchor; k < first {
		first = k
	} else if k > first {
		// Find the lowest first item from which item k is still wholly in
		// sight, but no lower than where the list was.
		j, used := k, e.listSpan(win, k)
		for j > first {
			s := e.listSpan(win, j-1)
			if used+s > room {
				break
			}
			used += s
			j--
		}
		first = j
	}

	used := 0
	for j := first; j < n.count && used < room; j++ {
		used += e.listSpan(win, j)
	}
	for first > 0 && used < room {
		s := e.listSpan(win, first-1)
		if used+s > room {
			break
		}
		used += s
		first--
	}
	return first
}

// over returns the item that item j is under, or -1.
func (win *listWindow) over(j int) int {
	if p := win.n.above(j); p < j {
		return max(p, -1)
	}
	return -1
}

// headIn returns the outermost of the items that item j is under, of those
// that are themselves under item in. With an in of -1, it is the outermost of
// them all. It returns -1 if there is none.
func (win *listWindow) headIn(j, in int) int {
	head := -1
	for p := win.over(j); p != in; p = win.over(p) {
		if p < 0 {
			return -1 // j isn't under in
		}
		head = p
	}
	return head
}

// under reports whether item j is under item p, at any depth.
func (win *listWindow) under(j, p int) bool {
	for j > p {
		j = win.over(j)
	}
	return j == p
}

// listHead returns heading j of the list of win. It builds and measures the
// heading the first time it is asked for.
func (e *engine) listHead(win *listWindow, j int) listRec {
	for _, h := range e.listHeads[win.heads:] {
		if h.item == j {
			return h.listRec
		}
	}
	item := win.n.stuck
	if item == nil {
		item = win.n.item
	}
	r := e.buildItem(win, j, item)
	e.listHeads = append(e.listHeads, listHead{listRec: r, item: j})
	return r
}

// stick works out which headings the list of win keeps at the top of its h
// rows, when item first starts at row top. It stores them in listStuck, and
// returns how many rows they cover, with the gap after each. Each fills the
// rows after the one before it, but for the last, which may be pushed up by
// what comes after its group.
func (e *engine) stick(win *listWindow, first, top, h int) int {
	n := &win.n
	e.listStuck = e.listStuck[:win.stuck]
	if n.above == nil {
		return 0
	}
	// Item j starts at row y, and in is the last heading added.
	j, y, in, cover := first, top, -1, 0
	for {
		// Go to the first item that shows below the headings so far. The next
		// heading is one that it's under.
		for ; j < n.count; j++ {
			if r := e.listItem(win, j); r.box >= 0 && y+r.h > cover {
				break
			}
			y += e.listSpan(win, j)
		}
		if j >= n.count {
			return cover
		}
		p := win.headIn(j, in)
		if p < 0 {
			return cover
		}
		head := e.listHead(win, p)
		end := cover + head.h + n.gap
		if head.h == 0 || 2*end > h+n.gap {
			return cover
		}
		for k, at := j, y; k < n.count && at < end; k++ {
			if e.listItem(win, k).box >= 0 && !win.under(k, p) {
				end = at
				break
			}
			at += e.listSpan(win, k)
		}
		e.listStuck = append(e.listStuck, head.box)
		in, cover = p, end
	}
}

// listTop returns the row that item first starts at when the list of win is
// scrolled to it. That is 0, beneath the headings at the top of its h rows,
// because scrolling one item less shows what they cover. After an item too
// tall for that, first starts below the headings instead.
func (e *engine) listTop(win *listWindow, first, h int) int {
	cover, before := e.stick(win, first, 0, h), 0
	if cover == 0 {
		return 0
	}
	for j := first - 1; j >= 0 && before == 0; j-- {
		before = e.listSpan(win, j)
	}
	if before+cover <= h+win.n.gap {
		return 0
	}
	return e.stick(win, first, h, h) // from so far down, nothing pushes the headings up
}

// toEnd returns where to scroll the list of win to from item first, which may
// have been moved back to fill its h rows. If first starts below the headings at the
// top, the last items may no longer fit. It then scrolls down again until
// they do, but no further than the list's offset. It returns the item to
// start from and the row that starts at.
func (e *engine) toEnd(win *listWindow, first, h int) (from, top int) {
	from, top = first, e.listTop(win, first, h)
	if from == win.anchor {
		return from, top // it wasn't moved, and there may be many items after it
	}
	rest := 0 // the rows from the start of item from to the end
	for j := from; j < win.n.count; j++ {
		rest += e.listSpan(win, j)
	}
	for from < win.anchor && top+rest > h+win.n.gap {
		rest -= e.listSpan(win, from)
		from++
		top = e.listTop(win, from, h)
	}
	return from, top
}

// uncover returns where to scroll the list of win to from item first, so that
// the kept item isn't beneath the headings at the top of its h rows. It
// scrolls up as little as it can. It returns the item to start from and the
// row that starts at. If the items before the kept one are too tall to be in
// sight along with it, it starts from the first that isn't.
func (e *engine) uncover(win *listWindow, first, h int) (from, top int) {
	before := 0 // the rows from the start of item from to the kept item
	for j := first; j < win.anchor; j++ {
		before += e.listSpan(win, j)
	}
	from, top = first, e.listTop(win, first, h)
	for from > 0 && top+before < e.stick(win, from, top, h) {
		from--
		before += e.listSpan(win, from)
		top = e.listTop(win, from, h)
	}
	kept := e.listItem(win, win.anchor).h
	for from < win.anchor && (top+before+kept > h || top+before < e.stick(win, from, top, h)) {
		before -= e.listSpan(win, from)
		from++
		top = e.listTop(win, from, h)
	}
	if from == win.anchor {
		top = e.stick(win, from, h, h)
	}
	return from, top
}

// expandList works out which items of list n, box i, show in avail, and
// builds them as the box's children. It builds them again only when avail
// changed.
func (e *engine) expandList(i int, n ListNode, avail Size) {
	b := &e.boxes[i]
	if b.listOK && b.expandedFor == avail {
		return
	}
	b.listOK, b.expandedFor, b.kidsLen = true, avail, 0
	b.list, b.listSize, b.listAt = ListView{Count: n.count}, Size{}, listAt{}
	if n.count == 0 || avail.H <= 0 {
		return
	}

	win := listWindow{
		i: i, n: n, w: avail.W, anchor: min(max(n.offset, 0), n.count-1),
		up: len(e.listUp), down: len(e.listDown), stuck: len(e.listStuck), heads: len(e.listHeads),
	}
	if n.keep >= 0 && n.keep < n.count {
		win.anchor = n.keep
	}
	first, top := e.listFirst(&win, avail.H), 0
	switch {
	case n.above == nil:
	case win.anchor == n.keep:
		first, top = e.uncover(&win, first, avail.H)
	default:
		first, top = e.toEnd(&win, first, avail.H)
	}

	// The headings kept at the top become the box's children, and then the
	// items in sight, in one span of kids.
	view, natural, start := ListView{First: first, Count: n.count}, Size{}, len(e.stack)
	cover := e.stick(&win, first, top, avail.H)
	at := listAt{stuck: len(e.listStuck) - win.stuck, cover: cover}
	for _, box := range e.listStuck[win.stuck:] {
		e.stack = append(e.stack, box)
		natural.W = max(natural.W, e.measure(box, Size{W: avail.W, H: unbounded}).W)
	}
	for j, y := first, top; j < n.count && y < avail.H; j++ {
		r := e.listItem(&win, j)
		if r.box < 0 {
			continue
		}
		if y+r.h <= avail.H {
			view.Visible++
		}
		if y < cover {
			view.Covered++
			if y+r.h <= cover {
				y += r.h + n.gap
				continue // all of it is beneath the headings
			}
		}
		if len(e.stack) == start+at.stuck {
			at.top = y
		}
		e.stack = append(e.stack, r.box)
		natural.W = max(natural.W, e.measure(r.box, Size{W: avail.W, H: unbounded}).W)
		natural.H = min(y+r.h, avail.H)
		y += r.h + n.gap
	}
	if view.Visible == 0 && len(e.stack) > start {
		view.Visible = 1
	}
	e.listUp, e.listDown = e.listUp[:win.up], e.listDown[:win.down]
	e.listStuck, e.listHeads = e.listStuck[:win.stuck], e.listHeads[:win.heads]

	b = &e.boxes[i] // building items grew the arena
	b.kidsOff, b.kidsLen = len(e.kids), len(e.stack)-start
	b.list, b.listSize, b.listAt = view, natural, at
	e.kids = append(e.kids, e.stack[start:]...)
	e.stack = e.stack[:start]
}

// arrangeList places the items that list n, box i, shows in r, top to
// bottom, under the headings it keeps at the top.
func (e *engine) arrangeList(i int, n ListNode, r image.Rectangle) {
	e.expandList(i, n, Size{W: r.Dx(), H: r.Dy()})
	at, y := e.boxes[i].listAt, r.Min.Y
	for j, k := range e.kidsOf(i) {
		h := e.measure(k, Size{W: r.Dx(), H: unbounded}).H
		switch j {
		case at.stuck:
			y = r.Min.Y + at.top
		case at.stuck - 1:
			y = r.Min.Y + at.cover - n.gap - h // pushed up by what comes after its group
		}
		e.arrange(k, image.Rect(r.Min.X, y, r.Max.X, y+h))
		y += h + n.gap
	}
}

// paintList paints the items of list n, box i, clipped to vis. Each heading
// kept at the top is cut off by the one before it, and the items by the last.
func (r *renderer) paintList(i int, n ListNode, vis image.Rectangle, parent int) {
	stuck := r.boxes[i].listAt.stuck
	for j, k := range r.kidsOf(i) {
		r.paint(k, vis, parent)
		if j < stuck {
			vis.Min.Y = max(vis.Min.Y, r.boxes[k].rect.Max.Y+n.gap)
		}
	}
}
