// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"unicode/utf8"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/internal/linebuf"
	"bloomfx.dev/bloom/internal/memo"
	"bloomfx.dev/bloom/internal/same"
	"bloomfx.dev/bloom/internal/textsel"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// opKind is what an op does to the frame.
type opKind uint8

const (
	opBlit    opKind = iota // copy src into rect, blanking the rest of it
	opStretch               // copy src into rect, stretching the column and row at mid to fill it
	opClear                 // blank rect's glyphs, keeping backgrounds
	opDraw                  // draw a uv.Drawable into rect
	opPicture               // draw a Picture into rect
	opEffects               // apply effects to the cells already drawn in rect
	opPush                  // start drawing into separate cells, for effects
	opPop                   // apply effects to the cells since the opPush and composite them
	opSelect                // draw the selection over the text leaves of the selected node
)

// op is one step of drawing a frame. Walking the laid-out tree builds a
// frame's list of ops. Two frames can then be compared by their ops, without
// drawing them.
type op struct {
	kind     opKind
	src      *canvas.Canvas
	draw     uv.Drawable
	rect     image.Rectangle
	clip     image.Rectangle
	viewport image.Rectangle
	sub      image.Rectangle // for opPop: the part of rect that effects apply to; empty for all of it
	mid      image.Point     // for opStretch: the column and row of src that are repeated
	effects  []fx.Effect
	t        float64
	from     image.Rectangle // for opPop of a slot or layer moving with effects: where it was
	sel      selRange        // for opSelect: the range selected; t is the progress of the copy flash, or -1 for none
	held     int             // for opSelect of a range kept outside the Root: its index in helds plus one
	rev      uint64          // for opSelect: the revisions of the buffers that sel's positions are in
	buf      *Buffer         // for opSelect of a range kept outside the Root: its buffer
	pic      int             // for opPicture: its index in pics plus one, -1 in a layer that is leaving; 0 for half blocks

	// For opPop. push is the index of its opPush, and entries is the span of
	// frame entries drawn since then. offset is how far the effects moved
	// what was drawn, which is known once the op is executed.
	push    int
	entries [2]int
	offset  image.Point
	// scrolled is set if the effects are inside a scroll.
	scrolled bool
}

func (o *op) equal(p *op) bool {
	if o.kind != p.kind || o.pic != p.pic || o.src != p.src || o.rect != p.rect ||
		o.clip != p.clip || o.viewport != p.viewport || o.sub != p.sub || o.mid != p.mid || o.t != p.t || o.from != p.from || o.sel != p.sel || o.held != p.held || o.rev != p.rev || o.buf != p.buf || len(o.effects) != len(p.effects) {
		return false
	}
	if o.kind == opPicture {
		a, _ := o.draw.(Picture)
		b, _ := p.draw.(Picture)
		return a.same(b)
	}
	if o.kind == opDraw {
		return o.redrawn(p).Empty()
	}
	for i := range o.effects {
		if !sameEffect(o.effects[i], p.effects[i]) {
			return false
		}
	}
	return true
}

// sameEffect reports whether a and b are known to do the same. The effects that
// a frame can have many of, such as those of boxes in reverse video in a list,
// are compared without reflection.
func sameEffect(a, b fx.Effect) bool {
	switch a := a.(type) {
	case solid, unsolid, cutout, fx.Dim, fx.Desaturate:
		return a == b
	case keepCells:
		return a == b // what it keeps is the same as long as what it's applied to is
	case reversed:
		switch a.fg.(type) {
		case nil, color.RGBA, ansi.BasicColor, ansi.IndexedColor:
			c, ok := b.(reversed)
			return ok && a.fg == c.fg
		}
	}
	return same.Effect(a, b)
}

