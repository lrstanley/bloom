// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"cmp"
	"image"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/internal/anchor"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// OverlayNode draws layers over a base. Build one with [Overlay].
type OverlayNode struct {
	meta

	base   Child
	layers []LayerNode
}

// Overlay draws layers over base, in the order given. The base gets all of
// the overlay's space, because layers do not take space from it.
func Overlay(base Child, layers ...LayerNode) OverlayNode {
	if base == nil {
		base = Text("")
	}
	return OverlayNode{base: base, layers: layers}
}

// LayerNode is a child of an [Overlay], such as a dialog, placed over the
// base. Build one with [Layer].
type LayerNode struct {
	meta

	child     Child
	x, y      Align
	offsetX   int
	offsetY   int
	margin    int
	w, h      int
	maxW      int
	maxH      int
	anchor    ID
	side      Direction // the side anchored to, or zero for a layer not anchored to a node
	along     Align     // where an anchored layer lines up along the side of its node
	within    image.Rectangle
	in        bool // anchored to within, relative to the node, instead of to the whole node
	arrow     Arrow
	modal     bool
	float     bool
	absent    bool
	leaving   bool // drawn by a presence animating out, so it takes no input
	inert     bool // takes no input; see [LayerNode.Inert]
	clear     bool
	backdrop  []fx.Effect
	shadowX   int
	shadowY   int
	shadow    []fx.Effect
	t         float64
	effects   []fx.Effect
	animation *layoutAnimation
	moves     []fx.Effect
	enter     *layerMotion
	exit      *layerMotion
}

// layerMotion is how a layer enters or exits: the options of its progress,
// and the effects drawn with it.
type layerMotion struct {
	opts    []anim.Option
	effects []fx.Effect
}

// Layer returns a layer that shows child at its natural size, in the middle
// of its overlay.
func Layer(child Child) LayerNode {
	return LayerNode{child: child, x: Center, y: Center, along: Start, t: 1}
}

// Anchor sets where in its overlay the layer goes, on each axis.
func (n LayerNode) Anchor(x, y Align) LayerNode { n.x, n.y = x, y; return n }

// Offset moves the layer by x and y from where it is anchored.
func (n LayerNode) Offset(x, y int) LayerNode { n.offsetX, n.offsetY = x, y; return n }

// Margin keeps the layer at least cells away from the edges of the overlay,
// or of the screen for a layer that floats. The layer shrinks if it has to.
func (n LayerNode) Margin(cells int) LayerNode { n.margin = max(cells, 0); return n }

// Size sets the layer's size. A zero width or height is the child's natural
// size on that axis. It is measured with the other axis at the layer's size,
// so a layer of fixed width is as tall as its content is when wrapped to
// that width. The size is limited to that of the overlay, or of the screen
// for a layer that floats, less the margin.
func (n LayerNode) Size(w, h int) LayerNode { n.w, n.h = w, h; return n }

// Max limits the layer to w×h, as [SlotNode.Max] does for a slot. The child
// keeps its natural size up to that limit. Past it, content that wraps, such
// as text, wraps to the width, and a list that scrolls does so within the
// height. Zero or less for either means no limit on that axis other than the
// overlay's or the screen's.
//
// The limit also applies to the size set with [LayerNode.Size] and to the
// length that [Stretch] gives an anchored layer. The layer shrinks further
// where there isn't that much room:
//
//	bloom.Layer(bloom.Box(card, help)).AnchorTo(id, bloom.Bottom).Max(40, 10)
func (n LayerNode) Max(w, h int) LayerNode { n.maxW, n.maxH = max(w, 0), max(h, 0); return n }

// Place puts the layer at r in its overlay, or on the screen for a layer
// that floats. Use it for a layer whose position and size the model keeps,
// such as a window that can be dragged around.
//
// It is the same as Anchor(Start, Start), Offset with r.Min, and Size with
// the size of r. As with Size, a zero width or height is left to the child.
// Place undoes AnchorTo.
func (n LayerNode) Place(r image.Rectangle) LayerNode {
	n.x, n.y, n.anchor, n.side = Start, Start, "", 0
	n.offsetX, n.offsetY = r.Min.X, r.Min.Y
	n.w, n.h = r.Dx(), r.Dy()
	return n
}

// AnchorTo places the layer against side of the node with ID id, such as a
// dropdown below its input. The zero value of side is Bottom. The layer
// lines up with the start of the side, unless [LayerNode.AnchorAlign] says
// otherwise, and is shifted along the side to stay inside the overlay. A
// corner places the layer diagonally off that corner of the node.
// BottomRight, for example, places it below the node and to its right.
//
// A layer that does not fit on that side goes on the opposite side if it
// fits there, for example above its input near the bottom of the screen. At
// a corner, each axis flips on its own.
//
// When the layer fits on neither side, it goes on the one with more room, or
// on the side asked for when both have the same, and shrinks to fit there. A
// list in it, such as a [Scroll] or a [List], then shows fewer rows and
// scrolls, and the layer neither covers its node nor runs off the screen.
// The layer is shifted over its node only when there is no room on either
// side, for example when the node fills the screen.
//
// A component in the layer reads the side the layer went on from
// [Context.Side], and the size it was given from its Context.
// [LayerNode.Offset] is mirrored when the side flips, so a gap stays between
// the layer and the node.
//
// The node can be anywhere that is laid out before the layer. That means in
// the overlay's base, or for a layer that floats, anywhere on screen. The
// layer is hidden while no such node is on screen.
func (n LayerNode) AnchorTo(id ID, side Direction) LayerNode {
	n.anchor, n.side = id, cmp.Or(side, Bottom)
	return n
}