// renderer lays out, paints, and composites trees. It keeps what it can
// between frames: the engine's arena, parsed strings, and the last frame. An
// unchanged frame is not composited again, and one with few changes only in the
// rows that have them (see [renderer.diff]).
type renderer struct {
	engine

	styled   memo.Table[styledMemo]     // by box index, from the last frame
	stretch  memo.Map[int, stretchMemo] // by box index, from the last frame; few boxes have one, so it is a map
	columns  memo.Table[columnMemo]     // for scrollbars, by twice the box index
	rules    memo.Map[int, ruleMemo]    // by box index, from the last frame; a map for the same reason
	drag     scrollbarDrag              // the scrollbar being dragged, if any
	vpMarks  []linebuf.Overlay          // scratch for the marks of a viewport's line, in cells
	vpSpans  []linebuf.Overlay          // scratch for the same marks as they were given, in bytes
	vpPens   linebuf.SGRs               // the styles of viewports' text, kept from frame to frame
	vpCell   linebuf.RowMemo            // the viewport row whose cells the selection last asked for
	style    lipgloss.Style             // scratch for comparing styles without allocating
	fxs      []fx.Effect                // the effects of this frame's ops, copied from the tree
	prevFxs  []fx.Effect
	env      canvas.Env
	mixer    canvas.Mixer
	parse    bool // false when only the layout is wanted, for example by Solve
	canvas   *canvas.Canvas
	changed  []bool // by row of the frame, whether it can differ from the last one; see diff
	part     op     // scratch for the part of an op in some rows
	scratch  []*canvas.Canvas
	targets  []target
	ops      []op
	prevOps  []op
	moves    []deferredMove  // slots moving with effects, painted last
	floats   []deferredFloat // layers that float, waiting for what they are inside to be painted
	open     int             // how many effect passes have begun and not ended
	marking  int             // how many transparent layers and boxes in reverse video, which read the marks of solid, are being painted
	marked   bool            // whether some cells of the frame have the mark of solid
	entries  []entry
	handlers [][]on.Handler  // by entry
	keys     [][]key.Handler // by entry
	hovered  []mouseTarget   // the hoverable nodes under the pointer, set by Root

	scrolls int // how many scrolls the box being painted is inside

	// pics are the pictures of the frame that the terminal draws, and prevPics
	// those of the last one. shown lists them for the view. leaving is how many
	// layers that are leaving the box being painted is in. blocks are the
	// pictures scaled for half blocks.
	pics        []placedPicture
	prevPics    []placedPicture
	shown       []tea.Image
	leaving     int
	blocks      memo.Map[blockKey, *image.NRGBA]
	drawnImages ImageSupport // how pictures were drawn in the last composited frame

	dragged  *mouseTarget   // the node being dragged, if any, set by Root
	cursor   *tea.Cursor    // the cursor shown, picked from placed
	placed   []placedCursor // the cursors painted this frame that may be shown
	prev     []placedCursor // the cursors of the last frame that could be shown
	out      string
	drawn    image.Point // size of the last composited frame
	drawnEnv canvas.Env
	frame    *Frame

	// sel is the Root's selection. rng is the range it covers in leaves, the
	// text leaves of the node it is in. selPaint draws it over them, or
	// draws the copy flash at progress flashT when flashT is not negative.
	sel      selection
	leaves   []selLeaf
	outline  textsel.Outline // the order of the leaves, and which lists they are in
	rng      selRange
	ends     [2]selEnd             // the ends of rng, in order
	rngSeq   int                   // the seq of the selection rng is for, or -1
	selMemo  textsel.Memo[textKey] // the text of the selection, as last read
	selLost  bool                  // the selection's positions could not be followed through edits to its text
	selPaint textsel.Painter
	flashT   float64

	// helds are the selections kept outside the Root in this frame, for
	// example by an Editable. prevHelds are those of the last frame. The
	// copy flash is drawn over the one with key heldFlash, at progress
	// heldFlashT, when heldFlashT is not negative.
	helds      []heldLeaf
	prevHelds  []heldLeaf
	heldFlash  nodeKey
	heldFlashT float64
	vpScratch  []int // scratch for the wrapped rows of a viewport that the mouse is selecting in

	words  textsel.Words // finds words, for a double click
	rooted bool          // the renderer is a Root's, so the buffers it shows take its word characters

	// aside builds list items that a frame did not build, to read the text
	// selected in them without changing the frame. See
	// [renderer.buildAside]. It is made when needed, and dropped once the
	// text is read.
	aside *renderer

	// The tooltips of the frame's nodes. Tooltips are on while tipsOn is
	// set. tips then holds the tooltip of each entry that has one. With
	// autoTips too, text cut to fit has its full text as its tooltip.
	//
	// top is the Root's function that draws the open tooltips over the
	// frame. It is called once the frame's entries are where they were
	// drawn, and adds its ops to topOps. topOnCanvas is set while the canvas
	// holds what top drew, over the frame's own cells. topRedrawn is set
	// when top had the canvas drawn again without that, to read the frame's
	// own cells.
	tipsOn      bool
	autoTips    bool
	tips        []tipAt
	top         func(w, h int)
	topOps      []op
	prevTop     []op
	topOnCanvas bool
	topRedrawn  bool

	// sinks are the tooltip sinks of the frame with cells on screen. Once
	// the tree is painted, and before the frame is compared with the last
	// one, their ops are given the text sinkText returns. See fillSinks.
	sinks    []sinkAt
	sinkText func() string
}

func newRenderer(method ansi.Method) *renderer {
	return &renderer{
		method: method, cache: canvas.NewCache(method),
		env:    canvas.DefaultEnv,
		parse:  true,
		canvas: canvas.New(0, 0, method),
	}
}

// setMethod changes how r measures text, and drops what it kept from measuring
// it another way. The next frame is drawn whole.
//
// The last Frame stays as it is, because it's what is on screen until then.
func (r *renderer) setMethod(method ansi.Method) {
	r.method = method
	r.cache, r.canvas, r.scratch = canvas.NewCache(method), canvas.New(0, 0, method), nil
	r.textMemos, r.styled, r.stretch, r.rules = memo.Map[textWidth, textMemo]{}, memo.Table[styledMemo]{}, memo.Map[int, stretchMemo]{}, memo.Map[int, ruleMemo]{}
	r.aside = nil
	r.topOnCanvas = false
	r.drawn = image.Pt(-1, -1) // no frame has this size
}

// render lays out and draws c in a w×h frame, and returns the frame as a
// string. A w or h of zero or less is c's natural size on that axis.
func (r *renderer) render(w, h int, c Child) string {
	root := r.paintTree(w, h, c)
	w, h = r.size(root, w, h)
	if len(r.sinks) > 0 {
		r.fillSinks()
	}

	// When the ops are unchanged, their effects moved and hid the same
	// things as in the last frame, so nothing is executed again. The
	// exception is a cursor inside an effect pass that was placed elsewhere,
	// because the effects must run again to find whether they hide it.
	//
	// When some are, and nothing in the frame looks further than the rows that
	// it draws on, only the rows with changes are drawn and rendered again.
	samePlaced := slices.EqualFunc(r.placed, r.prev, func(a, b placedCursor) bool { return a.c.Position == b.c.Position && a.op == b.op })
	var kept, partial bool
	if r.drawn == image.Pt(w, h) && r.drawnEnv.Equal(r.env) && r.drawnImages == r.images {
		kept, partial = r.diff(w, h, samePlaced)
		kept = kept && (samePlaced || !r.inPass(r.placed) && !r.inPass(r.prev))
	}
	switch {
	case kept:
		for i := range r.ops {
			r.ops[i].offset = r.prevOps[i].offset
		}
		r.samePictures()
		if samePlaced {
			for i := range r.placed {
				r.placed[i].hidden = r.prev[i].hidden
			}
		}
	case partial:
		for i := range r.placed {
			// The others are in rows that are drawn again.
			if p := &r.placed[i]; samePlaced && p.c.Y >= 0 && p.c.Y < h && !r.changed[p.c.Y] {
				p.hidden = r.prev[i].hidden
			}
		}
		r.executeChanged(w, h)
	default:
		r.canvas.Resize(w, h)
		r.execute(false)
	}
	r.placeEntries()
	if r.top != nil || len(r.topOps) > 0 {
		kept = r.paintTop(w, h, kept)
	}
	if !kept {
		r.placePictures()
		// When the bytes are the same, the old string is kept. Comparing it
		// with the string of a drawn view then takes no byte comparison.
		changed := r.changed
		if !partial || len(r.topOps) > 0 || r.topRedrawn {
			changed = nil // also what the top drew on
		}
		if out := r.canvas.RenderRows(changed); out != r.out {
			r.out = out
		}
		r.drawn, r.drawnEnv, r.drawnImages = image.Pt(w, h), r.env, r.images
	}
	r.cache.EndFrame(w * h)
	r.blocks.Retire()

	clear(r.prevOps)
	clear(r.prevFxs)
	clear(r.prevPics)
	r.pics, r.prevPics = r.prevPics[:0], r.pics
	r.ops, r.prevOps = r.prevOps[:0], r.ops
	r.fxs, r.prevFxs = r.prevFxs[:0], r.fxs
	r.placed, r.prev = r.prev[:0], r.placed
	return r.out
}

// paintTop runs the renderer's top, which draws over the w×h frame, and
// draws the ops it adds. kept says whether the frame's own ops are the same
// as the last frame's. paintTop reports whether the whole frame, with the
// top, is the same as the last one drawn.
//
// What the top draws acts like a layer drawn last. It is compared with what
// the top drew in the last frame, so anything it no longer draws is removed.
// It covers the cursor beneath it, and another cursor in sight is shown
// instead. It adds no entries, so the mouse passes through it.
func (r *renderer) paintTop(w, h int, kept bool) bool {
	clear(r.prevTop)
	r.topOps, r.prevTop = r.prevTop[:0], r.topOps
	r.topRedrawn = false
	if r.top != nil {
		r.top(w, h)
	}
	if r.cursor != nil && covers(r.topOps, image.Pt(r.cursor.X, r.cursor.Y)) {
		// Another cursor may still be in sight.
		r.pickCursor(r.topOps)
	}
	if r.topRedrawn {
		// The canvas was drawn again without what the top drew last, so that
		// the top could read it. The top's ops must be drawn even if they
		// are unchanged.
		kept = false
	}
	if kept && slices.EqualFunc(r.topOps, r.prevTop, func(a, b op) bool { return a.equal(&b) }) {
		return true
	}
	if kept && r.topOnCanvas {
		// The canvas still holds what the top drew last.
		r.redraw()
	}
	for i := range r.topOps {
		if o := &r.topOps[i]; o.kind == opBlit {
			r.canvas.Blit(o.src, o.rect, o.clip)
		}
	}
	r.topOnCanvas = len(r.topOps) > 0
	return false
}

// contentCanvas returns the canvas with only the frame's own cells on it.
// The top uses it to read the cells it would cover. If the canvas holds what
// the top drew last, the frame's cells are drawn again to remove it.
func (r *renderer) contentCanvas() *canvas.Canvas {
	if r.topOnCanvas {
		r.redraw()
		r.topRedrawn = true
	}
	return r.canvas
}

// redraw draws the frame's ops onto the canvas again, which removes what the
// top drew over them.
func (r *renderer) redraw() {
	r.canvas.Clear()
	r.execute(true)
}

// paintTree lays out c and builds the frame's ops and entries. It returns
// the root box.
func (r *renderer) paintTree(w, h int, c Child) int {
	clear(r.entries)
	clear(r.handlers)
	clear(r.keys)
	clear(r.tips)
	r.ops, r.entries, r.handlers, r.keys, r.fxs, r.cursor = r.ops[:0], r.entries[:0], r.handlers[:0], r.keys[:0], r.fxs[:0], nil
	r.scrolls, r.leaving = 0, 0
	r.placed, r.pics = r.placed[:0], r.pics[:0]
	r.tips, r.sinks = r.tips[:0], r.sinks[:0]
	r.floats, r.open, r.marked = r.floats[:0], 0, false
	clear(r.leaves)
	clear(r.ends[:])
	r.leaves, r.rngSeq = r.leaves[:0], -1
	r.outline.Reset()
	r.selMemo.Reset()
	clear(r.prevHelds)
	r.helds, r.prevHelds = r.prevHelds[:0], r.helds
	root := r.layout(w, h, c)
	if root >= 0 {
		r.paint(root, r.area, -1)
		r.paintMoves(0)
		r.paintFloats(0)
		if r.marked {
			// Effects may have moved marked cells anywhere.
			r.ops = append(r.ops, op{kind: opEffects, rect: r.area, viewport: r.area, t: 1, effects: r.snapshot([]fx.Effect{unsolid{}})})
		}
	}
	r.styled.Retire()
	r.stretch.Retire()
	r.columns.Retire()
	r.rules.Retire()
	return root
}

// placeEntries updates the entries drawn inside each effect pass. It moves
// them by the offset the effects moved the pass's cells, and clips them to
// where those cells were composited. It then picks the cursor to show (see
// [renderer.pickCursor]).
func (r *renderer) placeEntries() {
	cut := false
	for i := range r.ops {
		o := &r.ops[i]
		if o.kind != opPop {
			continue
		}
		for j := o.entries[0]; j < o.entries[1]; j++ {
			e := &r.entries[j]
			e.rect = e.rect.Add(o.offset)
			e.vis = e.vis.Add(o.offset).Intersect(o.clip)
			// An effect inside a scroll may have drawn the node out of the scroll's
			// sight. It's then treated like one that the scroll itself moved out of
			// sight: it keeps its entry for the focus, and takes no input. An effect
			// around the scroll says nothing about that, such as while the layer that
			// the scroll is in comes in from the edge of the screen.
			if o.scrolled && e.scrolled && !e.offscreen && e.vis.Empty() {
				e.offscreen, cut = true, true
				r.handlers[j], r.keys[j] = nil, nil
			}
		}
		for j := range r.sinks {
			if s := &r.sinks[j]; s.op > o.push && s.op < i {
				s.vis = s.vis.Add(o.offset).Intersect(o.clip)
			}
		}
	}
	if cut {
		r.tips = slices.DeleteFunc(r.tips, func(t tipAt) bool { return r.entries[t.entry].offscreen })
	}
	r.pickCursor(nil)
}

// size returns the frame size for a tree laid out in w×h.
func (r *renderer) size(root, w, h int) (width, height int) {
	if root >= 0 {
		rect := r.area
		return rect.Dx(), rect.Dy()
	}
	return max(w, 0), max(h, 0)
}

// hideUnder marks the cursors that the effects of effect pass i hid. s is
// the surface of the pass, or the rows of it that are drawn again, after its
// effects were applied, and at is where its first cell is in the frame.
func (r *renderer) hideUnder(i int, s *canvas.Surface, at image.Point) {
	o := &r.ops[i]
	for j := range r.placed {
		if p := &r.placed[j]; o.push < p.op && p.op <= i {
			if c := image.Pt(p.c.X, p.c.Y).Sub(at); c.Y >= 0 && c.Y < s.Height() || s.Height() == o.rect.Dy() {
				p.hidden = p.hidden || !s.Visible(c.X, c.Y)
			}
		}
	}
}