// AnchorAlign sets where a layer anchored to a side of its node lines up
// along that side:
//
//   - Start, the default, lines it up with the node's left edge, or with its
//     top for a side on the left or right.
//   - Center puts it in the middle of the side.
//   - End lines it up with the node's right edge, or with its bottom.
//   - Stretch lines it up like Start, and makes it at least as long as the
//     side, for example to make a select's list as wide as its field. A size
//     set with [LayerNode.Size] on that axis is kept instead.
//
// A layer at a corner of its node ignores the alignment, because it is
// beyond the corner on both axes.
func (n LayerNode) AnchorAlign(a Align) LayerNode { n.along = a; return n }

// AnchorIn anchors the layer to r, a rectangle relative to the node's
// top-left cell, instead of to the whole node. Use it, for example, to open
// completions below the cursor in a text field:
//
//	bloom.Layer(completions).AnchorTo(fieldID, bloom.Bottom).AnchorIn(image.Rect(col, 0, col+1, 1))
//
// An empty r is the point r.Min, the top-left corner of the cell there, such
// as where a menu was right clicked. A layer at BottomRight of the point has
// its top-left corner in that cell. One that flips to TopLeft has its
// bottom-right corner just above and to the left of the cell.
//
// The layer follows the node as the node moves, as with AnchorTo. It is
// hidden while r is not on screen, for example when that part of the node is
// scrolled out of sight.
func (n LayerNode) AnchorIn(r image.Rectangle) LayerNode {
	if r.Empty() {
		r = image.Rectangle{Min: r.Min, Max: r.Min}
	}
	n.within, n.in = r.Canon(), true
	return n
}

// Arrow holds the glyphs that make a layer anchored to a side of its node
// point at the node, like a popover's notch. Pass it to [LayerNode.Arrow].
// The layer draws one glyph on its own edge facing the node:
//
//   - Up on its top edge, for a layer below its node.
//   - Down on its bottom edge, for a layer above its node.
//   - Left on its left edge, for a layer to the right of its node.
//   - Right on its right edge, for a layer to the left of its node.
//
// Vertical and Horizontal are the stem, drawn across a gap between the layer
// and the node, such as one left by [LayerNode.Offset]. Vertical is for a
// layer above or below its node, and Horizontal for one beside it.
//
// Each glyph must be one cell wide. An empty glyph draws nothing, and
// neither does one of another width.
type Arrow struct {
	Up, Down, Left, Right string
	Vertical, Horizontal  string
	// Outside draws the glyph outside the layer, in the cell of the gap
	// next to the node, such as a ▲ between a card and the node above it.
	// The layer's edge stays whole, and the stem fills the rest of a wider
	// gap. The glyph is still drawn on the edge when there is no gap, or
	// when keeping it off a corner of the layer leaves it no longer beside
	// the node.
	Outside bool
}

// stem returns the stem glyph for a layer placed against side of its node.
func (a Arrow) stem(side Direction) string {
	if side == Left || side == Right {
		return a.Horizontal
	}
	return a.Vertical
}

// glyph returns the edge glyph for a layer placed against side of its node.
func (a Arrow) glyph(side Direction) string {
	switch side {
	case Bottom:
		return a.Up
	case Top:
		return a.Down
	case Right:
		return a.Left
	case Left:
		return a.Right
	case TopLeft, TopRight, BottomLeft, BottomRight:
	}
	return ""
}

// Arrow makes an anchored layer point at its node, by drawing a glyph of a
// on the layer's edge facing the node. The glyph points at the middle of the
// node, or of the part of the node that is beside the layer. It is kept off
// the corners of the layer, so that it lands on a border's edge and not on
// its corner.
//
// The glyph replaces the cell drawn there and keeps the cell's style, so it
// takes the color of the layer's border. When the layer flips, the glyph
// for the other edge is drawn there instead. No arrow is drawn for a layer
// at a corner of its node, one that covers its node, or one not anchored to
// a node.
//
// A box-drawing tee joins the arrow to a border. For example,
//
//	bloom.Layer(bloom.Box(card, body)).AnchorTo(id, bloom.Bottom).Offset(0, 1).
//		Arrow(bloom.Arrow{Up: "┴", Down: "┬", Left: "┤", Right: "├", Vertical: "│", Horizontal: "─"})
//
// draws the card's top edge as ╭──┴──╮ below the node, and a │ in the row
// between them that joins the two. The stem is drawn over what is beneath
// the gap, in the color of the arrow's glyph. It is left out when the arrow
// is not beside the node because it was kept off a corner of the layer.
//
// With [Arrow.Outside], the glyph is drawn in the gap instead, next to the
// node and in the color of the layer's edge, which stays whole:
//
//	bloom.Arrow{Up: "▲", Down: "▼", Left: "◀", Right: "▶", Outside: true}
func (n LayerNode) Arrow(a Arrow) LayerNode {
	for _, g := range [...]*string{&a.Up, &a.Down, &a.Left, &a.Right, &a.Vertical, &a.Horizontal} {
		if ansi.GraphemeWidth.StringWidth(*g) != 1 || ansi.WcWidth.StringWidth(*g) != 1 {
			*g = ""
		}
	}
	n.arrow = a
	return n
}