// inPass reports whether any cursor of placed is drawn inside an effect pass
// of the frame, whose effects can hide it.
func (r *renderer) inPass(placed []placedCursor) bool {
	for i := range r.ops {
		if o := &r.ops[i]; o.kind == opPop {
			for _, p := range placed {
				if o.push < p.op && p.op <= i {
					return true
				}
			}
		}
	}
	return false
}

// styledMemo is a text node as drawn in a box. It is kept between frames
// because rendering with Lip Gloss, truncating a long line, and wrapping a
// long text are all slow, and a box usually looks the same from one frame to
// the next.
type styledMemo struct {
	style            lipgloss.Style
	s                string
	styled, truncate bool
	nowrap           bool
	w, h             int
	out              string
	full             string // the line a truncated node was cut from, if it was
}

// textAt returns text node n as drawn at w×h for box i. For a truncated node
// that was cut to fit, full is the line it was cut from, as in [textOf].
func (r *renderer) textAt(i int, n TextNode, w, h int) (out, full string) {
	if !n.styled && !n.truncate {
		if !r.wraps(i, n, w) {
			return n.s, "" // it fits, so it is drawn unchanged
		}
		return r.rendered(i, n, w).wrapped, "" // the text as wrapped when it was measured
	}
	m := r.styled.At(i)
	// Comparing through pointers to storage that outlives the call keeps
	// the styles from being copied to the heap.
	r.style = n.style
	if v := &m.V; m.OK && v.w == w && v.h == h && v.styled == n.styled && v.truncate == n.truncate && v.nowrap == n.nowrap && v.s == n.s && same.Style(&v.style, &r.style) {
		return v.out, v.full
	}
	out, full = textOf(n, w, h, r.method)
	m.OK, m.V = true, styledMemo{style: n.style, s: n.s, styled: n.styled, truncate: n.truncate, nowrap: n.nowrap, w: w, h: h, out: out, full: full}
	return out, full
}

func (r *renderer) blit(s string, rect, clip image.Rectangle) {
	var src *canvas.Canvas
	if r.parse {
		src = r.cache.Get(s)
	}
	r.ops = append(r.ops, op{kind: opBlit, src: src, rect: rect, clip: clip})
}

// blitText is like [renderer.blit], for text that may come from outside the
// program. The text is sanitized unless trusted is set.
func (r *renderer) blitText(s string, trusted bool, rect, clip image.Rectangle) {
	if trusted {
		r.blit(s, rect, clip)
		return
	}
	var src *canvas.Canvas
	if r.parse {
		src = r.cache.Sanitized(s)
	}
	r.ops = append(r.ops, op{kind: opBlit, src: src, rect: rect, clip: clip})
}

// paint adds the ops and entries for box i, clipped to clip. parent is the
// nearest ancestor entry.
//
// If the Root is selecting in the box, the selection is drawn once all of
// the box is painted. Whatever is drawn on top later, for example a dialog,
// then covers the selection.
func (r *renderer) paint(i int, clip image.Rectangle, parent int) {
	if i < 0 {
		return
	}
	b := &r.boxes[i]
	selected := r.selected(b)
	r.paintBox(i, clip, parent)
	// A slot moving with effects is drawn later, by paintMoves.
	if selected && !b.moving {
		r.paintSelection(i, clip)
	}
}

// everywhere is a rectangle bigger than any frame, so clipping to it changes
// nothing.
var everywhere = image.Rect(-1<<30, -1<<30, 1<<30, 1<<30)

// scrollReach returns where box i, inside a scroll, could be seen if the
// scroll were moved. This is the intersection of the boxes around it, up to
// the nearest scroll, because each of them clips what is inside it (see
// [renderer.paintBox]).
func (r *renderer) scrollReach(i int) image.Rectangle {
	reach := everywhere
	for p := r.boxes[i].parent; p >= 0 && !isScroll(&r.boxes[p]); p = r.boxes[p].parent {
		reach = reach.Intersect(r.boxes[p].rect)
	}
	return reach
}

// addOffscreen adds entries for nodes in box i that a scroll moved wholly
// out of sight. They are for the focus and [Frame.Reveal], and take no input
// of their own. parent is the entry the box is inside, and reach is where
// the scroll could bring the nodes into sight.
//
// Only nodes with an ID that can be focused, are scopes, or are scrolls get
// an entry. The layers of an overlay are left out, because they are placed
// independently of what they are inside.
func (r *renderer) addOffscreen(i, parent int, reach image.Rectangle) {
	if i < 0 {
		return
	}
	b := &r.boxes[i]
	if reach = reach.Intersect(b.rect); b.hidden || b.inert || reach.Empty() {
		return
	}
	if !b.meta.id.IsZero() && (b.meta.focusable || b.meta.scope || isScroll(b)) {
		e := entry{
			id: b.meta.id, key: b.key(), rect: b.rect, parent: parent,
			focusable: b.meta.focusable, scope: b.meta.scope, scrolled: true, offscreen: true,
		}
		e.scrollAt, e.isScroll, e.scrollX = scrollOf(b)
		r.entries = append(r.entries, e)
		r.handlers = append(r.handlers, nil)
		r.keys = append(r.keys, nil)
		parent = len(r.entries) - 1
	}
	switch b.child.(type) {
	case OverlayNode:
		r.addOffscreen(r.firstKid(i), parent, reach)
		return
	case ScrollNode:
		// An inner scroll can bring anything inside it into its own view.
		reach = everywhere
	}
	for _, k := range r.kidsOf(i) {
		r.addOffscreen(k, parent, reach)
	}
	if b.laid {
		r.addOffscreen(b.expanded, parent, reach)
	}
}

// isScroll reports whether box b is a [ScrollNode].
func isScroll(b *box) bool {
	_, ok := b.child.(ScrollNode)
	return ok
}