// Float places and draws the layer against the whole screen instead of the
// overlay it is in. A component can then keep its popover next to it, in its
// own overlay, without the popover being cut off at the edges of that
// overlay or of a dialog around it:
//
//	bloom.Overlay(field, bloom.Layer(menu).AnchorTo(fieldID, bloom.Bottom).Float())
//
// The layer is drawn after everything else in its container, so it covers
// the rest of the container. The container is the nearest layer or
// overlay base that its overlay is in, such as a dialog, or else the
// whole tree. Layers declared after the container, such as a toast, cover
// the floating layer.
//
// Inside a node drawn with effects, such as a dialog fading in, the layer is
// drawn after that node, and without its effects. The layer is shown only
// while its own overlay is on screen.
//
// Mouse handlers, [on.ClickOutside], modal layers, and focus treat the layer
// as part of what it is declared in. A click on it is not outside the dialog
// it is in, and its focusable nodes are in that dialog's focus scope. A
// modal layer that floats takes mouse events from the whole screen.
func (n LayerNode) Float() LayerNode { n.float = true; return n }

// Modal keeps every mouse event from what is beneath the layer. Clicks
// outside the layer run its [on.ClickOutside] handlers, for example to close
// a dialog when its backdrop is clicked. The layer is also a focus scope,
// for [Focus.Push].
func (n LayerNode) Modal() LayerNode { n.modal, n.scope = true, true; return n }

// Inert draws the layer without letting it take input, for a layer that is
// only there to be seen, such as a highlight or a picture of something being
// dragged. The mouse reaches what is beneath it. Its handlers and key bindings
// don't run, and its nodes can't be focused or selected, or show tooltips.
//
// A layer takes no input while a [LayerNode.Presence] animates it out either.
// As then, an inert layer that is [LayerNode.Modal] still keeps mouse events
// from what is beneath it.
func (n LayerNode) Inert() LayerNode { n.inert = true; return n }

// Transparent lets what is beneath the layer show through the blank cells
// its child draws. Without it, the layer covers its whole rectangle. A blank
// cell holds a space with no background, underline, or reverse video. Use
// Transparent for text drawn over other content, such as ASCII art or a
// banner from the petals' package fig, or for several boxes with gaps between
// them. A box in the layer that is [BoxNode.Opaque] doesn't let anything show
// through. Like a layer with effects, a transparent layer is first drawn into
// separate cells each frame.
func (n LayerNode) Transparent() LayerNode { n.clear = true; return n }

// Backdrop applies effects to everything drawn beneath the layer. Their
// strength is the layer's transition progress.
func (n LayerNode) Backdrop(effects ...fx.Effect) LayerNode { n.backdrop = effects; return n }

// Shadow applies effects to what is beneath the layer, in the layer's
// rectangle offset by x, y, the way a drop shadow darkens what is under it.
// The shadow is drawn only where the layer doesn't cover it, because cells
// of the layer without a background would show it through. A
// [LayerNode.Transparent] layer gets the whole shadow.
func (n LayerNode) Shadow(x, y int, effects ...fx.Effect) LayerNode {
	n.shadowX, n.shadowY, n.shadow = x, y, effects
	return n
}

// Transition applies effects to the layer's cells at progress t, as
// [Transition] does. t also sets the strength of the layer's backdrop
// and shadow.
func (n LayerNode) Transition(t float64, effects ...fx.Effect) LayerNode {
	n.t, n.effects = min(max(t, 0), 1), effects
	return n
}

// Presence sets the transition from the progress of p, with effects. While p
// is not visible, the whole layer is left out, including its backdrop,
// shadow, and input.
//
// While p animates out, the layer is still drawn but takes no input. Its
// mouse handlers do not run, and its nodes cannot be focused or selected, or
// show tooltips. A modal layer still keeps events from what is beneath it
// until it is gone, unless another modal layer is beneath it, such as the
// next dialog of a stack. That layer then gets the events.
func (n LayerNode) Presence(p anim.Presence, effects ...fx.Effect) LayerNode {
	n.absent = !p.Visible()
	n.leaving = p.Visible() && !p.Shown()
	return n.Transition(p.Progress(), effects...)
}

// Animate makes the layer glide to its new place and size when the layout
// changes. It needs an ID and a retained [Root], and does nothing without
// both. The options default to those of [anim.NewValue], and are fixed when
// the layer starts animating. Root controls the clock and FPS.
//
// A layer that was drawn on the last frame without Animate, for example
// because it followed the pointer while being dragged, glides from where it
// was then. A layer that is removed, or whose anchor is hidden, disappears
// at once.
func (n LayerNode) Animate(opts ...anim.Option) LayerNode {
	n.animation = &layoutAnimation{opts: opts}
	return n
}

// Enter plays an entrance when the layer appears: its transition runs from 0
// to 1 with effects. A dialog can fly out of the middle of the screen, for
// example, with [fx.Fly] and [fx.Middle]. opts configure the progress, which
// defaults to that of [anim.NewValue]. The layer takes input while it
// enters, and its own [LayerNode.Transition] is not used until it is done.
//
// [Root] plays the entrance when it sees, by the layer's ID, that the layer
// was not drawn on the last frame. The layer therefore needs an ID, and
// Enter does nothing outside a Root.
//
// The layer is shown at once, without an entrance, when Root cannot follow
// the frame with another, for example because the layer's overlay was not on
// screen the frame before. The same goes for the first frame, a frame of a
// new size, and when motion is turned off with [anim.SetMotion].
func (n LayerNode) Enter(opts []anim.Option, effects ...fx.Effect) LayerNode {
	n.enter = &layerMotion{opts: opts, effects: effects}
	return n
}

// Exit plays an exit after the layer is no longer drawn: its transition runs
// back from 1 to 0 with effects. A dialog can fly back to where it came
// from, for example, by playing the effects of [LayerNode.Enter] backward.
// opts configure the progress, as for Enter.
//
// The exiting layer shows what it last showed, where it last was, and in the
// same place among its overlay's layers. Its child is not drawn again, so a
// component in it may be gone too. Its backdrop and shadow follow the
// progress. It takes no input: it is not in the [Frame], and what is beneath
// it gets mouse events at once.
//
// Like Enter, Exit needs an ID and a [Root], which notices that the layer is
// gone. The layer exits only while its overlay is still on screen, at the
// same place in the tree or with the same ID. If a layer with the same ID is
// drawn again, it enters from the point its exit had reached. A layer that
// goes away while its [LayerNode.Presence] is hiding it does not exit a
// second time.
func (n LayerNode) Exit(opts []anim.Option, effects ...fx.Effect) LayerNode {
	n.exit = &layerMotion{opts: opts, effects: effects}
	return n
}

// MoveWith makes [LayerNode.Animate] move the layer with effects instead of
// gliding, as [SlotNode.MoveWith] does for a slot. The layer snaps to its
// new place, and effects draw it on its way there from its old one, over the
// layers before it. It does nothing without Animate.
func (n LayerNode) MoveWith(effects ...fx.Effect) LayerNode {
	n.moves = effects
	return n
}

// arrangeLayer places box i, a layer of an overlay that is laid out in r.
func (e *engine) arrangeLayer(i int, r image.Rectangle) {
	n, _ := e.boxes[i].child.(LayerNode)
	if n.float {
		r = e.area
	}
	area := r.Inset(n.margin)
	kid := e.firstKid(i)

	// The components in the layer see the side the layer goes on. Until it
	// is known whether the layer fits there, that is the side asked for.
	defer func(side Direction) { e.side = side }(e.side)
	e.side = 0
	var target image.Rectangle
	if n.side != 0 {
		var ok bool
		if target, ok = e.anchorOf(n); !ok {
			e.boxes[i].hidden = true
			return
		}
		e.side = n.side
	}

	built := len(e.boxes)
	w, h := e.layerSize(n, kid, Size{W: area.Dx(), H: area.Dy()}, target)
	var at image.Point
	if n.side != 0 {
		asked, off, align := e.side, image.Pt(n.offsetX, n.offsetY), n.along.anchor()
		var (
			side Direction
			room image.Point
		)
		at, side, room = anchor.Place(target, area, image.Pt(w, h), asked, off, align)
		e.side = side
		rebuild := side != asked && len(e.boxes) > built
		if rebuild {
			// Measuring may have built components, and they may have built
			// themselves for the side asked for. Build the layer's child
			// again for the side it goes on, and place it there at its new
			// size. The boxes built before stay in the arena, unreachable
			// and never arranged, like those of a component built for a
			// space it didn't get.
			kid = e.build(n.child, i, 0)
			b := &e.boxes[i]
			b.kidsOff, b.kidsLen = len(e.kids), 1
			e.kids = append(e.kids, kid)
		}
		if rebuild || w > room.X || h > room.Y {
			// Measure again in the room the layer has, so that its content,
			// such as a list, can show less of itself and scroll instead of
			// being cut.
			w, h = e.layerSize(n, kid, Size{W: room.X, H: room.Y}, target)
			at = anchor.On(target, area, image.Pt(w, h), asked, side, off, align)
		}
	} else {
		at = area.Min.Add(image.Pt(n.x.offset(w, area.Dx())+n.offsetX, n.y.offset(h, area.Dy())+n.offsetY))
	}

	lr := image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}
	if e.motion != nil && !n.id.IsZero() && n.animation != nil {
		lr = e.animate(i, n.id, n.animation, n.moves, lr)
		defer func(at image.Point) { e.moved = at }(e.moved)
		e.moved = lr.Min
	}
	e.boxes[i].rect = lr
	if n.arrow != (Arrow{}) && n.side != 0 {
		e.placeArrow(i, n.arrow, lr, target)
	}
	if e.presence != nil && n.exit != nil {
		e.presence.placed(n.id, lr.Sub(r.Min))
	}
	e.arrange(kid, lr)
}

// anchor returns a as the alignment of a layer along the side of its node.
// Stretch lines up like Start.
func (a Align) anchor() anchor.Align {
	switch a {
	case Center:
		return anchor.Center
	case End:
		return anchor.End
	case Stretch, Start:
	}
	return anchor.Start
}

// layerSize returns the size of layer n, whose child is box kid, within
// avail. An axis that is fitted to the child is measured with the other axis
// at the layer's size, as the child will be drawn. Content that wraps in a
// layer of fixed width therefore gets the height it wraps to. A layer
// anchored with [Stretch] to the side of target is at least as long as that
// side. No layer is bigger than its [LayerNode.Max].
func (e *engine) layerSize(n LayerNode, kid int, avail Size, target image.Rectangle) (w, h int) {
	if n.maxW > 0 {
		avail.W = min(avail.W, n.maxW)
	}
	if n.maxH > 0 {
		avail.H = min(avail.H, n.maxH)
	}
	w, h = min(max(n.w, 0), avail.W), min(max(n.h, 0), avail.H)
	if n.side != 0 && n.along == Stretch {
		// Make the layer at least as long as the side, starting from its
		// natural length. When it gets exactly that length, this measure
		// also gives the other axis, which saves measuring again at the
		// same size.
		switch dx, dy := n.side.Vector(); {
		case dx == 0 && w == 0:
			s := e.measure(kid, Size{W: avail.W, H: cmp.Or(h, avail.H)})
			w = min(max(s.W, target.Dx()), avail.W)
			if w == s.W && h == 0 {
				h = s.H
			}
		case dy == 0 && h == 0:
			s := e.measure(kid, Size{W: cmp.Or(w, avail.W), H: avail.H})
			h = min(max(s.H, target.Dy()), avail.H)
			if h == s.H && w == 0 {
				w = s.W
			}
		}
	}
	if w == 0 || h == 0 {
		s := e.measure(kid, Size{W: cmp.Or(w, avail.W), H: cmp.Or(h, avail.H)})
		w, h = cmp.Or(w, s.W), cmp.Or(h, s.H)
	}
	return w, h
}