// paintBox adds the ops and entries for box i, like [renderer.paint], but
// without the selection.
func (r *renderer) paintBox(i int, clip image.Rectangle, parent int) {
	b := &r.boxes[i]
	vis := b.rect.Intersect(clip)
	// A slot moving with effects is drawn while its old place is in sight,
	// even if its new place is not.
	travels := b.moving && b.from.Overlaps(clip)
	if b.hidden || (vis.Empty() && !travels) {
		if !b.hidden && r.scrolls > 0 {
			r.addOffscreen(i, parent, r.scrollReach(i))
		}
		return
	}
	from, own := len(r.entries), -1
	if r.hasEntry(b) && !vis.Empty() && !isScrollbar(b) {
		parent = r.addEntry(i, vis, clip, parent)
		own = parent
	}
	if b.moving {
		r.moves = append(r.moves, deferredMove{box: i, clip: clip, parent: parent, scrolls: r.scrolls})
		return
	}

	switch n := b.child.(type) {
	case TextNode:
		r.paintText(i, &n, vis, clip, parent, own)
	case ListNode:
		r.paintList(i, n, vis, parent)
	case SlotNode, FlexNode, GridNode, WrapNode, CenterNode:
		for _, k := range r.kidsOf(i) {
			r.paint(k, vis, parent)
		}
	case ScrollNode:
		r.scrolls++
		for _, k := range r.kidsOf(i) {
			r.paint(k, vis, parent)
		}
		r.scrolls--
	case BoxNode:
		if b.cramped {
			return
		}
		style, hovered := n.style, false
		if n.hover != nil && r.isHovered(b) {
			style, hovered = *n.hover, true
		}
		if border := n.bordered(b.rect); len(n.borderFx) > 0 && !border.Empty() {
			// The frame is drawn separately, so that the effects see only
			// the frame, with the border as the outer cells of their
			// surface.
			push := r.push(b.rect)
			r.paintFrame(i, style, hovered, b.rect)
			r.pop(op{
				kind: opPop, rect: b.rect, clip: vis, viewport: clip, sub: border,
				t: n.borderT, effects: r.snapshot(n.borderFx),
				push: push, entries: [2]int{len(r.entries), len(r.entries)},
			})
		} else {
			r.paintFrame(i, style, hovered, vis)
		}
		// The content comes first, then the children on the edges, over the
		// border.
		mark := len(r.moves)
		r.paintContent(i, n, style, vis, clip, parent)
		for _, k := range r.boxEdges(i, n) {
			r.paint(k, vis, parent)
		}
		if n.opaque {
			r.paintSolid(n.bordered(b.rect).Intersect(vis), clip, mark)
		}
	case RuleNode:
		r.paintRule(i, n, vis, parent)
	case TransitionNode:
		if len(n.effects) > 0 {
			// The transition's own entry, if any, moves with its cells.
			r.paintEffects(r.firstKid(i), b.rect, clip, n.t, n.effects, parent, from)
			return
		}
		r.paint(r.firstKid(i), vis, parent)
	case OverlayNode:
		kids := r.kidsOf(i)
		mark, floats := len(r.moves), len(r.floats)
		r.paint(kids[0], vis, parent)
		r.paintMoves(mark)
		r.paintFloats(floats)
		for _, k := range kids[1:] {
			if r.boxes[k].float {
				r.floats = append(r.floats, deferredFloat{box: k, parent: parent})
			} else {
				r.paintLayer(k, vis, parent)
			}
		}
	case DrawableNode:
		r.paintDrawable(i, n.d, vis)
		if n.cursor != nil {
			r.placeCursor(n.cursor, b.rect.Min, vis, r.rankCursor(i, parent))
		}
	case TooltipSinkNode:
		r.paintSink(i, vis)
	case ViewportNode:
		r.paintViewport(i, n, vis, parent)
	case ScrollbarNode:
		r.paintScrollbar(i, b, n, clip, parent)
	case LayerNode:
		// Layers are painted by their overlay.
	case ViewNode:
		r.paintView(i, n, vis)
	default:
		if b.laid {
			r.paint(b.expanded, vis, parent)
		}
	}
}

// paintFrame adds the op that draws the frame of box i, a [BoxNode], in
// style at clip. hovered is set when style is the box's hover style and not
// its own.
func (r *renderer) paintFrame(i int, style lipgloss.Style, hovered bool, clip image.Rectangle) {
	rect := r.boxes[i].rect
	if !r.parse {
		r.blit("", rect, clip)
		return
	}
	if !hovered {
		m := r.stretch.At(i)
		if r.style = style; !m.OK || !same.Style(&m.V.style, &r.style) {
			m.OK, m.V = true, r.sampleFrame(i, style)
		}
		if v := &m.V; v.ok && rect.Dx() >= v.size.X && rect.Dy() >= v.size.Y {
			r.ops = append(r.ops, op{kind: opStretch, src: r.cache.Get(v.s), mid: v.mid, rect: rect, clip: clip})
			return
		}
	}
	n := TextNode{style: style, styled: true}
	if f := r.frameOf(i, style); f.b > 0 && rect.Dy() == f.t+f.b {
		// Nothing is inside the frame, but Lip Gloss draws a row there even for
		// empty text, which would leave the bottom of the frame out. Draw that row
		// too, and take it out.
		frame, _ := r.textAt(i, n, rect.Dx(), rect.Dy()+1)
		rows := strings.Split(frame, "\n")
		r.blit(strings.Join(slices.Delete(rows, f.t, min(f.t+1, len(rows))), "\n"), rect, clip)
		return
	}
	frame, _ := r.textAt(i, n, rect.Dx(), rect.Dy())
	r.blit(frame, rect, clip)
}

// stretchMemo is a small drawing of a box's frame in style, which can be
// stretched to the box's size. The drawing, s, is size cells big, around a
// middle two cells wide and tall. mid is the top-left cell of the middle. ok
// is set when stretching the drawing gives the same result as drawing the
// frame at the larger size.
type stretchMemo struct {
	style lipgloss.Style
	s     string
	size  image.Point
	mid   image.Point
	ok    bool
}

// sampleFrame draws the frame of box i small, with the box's own style, to
// be stretched to the box's size. A box that changes size, for example
// during a layout animation or while the terminal is resized, then needs
// neither Lip Gloss to draw its frame again nor a new string to be parsed.
//
// Stretching works for a frame that has one-cell glyphs in one color on each
// side. It does not work for a style that does any of the following:
//
//   - sets a size of its own
//   - draws text of its own or transforms its text
//   - blends its border's color along the border
//   - has an edge that is not a single glyph one cell wide
//
// A longer edge repeats, and a middle of two cells can hide that: "aab"
// shows as "aa". An edge can also be a mark that combines with the corner
// before it.
func (r *renderer) sampleFrame(i int, style lipgloss.Style) stretchMemo {
	v := stretchMemo{style: style}
	cell := func(edge string) bool {
		return edge == "" || utf8.RuneCountInString(edge) == 1 && r.method.StringWidth(edge) == 1
	}
	b := style.GetBorderStyle()
	if style.GetWidth() != 0 || style.GetHeight() != 0 || style.GetMaxWidth() != 0 || style.GetMaxHeight() != 0 ||
		style.Value() != "" || style.GetTransform() != nil || len(style.GetBorderForegroundBlend()) > 0 ||
		!cell(b.Top) || !cell(b.Bottom) || !cell(b.Left) || !cell(b.Right) {
		return v
	}
	f := r.frameOf(i, style)
	v.size, v.mid = image.Pt(f.l+f.r+2, f.t+f.b+2), image.Pt(f.l, f.t)
	v.s, _ = textOf(TextNode{style: style, styled: true}, v.size.X, v.size.Y, r.method)
	src := r.cache.Get(v.s)
	v.ok = src.Width() == v.size.X && src.Height() == v.size.Y && src.Stretchable(v.mid)
	return v
}

// paintText adds the ops for text node n, box i, visible at vis inside clip.
// own is the node's own entry, or -1 for none. parent is own, or else the
// nearest entry around the node.
//
// A truncated node that was cut to fit is marked in its entry. If it has no
// entry but gets an automatic tooltip, one is added for it.
func (r *renderer) paintText(i int, n *TextNode, vis, clip image.Rectangle, parent, own int) {
	b := &r.boxes[i]
	if n.hover != nil && r.isHovered(b) {
		n.style, n.styled = *n.hover, true
	}
	var text, full string
	switch {
	case r.parse:
		text, full = r.textAt(i, *n, b.rect.Dx(), b.rect.Dy())
	case n.truncate && (own >= 0 || r.autoTips):
		// The text is not drawn, for example in Solve, but the cut is still
		// recorded.
		full = cutFrom(*n, b.rect.Dx(), r.method)
	}
	if full != "" {
		r.noteCut(i, full, vis, clip, parent, own)
	}
	r.blitText(text, n.trusted, b.rect, vis)
	if n.cursor != nil {
		r.placeCursor(n.cursor, b.rect.Min, vis, r.rankCursor(i, parent))
	}
}

// noteCut records in entry own that text node box i was cut from the line
// full.
//
// With autoTips on, it also makes full the node's tooltip, unless the node
// has a tooltip of its own or is animating out. A node that is set to show
// no such tooltip, or is inside one that is, gets it only while the node is
// pinned open.
//
// If the node has no entry (own is -1), one is added for the tooltip. It is
// visible at vis inside clip, and inside entry parent.
func (r *renderer) noteCut(i int, full string, vis, clip image.Rectangle, parent, own int) {
	b := &r.boxes[i]
	auto := r.autoTips && (!b.meta.noTip || b.meta.tipOpen) && b.meta.tip == nil && !b.inert
	if own < 0 {
		if !auto || vis.Empty() {
			return
		}
		own = r.addEntry(i, vis, clip, parent)
	}
	r.entries[own].cut = true
	if auto {
		// Hit testing must find the entry for its tooltip to open.
		r.entries[own].keysOnly = false
		r.tips = append(r.tips, tipAt{entry: own, full: full, box: i, pinned: b.meta.tipOpen, pinOnly: b.meta.noTip})
	}
}

// paintView adds the op for box i, view n, drawn at vis. For an [Editable],
// it also adds the op that draws the selected range over it.
func (r *renderer) paintView(i int, n ViewNode, vis image.Rectangle) {
	r.blit(r.viewOf(i), r.boxes[i].rect, vis)
	if ed, ok := n.v.(Editable); ok && r.parse {
		r.paintHeld(i, ed, vis)
	}
}

// paintContent paints the content of box i, node n, which is drawn in st. If st
// is in reverse video, it then puts the content on that fill. The fill is not a
// background, so what is drawn over it doesn't keep it on its own.
func (r *renderer) paintContent(i int, n BoxNode, st lipgloss.Style, vis, viewport image.Rectangle, parent int) {
	k := r.boxContent(i, n)
	if k < 0 {
		return
	}
	if !st.GetReverse() {
		r.paint(k, vis, parent)
		return
	}
	mark := len(r.moves)
	r.marking++
	r.paint(k, vis, parent)
	r.paintMoves(mark) // which would otherwise be drawn without the fill
	r.marking--
	if rect := r.boxes[k].rect.Intersect(vis); !rect.Empty() {
		e := reversed{fg: colorOf(st.GetForeground())}
		r.ops = append(r.ops, op{kind: opEffects, rect: rect, viewport: viewport, t: 1, effects: r.snapshot([]fx.Effect{e})})
	}
}

// reversed puts cells in reverse video, except those with a background of their
// own and those that [solid] marked. A cell without a color takes fg, the color of
// the fill it is on.
type reversed struct{ fg color.Color }

// Apply implements [fx.Effect].
func (e reversed) Apply(s *canvas.Surface, _ float64) {
	for _, c := range s.Cells() {
		if c.Style.Bg != nil || c.Style.Attrs&uv.AttrReverse != 0 || strings.HasPrefix(c.Link.Params, solidMark) {
			continue
		}
		c.Style.Attrs |= uv.AttrReverse
		if c.Style.Fg == nil {
			c.Style.Fg = e.fg
		}
	}
}

// paintSolid marks the cells drawn in rect, those of a [BoxNode.Opaque] box,
// if it is in a transparent layer or in a box in reverse video. The layer then
// covers what is beneath them, and the box doesn't put its fill there. The slots
// in the box that move with effects, which are those from mark on in r.moves,
// are painted first. They would otherwise be drawn over the marked cells.
func (r *renderer) paintSolid(rect, viewport image.Rectangle, mark int) {
	if r.marking == 0 {
		return
	}
	r.paintMoves(mark)
	if !rect.Empty() {
		r.marked = true
		r.ops = append(r.ops, op{kind: opEffects, rect: rect, viewport: viewport, t: 1, effects: r.snapshot([]fx.Effect{solid{}})})
	}
}