// placeArrow records arrow a of layer box i, for paintArrow to draw. The
// layer is at lr, against e.side of target. The glyph goes on the edge
// facing target, and the stem in the gap between them. When a is drawn
// outside the layer, the glyph goes in the gap too.
func (e *engine) placeArrow(i int, a Arrow, lr, target image.Rectangle) {
	g := a.glyph(e.side)
	at, ok := anchor.Arrow(lr, target, e.side)
	if g == "" || !ok {
		return
	}
	stem := anchor.Stem(at, target, e.side)
	la := layerArrow{box: i, at: at, glyph: g, stem: stem, stemGlyph: a.stem(e.side)}
	if a.Outside && !stem.Empty() {
		la.glyph, la.tip, la.tipGlyph = "", anchor.Tip(stem, e.side), g
	}
	e.arrows = append(e.arrows, la)
}

// layerArrow is the [Arrow] of the layer in box, as placed. glyph is drawn
// in the cell at, on the layer's edge facing its node. stemGlyph is drawn in
// the cells of stem, between the edge and the node. For an arrow drawn
// outside the layer, glyph is empty, and tipGlyph is drawn at tip, the cell
// of the stem next to the node.
type layerArrow struct {
	box       int
	at        image.Point
	glyph     string
	stem      image.Rectangle
	stemGlyph string
	tip       image.Point
	tipGlyph  string
}

// anchorOf returns the rectangle that layer n is anchored to, and whether it
// is on screen. The rectangle is the layer's node, or the part of the node
// given to [LayerNode.AnchorIn], in which case that part must be in sight.
func (e *engine) anchorOf(n LayerNode) (image.Rectangle, bool) {
	i, vis := e.shown(n.anchor)
	if i < 0 {
		return image.Rectangle{}, false
	}
	r := e.boxes[i].rect
	if !n.in {
		return r, true
	}
	r = n.within.Add(r.Min)
	if r.Empty() {
		return r, r.Min.In(vis)
	}
	return r, r.Overlaps(vis)
}

// shown returns the index of the box with ID id and the part of the box that
// is on screen. The index is -1 when no part is on screen, or when id is
// empty, because no box has the empty ID.
func (e *engine) shown(id ID) (int, image.Rectangle) {
	if id.IsZero() {
		return -1, image.Rectangle{}
	}
	for i := range e.boxes {
		b := &e.boxes[i]
		if b.meta.id != id || b.hidden {
			continue
		}
		// A layer that floats is clipped to the screen, not to what it is in.
		vis := b.rect.Intersect(e.area)
		for p := i; !vis.Empty() && !e.boxes[p].float && e.boxes[p].parent >= 0; {
			p = e.boxes[p].parent
			vis = vis.Intersect(e.boxes[p].rect)
		}
		if !vis.Empty() {
			return i, vis
		}
	}
	return -1, image.Rectangle{}
}

// deferredFloat is a layer that floats and waits for its container to
// be painted. box is the layer, and parent is its nearest ancestor with
// an entry.
type deferredFloat struct {
	box, parent int
}

// paintFloats paints the floating layers found since index mark, once their
// container is painted. The container is the layer, or the base of the
// overlay, that their overlay is in, or the whole tree. Each is painted
// against the whole screen, over the rest of the container, and under what
// is painted after the container, such as later layers.
//
// While an effect pass is open, the floats wait until the container of the
// pass is painted. Otherwise they would be cut off at the edges of the
// pass's cells and moved by its effects.
func (r *renderer) paintFloats(mark int) {
	if r.open > 0 {
		return
	}
	// Painting a layer also paints the floats inside it and removes them
	// from r.floats, which is then as it was before.
	for k := mark; k < len(r.floats); k++ {
		f := r.floats[k]
		r.paintLayer(f.box, r.area, f.parent)
	}
	r.floats = r.floats[:mark]
}

func (r *renderer) paintLayer(i int, clip image.Rectangle, parent int) {
	b := &r.boxes[i]
	if b.hidden || b.rect.Empty() {
		return
	}
	defer r.paintFloats(len(r.floats))
	n, _ := b.child.(LayerNode)
	if n.leaving {
		r.marked = true // the cells kept may have marks of solid
		// The terminal draws its pictures, which can't leave with it.
		r.leaving++
		defer func() { r.leaving-- }()
	}
	if len(n.backdrop) > 0 {
		r.ops = append(r.ops, op{kind: opEffects, rect: clip, viewport: clip, t: n.t, effects: r.snapshot(n.backdrop)})
	}
	if len(n.shadow) > 0 {
		// An opaque layer hides its own shadow. If the shadow were drawn
		// under the layer, it would show through the layer's cells that have
		// no background.
		shadow, effects := b.rect.Add(image.Pt(n.shadowX, n.shadowY)).Intersect(clip), r.snapshot(n.shadow)
		parts := [4]image.Rectangle{shadow}
		if !n.clear {
			parts = outside(shadow, b.rect)
		}
		for _, part := range parts {
			if !part.Empty() {
				r.ops = append(r.ops, op{kind: opEffects, rect: part, viewport: clip, t: n.t, effects: effects})
			}
		}
	}
	from := len(r.entries)
	if r.hasEntry(b) {
		// A layer with effects may move, so placeEntries clips it after
		// the move.
		vis := b.rect.Intersect(clip)
		if len(n.effects) > 0 {
			vis = b.rect
		}
		parent = r.addEntry(i, vis, clip, parent)
	}

	// A layer is opaque. Whatever its child does not draw, such as a Space,
	// is blank instead of showing the base through. Cells drawn for effects
	// start out blank; otherwise the layer's rect is blanked first. Either
	// way, cells without a background keep the one beneath, as everywhere
	// else, so a layer looks the same moving and still.
	//
	// A layer moving with effects is drawn into separate cells, in its place
	// among the layers. A slot, by contrast, waits for the rest of its
	// container. The layer's cells are drawn whole, even where its
	// destination is out of sight, because its effects draw it on its way
	// from its old place, which may be in sight.
	push, area := -1, clip
	if b.moving {
		push, area = r.beginTravel(b, clip), clip.Union(b.rect)
	}
	effects := n.effects
	if n.clear {
		// Hide the blank cells before the layer's own effects, so that an
		// effect such as a fade leaves them alone instead of filling them
		// in. Hide them again after, for cells that an effect drew blank.
		if len(effects) > 0 {
			effects = slices.Concat([]fx.Effect{cutout{}}, effects, []fx.Effect{cutout{}})
		} else {
			effects = []fx.Effect{cutout{}}
		}
		r.marking++
	}
	if len(effects) > 0 {
		r.paintEffects(r.firstKid(i), b.rect, area, n.t, effects, parent, from)
	} else {
		r.ops = append(r.ops, op{kind: opClear, rect: b.rect.Intersect(area)})
		mark := len(r.moves)
		r.paint(r.firstKid(i), b.rect.Intersect(area), parent)
		r.paintMoves(mark)
	}
	if n.clear {
		r.marking--
	}
	if r.selected(b) {
		r.paintSelection(i, area)
	}
	if b.moving {
		r.popEffects(b.rect, clip, b.from, b.moveT, n.moves, push, from)
	}
	if n.arrow != (Arrow{}) && n.t >= 1 && !b.moving {
		r.paintArrow(i, clip)
	}
}

// paintArrow draws the arrow of layer box i, if it has one, inside clip,
// after the layer itself is drawn. The glyph goes on the layer's edge, and
// the stem and tip across the gap to the node. The arrow is drawn only while
// the layer is still, not while it enters, leaves, or moves with effects, so
// it never shows apart from the layer.
func (r *renderer) paintArrow(i int, clip image.Rectangle) {
	for k := len(r.arrows) - 1; k >= 0; k-- {
		a := &r.arrows[k]
		if a.box != i {
			continue
		}
		if !a.at.In(clip) {
			return
		}
		rect := a.stem.Union(image.Rectangle{Min: a.at, Max: a.at.Add(image.Pt(1, 1))}).Intersect(clip)
		st := arrowCells{glyph: a.glyph, at: a.at.Sub(rect.Min), stem: a.stemGlyph, tip: a.tip.Sub(rect.Min), tipGlyph: a.tipGlyph}
		r.ops = append(r.ops, op{kind: opEffects, rect: rect, viewport: clip, t: 1, effects: r.snapshot([]fx.Effect{st})})
		return
	}
}

// arrowCells is an effect that draws a layer's arrow in the cells it is
// given. Each glyph is one cell wide, and an empty one draws nothing. glyph
// replaces the content of the edge cell at, keeping its style. tipGlyph is
// drawn at tip, and stem in every other cell, over what is there. Both take
// the color of the edge cell and keep each cell's background. Cells of wide
// glyphs are left alone.
type arrowCells struct {
	glyph    string
	at       image.Point
	stem     string
	tip      image.Point
	tipGlyph string
}

// Apply implements [fx.Effect].
func (a arrowCells) Apply(s *canvas.Surface, _ float64) {
	reach := s.Reach()
	edge := s.Cell(reach.Min.X+a.at.X, reach.Min.Y+a.at.Y)
	if edge == nil {
		return
	}
	if a.glyph != "" && edge.Width == 1 {
		edge.Content = a.glyph
	}
	fg, tip := edge.Style.Fg, reach.Min.Add(a.tip)
	for y := reach.Min.Y; y < reach.Max.Y; y++ {
		for x := reach.Min.X; x < reach.Max.X; x++ {
			g := a.stem
			if a.tipGlyph != "" && image.Pt(x, y) == tip {
				g = a.tipGlyph
			}
			if c := s.Cell(x, y); c != nil && c != edge && c.Width == 1 && g != "" {
				c.Content, c.Style = g, uv.Style{Fg: fg, Bg: c.Style.Bg}
			}
		}
	}
}

// outside returns the parts of s that are outside r: above it, below it,
// left of it, and right of it. Some of them may be empty.
func outside(s, r image.Rectangle) [4]image.Rectangle {
	in := s.Intersect(r)
	if in.Empty() {
		return [4]image.Rectangle{s}
	}
	return [4]image.Rectangle{
		{Min: s.Min, Max: image.Pt(s.Max.X, in.Min.Y)},
		{Min: image.Pt(s.Min.X, in.Max.Y), Max: s.Max},
		{Min: image.Pt(s.Min.X, in.Min.Y), Max: image.Pt(in.Min.X, in.Max.Y)},
		{Min: image.Pt(in.Max.X, in.Min.Y), Max: image.Pt(s.Max.X, in.Max.Y)},
	}
}

// cutout hides the blank cells of a transparent layer, so that what
// is beneath shows through them. It leaves those that [solid] marked. It runs
// before and after the layer's own effects.
type cutout struct{}

// Apply implements [fx.Effect].
func (cutout) Apply(s *canvas.Surface, _ float64) {
	r := s.Reach()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := s.Cell(x, y)
			switch {
			case c == nil:
			case strings.HasPrefix(c.Link.Params, solidMark):
			case strings.HasPrefix(c.Link.Params, markPrefix): // a picture is there
			case blankCell(c):
				s.Hide(x, y)
			}
		}
	}
}