// paintEffects paints box i into separate cells, which cover rect and start
// out blank. The effects are applied to the cells for progress t. The result
// is composited clipped to clip, which is also the viewport in which effects
// move the cells.
//
// The cells are drawn whole, because effects may move cells into view that
// start out clipped. The entries from index from on move with the cells.
func (r *renderer) paintEffects(i int, rect, clip image.Rectangle, t float64, effects []fx.Effect, parent, from int) {
	push := r.push(rect)
	mark := len(r.moves)
	r.paint(i, rect, parent)
	r.paintMoves(mark)
	r.popEffects(rect, clip, image.Rectangle{}, t, effects, push, from)
}

// popEffects ends the cells started at op push, for a node at rect. effects
// are applied to them for t, and the result is composited inside clip. moved
// is where the node moved from, if it is moving with effects. The entries
// from index from on move with the cells.
func (r *renderer) popEffects(rect, clip, moved image.Rectangle, t float64, effects []fx.Effect, push, from int) {
	r.pop(op{
		kind: opPop, rect: rect, clip: clip, viewport: clip, t: t, from: moved,
		effects: r.snapshot(effects), push: push, entries: [2]int{from, len(r.entries)},
	})
}

// push begins an effect pass and returns the index of its op. Everything
// drawn until the matching pop goes into separate cells covering rect.
func (r *renderer) push(rect image.Rectangle) int {
	r.ops = append(r.ops, op{kind: opPush, rect: rect})
	r.open++
	return len(r.ops) - 1
}

// pop ends the innermost effect pass with o.
func (r *renderer) pop(o op) {
	o.scrolled = r.scrolls > 0
	r.ops = append(r.ops, o)
	r.open--
}

// snapshot copies effects into storage the renderer owns. A caller may reuse
// its slice of effects, which must not change the previous frame's ops.
func (r *renderer) snapshot(effects []fx.Effect) []fx.Effect {
	start := len(r.fxs)
	r.fxs = append(r.fxs, effects...)
	return r.fxs[start:len(r.fxs):len(r.fxs)]
}

// applyEffects applies effects to s for progress t. Under reduced motion,
// effects that move cells are left out. If fade is set, the node then fades
// instead, after the other effects, unless it already has a fade.
func applyEffects(s *canvas.Surface, effects []fx.Effect, t float64, fade bool) {
	reduced, faded, moved := anim.Motion() == anim.Reduced, false, false
	for _, e := range effects {
		if reduced && fx.Moves(e) {
			moved = true
			continue
		}
		_, isFade := e.(fx.Fade)
		faded = faded || isFade
		e.Apply(s, t)
	}
	if fade && moved && !faded {
		fx.Fade{}.Apply(s, t)
	}
}

// blankCell reports whether c shows nothing: a space with no background,
// underline, or reverse video.
func blankCell(c *uv.Cell) bool {
	return c.Width == 1 && (c.Content == " " || c.Content == "") && c.Style.Bg == nil &&
		c.Style.Underline == 0 && c.Style.Attrs&uv.AttrReverse == 0
}

// deferredMove is a slot moving with effects, box. It is painted after
// everything else in its container, so that its cells pass over its
// neighbors. clip is the container's visible area, parent is the nearest
// ancestor entry, and scrolls is how many scrolls the slot is inside.
type deferredMove struct {
	box, parent, scrolls int
	clip                 image.Rectangle
}

// paintMoves paints the slots moving with effects that were deferred since
// mark. Each is painted into separate cells that cover both its old and its
// new place, and its effects draw it on its way between them.
func (r *renderer) paintMoves(mark int) {
	for k := mark; k < len(r.moves); k++ {
		mv := r.moves[k]
		b := &r.boxes[mv.box]
		n, _ := b.child.(SlotNode)
		push, from := r.beginTravel(b, mv.clip), len(r.entries)
		inner := len(r.moves)
		// It is painted after the scrolls around it, but still counts as
		// inside them.
		scrolls := r.scrolls
		r.scrolls = mv.scrolls
		r.paint(r.firstKid(mv.box), b.rect, mv.parent)
		r.scrolls = scrolls
		r.paintMoves(inner)
		if r.selected(b) {
			// The selection is drawn into the slot's own cells, so it moves
			// with them.
			r.paintSelection(mv.box, b.rect)
		}
		r.popEffects(b.rect, mv.clip, b.from, b.moveT, n.moves, push, from)
	}
	r.moves = r.moves[:mark]
}

// beginTravel starts drawing box b, which is moving with effects, into
// separate cells. They cover its new place, and as much of its old place and
// the area between as is inside clip. It returns the index of the op that
// starts them.
func (r *renderer) beginTravel(b *box, clip image.Rectangle) int {
	return r.push(b.rect.Union(b.from).Intersect(clip).Union(b.rect))
}

// isHovered reports whether the pointer was over box b when the last mouse
// event was handled.
func (r *renderer) isHovered(b *box) bool {
	return len(r.hovered) > 0 && !b.inert && containsKey(r.hovered, b.key())
}

// isDragged reports whether box b is being dragged with the mouse.
func (r *renderer) isDragged(b *box) bool {
	return r.dragged != nil && r.dragged.key == b.key()
}

// cursorRank says how a cursor relates to the focus, to pick the one shown
// when the Root has a focus. A cursor inside the focused node wins over one
// that is outside every focusable node. A cursor inside a focusable node
// that is not focused is never shown.
type cursorRank int8

const (
	cursorUnfocused cursorRank = iota - 1 // inside a focusable node that is not focused, or animating out
	cursorFree                            // not inside any focusable node with an ID
	cursorFocused                         // inside the focused node
)

// placedCursor is a cursor that was painted. [renderer.pickCursor] decides
// whether it is shown.
type placedCursor struct {
	c      tea.Cursor // in frame cells, before effects move it
	op     int        // index of the first op drawn after it was placed
	rank   cursorRank
	hidden bool // an effect pass around it hid its cell
}

// placeCursor records cursor c, relative to origin, as one that may be
// shown. It does so only if the cursor's cell is inside clip and rank allows
// it (see [renderer.rankCursor]). Without a focus, only the cursor drawn
// last can be shown.
func (r *renderer) placeCursor(c *tea.Cursor, origin image.Point, clip image.Rectangle, rank cursorRank) {
	at := origin.Add(image.Pt(c.X, c.Y))
	if !at.In(clip) || rank == cursorUnfocused {
		return
	}
	if r.focus == nil {
		r.placed = r.placed[:0]
	}
	cur := *c
	cur.X, cur.Y = at.X, at.Y
	r.placed = append(r.placed, placedCursor{c: cur, op: len(r.ops), rank: rank})
}