// solid marks the cells of a [BoxNode.Opaque] box in a transparent layer, so
// that [cutout] doesn't hide those that are blank, or in a box in reverse video,
// so that [reversed] leaves them alone. The mark is in the cells, rather than
// kept by where they are, because the box may move on its way to the layer, such
// as in a [Transition]. It is in their link, because effects carry a cell's link
// along with it but don't otherwise read it. [unsolid] removes the marks once the
// whole frame is drawn.
type solid struct{}

// solidMark starts the link params of a cell that [solid] marked. Params that
// come from a string can't hold a NUL.
const solidMark = "\x00solid\x00"

// Apply implements [fx.Effect].
func (solid) Apply(s *canvas.Surface, _ float64) {
	for _, c := range s.Cells() {
		if !strings.HasPrefix(c.Link.Params, solidMark) {
			c.Link.Params = solidMark + c.Link.Params
		}
	}
}

// unsolid removes the marks of [solid].
type unsolid struct{}

// Apply implements [fx.Effect].
func (unsolid) Apply(s *canvas.Surface, _ float64) {
	for _, c := range s.Cells() {
		c.Link.Params = strings.TrimPrefix(c.Link.Params, solidMark)
	}
}

// layerPresence tracks how far a layer with [LayerNode.Enter] or
// [LayerNode.Exit] has entered or exited. It is kept by the layer's ID from
// frame to frame.
type layerPresence struct {
	p anim.Value
	// last is the layer as it was last declared. kept is what it last
	// showed, and at is where, in its overlay, or on the screen for one that
	// floats. They are used to draw the layer as it exits, because its
	// content may not be able to draw once the layer is gone.
	last LayerNode
	kept *canvas.Canvas
	at   image.Rectangle
	// overlay is the path of the overlay the layer is in, and index is the
	// layer's position among the overlay's layers.
	overlay uint64
	index   int
	exiting bool
	// live is whether the layer was drawn this frame as declared, and
	// wasLive whether it was on the last frame. seen is whether the layer
	// was drawn this frame at all, live or exiting.
	live, wasLive, seen bool
}

// layerPresences tracks the layers that enter or exit, by ID, from frame to
// frame, for a [Root].
type layerPresences struct {
	now    func() time.Time
	method ansi.Method
	m      map[ID]*layerPresence
	at     time.Time
	size   image.Point
	snap   bool
	// follow is whether another frame is already on its way after this one,
	// so that a layer can start entering or exiting.
	follow bool
	// running is whether a layer is still entering or exiting. overlays is
	// whether an overlay was drawn, in which case a layer could appear in it
	// on the next frame.
	running, overlays bool
}

func newLayerPresences(now func() time.Time, method ansi.Method) *layerPresences {
	return &layerPresences{now: now, method: method, m: make(map[ID]*layerPresence)}
}

// setMethod changes how the layers kept to exit measure their text. Those that
// are exiting now were drawn with another method, so they disappear at once.
func (ps *layerPresences) setMethod(method ansi.Method) {
	ps.method = method
	for id, s := range ps.m {
		if s.exiting {
			delete(ps.m, id)
			continue
		}
		s.kept, s.live = nil, false // it can't exit until it's drawn again
	}
}

// armed reports whether a layer could enter or exit on the next frame. If
// so, [Root] makes a frame follow it.
func (ps *layerPresences) armed() bool { return ps.overlays || len(ps.m) > 0 }

// begin starts a frame laid out in w×h. When the size differs from the
// last frame's, layers appear and disappear at once instead of entering
// or exiting.
func (ps *layerPresences) begin(w, h int) {
	size := image.Pt(w, h)
	ps.snap, ps.size = size != ps.size, size
	ps.at, ps.running, ps.overlays = time.Time{}, false, false
	for _, s := range ps.m {
		s.wasLive, s.live, s.seen = s.live, false, false
	}
}

// end forgets the layers not drawn this frame.
func (ps *layerPresences) end() {
	for id, s := range ps.m {
		if !s.seen {
			delete(ps.m, id)
		}
	}
}

// clock returns the time of the frame. It reads the clock once per frame,
// when the first layer that enters or exits is drawn.
func (ps *layerPresences) clock() time.Time {
	if ps.at.IsZero() {
		ps.at = ps.now()
	}
	return ps.at
}

// still reports whether layers appear and disappear at once this frame.
func (ps *layerPresences) still() bool { return ps.snap || !ps.follow || !anim.Animates() }

// present returns the layers to draw this frame for the overlay at path.
// These are the declared layers, each drawn as far in as it has entered, and
// the exiting layers, inserted where they were.
func (ps *layerPresences) present(path uint64, layers []LayerNode) []LayerNode {
	ps.overlays = true
	var out []LayerNode
	for i := range layers {
		n := &layers[i]
		if n.id.IsZero() || (n.enter == nil && n.exit == nil) || n.absent {
			continue
		}
		if out == nil {
			out = slices.Clone(layers)
		}
		out[i] = ps.live(*n, path, i)
	}
	if out == nil {
		out = layers
	}
	// Layers that were drawn last frame and are gone now start exiting.
	// Exiting layers are drawn where they were, in the order they were in.
	var exits []*layerPresence
	for id, s := range ps.m {
		if s.overlay != path || s.live {
			continue
		}
		if !s.exiting && !ps.startExit(s) {
			continue
		}
		if done := !ps.advance(s); done && s.p.Float() <= 0 {
			delete(ps.m, id)
			continue
		}
		s.seen = true
		exits = append(exits, s)
	}
	if len(exits) == 0 {
		return out
	}
	slices.SortFunc(exits, func(a, b *layerPresence) int { return a.index - b.index })
	out = slices.Clone(out)
	for _, s := range exits {
		out = slices.Insert(out, min(s.index, len(out)), s.ghost())
	}
	return out
}