// pickCursor picks which of the placed cursors to show. A cursor can be
// shown if it is still on screen after effects moved it, and if effects did
// not hide it. It must also not be covered by anything drawn after it, for
// example a dialog, or by the ops in over. Of the remaining cursors, the one
// inside the focused node is shown, or else the one drawn last.
func (r *renderer) pickCursor(over []op) {
	r.cursor = nil
	best := cursorUnfocused // no cursor placed has this rank
	for j := len(r.placed) - 1; j >= 0 && best < cursorFocused; j-- {
		p := &r.placed[j]
		if p.hidden || p.rank <= best {
			continue
		}
		if at, ok := r.onScreen(p); ok && !covers(over, at) {
			cur := p.c
			cur.X, cur.Y = at.X, at.Y
			r.cursor, best = &cur, p.rank
		}
	}
}

// onScreen returns where cursor p is after the effect passes around it moved
// it. It reports whether the cursor is still inside those passes and not
// covered by what is drawn after it.
func (r *renderer) onScreen(p *placedCursor) (image.Point, bool) {
	at := image.Pt(p.c.X, p.c.Y)
	for i := range r.ops {
		if o := &r.ops[i]; o.kind == opPop && o.push < p.op && p.op <= i {
			if at = at.Add(o.offset); !at.In(o.clip) {
				return at, false
			}
		}
	}
	return at, !covers(r.ops[p.op:], at)
}

// rankCursor ranks a cursor drawn by box i, inside entry parent. The cursor
// belongs to the nearest focusable node with an ID around it, and is shown
// only while that node is focused. A cursor in something animating out is
// never shown, because it takes no input.
//
// Without a focus, every cursor is free, and the one drawn last is shown.
func (r *renderer) rankCursor(i, parent int) cursorRank {
	if r.focus == nil {
		return cursorFree
	}
	if r.boxes[i].inert {
		return cursorUnfocused
	}
	for j := parent; j >= 0; j = r.entries[j].parent {
		e := &r.entries[j]
		if !e.focusable {
			continue
		}
		if !e.id.IsZero() {
			if r.focus.Is(e.id) {
				return cursorFocused
			}
			return cursorUnfocused
		}
	}
	return cursorFree
}

// covers reports whether one of ops draws over cell at.
func covers(ops []op, at image.Point) bool {
	for _, o := range ops {
		if o.kind != opPop && o.kind != opEffects && o.kind != opSelect && at.In(o.rect.Intersect(o.clip)) {
			return true
		}
	}
	return false
}

// target is where ops draw: the frame, or the separate cells of an opPush.
type target struct {
	c      *canvas.Canvas
	origin image.Point // frame position of the target's top-left cell
}

// execute draws the frame's ops onto the canvas. again is set when the ops
// are drawn a second time, after [renderer.placeEntries] picked the cursor.
// It is then already known which cursors the effects hid, so that is left
// unchanged.
func (r *renderer) execute(again bool) {
	r.topOnCanvas = false
	r.executeIn(image.Rectangle{}, again)
	r.findPictures()
}

// executeIn draws the parts of the frame's ops that are in rows, which spans
// the frame's width, or all of them if rows is empty.
func (r *renderer) executeIn(rows image.Rectangle, again bool) {
	r.targets = append(r.targets[:0], target{c: r.canvas})
	skip := -1 // the opPush of an effect pass that has nothing in rows
	for i := range r.ops {
		o := &r.ops[i]
		if !rows.Empty() {
			if skip >= 0 {
				if o.kind == opPop && o.push == skip {
					skip = -1
				}
				continue
			}
			if o = r.cut(o, rows); o == nil {
				if r.ops[i].kind == opPush {
					skip = i
				}
				continue
			}
		}
		t := r.targets[len(r.targets)-1]
		switch o.kind {
		case opBlit:
			t.c.Blit(o.src, o.rect.Sub(t.origin), o.clip.Sub(t.origin))
		case opStretch:
			t.c.BlitStretched(o.src, o.mid, o.rect.Sub(t.origin), o.clip.Sub(t.origin))
		case opClear:
			t.c.Blank(o.rect.Sub(t.origin))
		case opSelect:
			r.executeSelect(o, t)
		case opDraw:
			if p, ok := o.draw.(Pixmap); ok {
				r.executePixels(o, p, t)
				break
			}
			scr := t.c.Screen(o.rect.Min.Sub(t.origin), o.rect.Size(), o.clip.Sub(t.origin))
			o.draw.Draw(scr, scr.Bounds())
		case opPicture:
			r.executePicture(o, t)
		case opEffects:
			s := t.c.Region(o.rect.Sub(t.origin), r.env, &r.mixer)
			s.Viewport = o.viewport.Sub(t.origin)
			applyEffects(s, o.effects, o.t, false)
		case opPush:
			depth := len(r.targets) - 1
			if depth >= len(r.scratch) {
				r.scratch = append(r.scratch, canvas.New(0, 0, r.method))
			}
			sc := r.scratch[depth]
			sc.Resize(o.rect.Dx(), o.rect.Dy())
			r.targets = append(r.targets, target{c: sc, origin: o.rect.Min})
		case opPop:
			r.targets = r.targets[:len(r.targets)-1]
			parent := r.targets[len(r.targets)-1]
			// The cells cover the rect of the opPush. For a slot moving with
			// effects, that includes where it was and is larger than o.rect.
			node := o.rect.Sub(t.origin)
			s := t.c.TravelLayer(node, o.rect.Sub(parent.origin), o.viewport.Sub(parent.origin), parent.c, r.env, &r.mixer)
			if !o.from.Empty() {
				s.From = o.from.Sub(parent.origin)
			}
			applied := s
			if !o.sub.Empty() {
				applied = s.Sub(o.sub.Sub(o.rect.Min))
			}
			if rows.Empty() {
				applyEffects(applied, o.effects, o.t, true)
			} else {
				applyRowwise(applied, o.effects, o.t, o.rect.Min.Y-r.ops[i].rect.Min.Y)
			}
			parent.c.Composite(s, o.clip.Sub(parent.origin))
			r.ops[i].offset = s.Offset
			if !again {
				r.hideUnder(i, s, o.rect.Min)
			}
		}
	}
}