// ghost returns the exiting layer of s to draw: what the layer last showed,
// where it was, with its backdrop and shadow. It takes no input.
func (s *layerPresence) ghost() LayerNode {
	l := s.last
	n := Layer(Drawable(keptCells{s.kept})).Place(s.at)
	n.float, n.backdrop, n.shadowX, n.shadowY, n.shadow, n.clear = l.float, l.backdrop, l.shadowX, l.shadowY, l.shadow, l.clear
	n = n.Transition(s.p.Float(), l.exit.effects...)
	n.leaving = true
	return n
}

// placed records where the layer with ID id was laid out this frame, so that
// it can exit from there. r is in the layer's overlay, or on the screen for
// one that floats.
func (ps *layerPresences) placed(id ID, r image.Rectangle) {
	if s := ps.m[id]; s != nil && s.live {
		s.at = r
	}
}

// live records that layer n, at index i of the overlay at path, is drawn
// this frame. It returns the layer with its transition set to how far it
// has entered.
func (ps *layerPresences) live(n LayerNode, path uint64, i int) LayerNode {
	s := ps.m[n.id]
	switch {
	case s == nil:
		s = &layerPresence{p: anim.NewValue(1)}
		ps.m[n.id] = s
		if n.enter != nil && !ps.still() {
			s.p = anim.NewValue(0, n.enter.opts...)
			s.p.SetTarget(1, ps.clock())
		}
	case s.exiting:
		// Drawn again while exiting, the layer comes back from as far as its
		// exit went.
		s.exiting = false
		s.p = anim.NewValue(s.p.Float(), enterOpts(n)...)
		if n.enter == nil || ps.still() {
			s.p.Set(1)
		} else {
			s.p.SetTarget(1, ps.clock())
		}
	}
	// s.at is set when the layer is laid out, and s.kept when the layer is
	// drawn, before the layer's own effects.
	s.live, s.seen, s.last, s.overlay, s.index, s.at = true, true, n, path, i, image.Rectangle{}
	var keep []fx.Effect
	if n.exit != nil {
		if s.kept == nil {
			s.kept = canvas.New(0, 0, ps.method)
		}
		keep = []fx.Effect{keepCells{s.kept}}
	}
	t, effects := n.t, n.effects
	if ps.advance(s) || s.p.Float() < 1 {
		t, effects = s.p.Float(), nil
		if n.enter != nil {
			effects = n.enter.effects
		} else if n.exit != nil {
			effects = n.exit.effects
		}
	}
	if keep == nil && t == n.t && len(effects) == len(n.effects) {
		return n
	}
	return n.Transition(t, slices.Concat(keep, effects)...)
}

// startExit makes the layer of s, drawn last frame and gone now, start
// exiting, and reports whether it does. The layer needs Exit, and must have
// been drawn as declared, not while its own presence was hiding it.
func (ps *layerPresences) startExit(s *layerPresence) bool {
	if !s.wasLive || s.last.exit == nil || s.last.leaving || s.at.Empty() || ps.still() {
		return false
	}
	s.exiting = true
	s.p = anim.NewValue(s.p.Float(), s.last.exit.opts...)
	s.p.SetTarget(0, ps.clock())
	return true
}

// advance moves the progress of s on to this frame, and reports whether it
// is still running. On a frame of a new size, the progress goes straight to
// its end.
func (ps *layerPresences) advance(s *layerPresence) bool {
	if !s.p.Animating() {
		return false
	}
	if ps.snap {
		s.p.Set(s.p.Target())
		return false
	}
	if s.p.Advance(ps.clock()) {
		ps.running = true
		return true
	}
	return false
}

// enterOpts returns the options of n's entrance, or those of its exit for a
// layer that has only an exit.
func enterOpts(n LayerNode) []anim.Option {
	if n.enter != nil {
		return n.enter.opts
	}
	if n.exit != nil {
		return n.exit.opts
	}
	return nil
}

// keepCells is an effect that copies the cells of a layer with an exit into
// kept. It runs as the layer is drawn, before the layer's own effects, so
// that the layer can still be drawn once it is gone.
type keepCells struct{ kept *canvas.Canvas }

// Apply implements [fx.Effect].
func (k keepCells) Apply(s *canvas.Surface, _ float64) {
	k.kept.Resize(s.Width(), s.Height())
	k.keep(s, 0)
}

// keep copies s into the rows of kept from row top on.
func (k keepCells) keep(s *canvas.Surface, top int) {
	k.kept.ClearArea(image.Rect(0, top, s.Width(), top+s.Height()))
	for y := range s.Height() {
		for x := range s.Width() {
			if c := s.Cell(x, y); c != nil && c.Width > 0 && s.Visible(x, y) {
				cell := *c
				if _, ok := markedPicture(c); ok {
					cell.Link = uv.Link{} // the picture itself isn't kept
				}
				k.kept.SetCell(x, top+y, &cell)
			}
		}
	}
}

// keptCells draws what an exiting layer last showed.
type keptCells struct{ kept *canvas.Canvas }

// Draw implements [uv.Drawable].
func (k keptCells) Draw(scr uv.Screen, area image.Rectangle) {
	for y := range min(k.kept.Height(), area.Dy()) {
		for x := range min(k.kept.Width(), area.Dx()) {
			if c := k.kept.CellAt(x, y); c != nil && c.Width > 0 {
				scr.SetCell(area.Min.X+x, area.Min.Y+y, c)
			}
		}
	}
}
