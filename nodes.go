// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

//go:generate go run ./internal/gen

import (
	"image"
	"slices"
	"strconv"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/flex"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/internal/textfit"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// sizing is the rule for a slot's size on the main axis of a row or column.
type sizing uint8

const (
	sizeAuto sizing = iota
	sizeFixed
	sizeFill
	sizePercent
)

// layoutAnimation holds the options passed to Animate, for the values that
// move a slot or layer when layout changes. Nodes keep a pointer to one,
// which is nil unless Animate was called. The options alone can't show that,
// because Animate may be called without any.
type layoutAnimation struct{ opts []anim.Option }

// SlotNode places a child in a [Row] or [Column] with a sizing rule. Build
// one with [Fixed], [Fill], [Grow], [Percent], or [Auto]. A child given to a
// row or column directly is placed as with [Auto].
//
// Outside a row, column, or [Grid], for example in a [List] item or a [Box],
// a slot's sizing rule does nothing. The slot takes the space its parent
// gives it and passes that space to its child. Auto(child) can therefore
// give any child an ID, focus, mouse handlers, or a tooltip without changing
// how the child is laid out.
type SlotNode struct {
	meta

	child     Child
	sizing    sizing
	n         int // cells for Fixed, weight for Fill, percent for Percent
	min, max  int
	collapse  int
	align     Align
	aligned   bool
	animation *layoutAnimation
	moves     []fx.Effect
}

// Fixed places child at exactly n cells on the main axis. A nil child is
// empty space, so Fixed(1, nil) is a blank line in a column. For empty space
// that grows to fill, use [Space].
func Fixed(n int, child Child) SlotNode { return SlotNode{child: child, sizing: sizeFixed, n: n} }

// Fill places child in an equal share of the space left by its siblings.
func Fill(child Child) SlotNode { return Grow(1, child) }

// Grow places child in a share of the space left by its siblings. The space
// is split between the growing children in proportion to their weights.
func Grow(weight int, child Child) SlotNode {
	return SlotNode{child: child, sizing: sizeFill, n: weight}
}

// Percent places child at p percent of its container's main axis. Like an
// [Auto] slot, it can shrink when space runs short.
func Percent(p int, child Child) SlotNode {
	return SlotNode{child: child, sizing: sizePercent, n: p}
}

// Auto places child at its natural size. When space runs short, the slot can
// shrink down to its Min, which is zero unless set.
//
// In a row, slots shrink together, in proportion to their sizes. Each keeps
// at least one cell for as long as every child can have one. After that, the
// last children are cut off.
//
// In a column, the last slot shrinks first. A column too short for its
// children therefore cuts off the last of them and none from the middle.
func Auto(child Child) SlotNode { return SlotNode{child: child} }

// Space is an empty slot that fills the space left by its siblings.
func Space() SlotNode { return Fill(nil) }

// Min sets the smallest size the slot shrinks to on the main axis.
func (n SlotNode) Min(cells int) SlotNode { n.min = cells; return n }

// Max sets the largest size the slot grows to on the main axis.
func (n SlotNode) Max(cells int) SlotNode { n.max = cells; return n }

// Collapsible lets its container drop the slot, along with the gap beside
// it, when space runs short. A row drops slots when the minimum sizes of all
// its children do not fit. A column drops them earlier, when it would
// otherwise have to cut a child below its natural size. Slots with the
// lowest priority are dropped first.
func (n SlotNode) Collapsible(priority int) SlotNode { n.collapse = max(priority, 1); return n }

// Align overrides the container's cross-axis alignment for this slot.
func (n SlotNode) Align(a Align) SlotNode { n.align, n.aligned = a, true; return n }

// Animate smoothly moves and resizes the slot when layout changes. The
// slot's child is laid out again at each intermediate size.
//
// The slot needs an ID and a [Root] that is kept between frames. Without
// either, Animate does nothing. The Root controls the clock and frame rate.
//
// Options default to those of [anim.NewValue], and are captured when the
// slot starts animating. If the slot was drawn without Animate on the last
// frame, it glides from where it was then. A slot whose size goes to zero
// animates closed, but a collapsed slot or a removed node disappears at
// once.
func (n SlotNode) Animate(opts ...anim.Option) SlotNode {
	n.animation = &layoutAnimation{opts: opts}
	return n
}

// MoveWith makes [SlotNode.Animate] move the slot with effects instead of
// gliding it. When layout changes the slot's place, the slot snaps to the
// new place, and effects are applied to its cells as its animation runs from
// 0 to 1. The effects can read where the slot was from
// [canvas.Surface.From].
//
// Effects may draw the slot's cells anywhere between the two places, over
// the rest of its container. For example, [fx.Fly] flies them across.
//
// A slot that is still gliding finishes its glide first. This happens, for
// example, when the slot was a dragged layer with the same ID. MoveWith does
// nothing without Animate.
func (n SlotNode) MoveWith(effects ...fx.Effect) SlotNode {
	n.moves = effects
	return n
}

// natural reports whether the slot starts at its child's natural size. That
// is the case for an Auto slot, and for a Percent slot in a container of
// unbounded size, which has no size to take a percentage of. A container is
// unbounded when a layout is drawn at its natural size.
func (n SlotNode) natural(avail int) bool {
	return n.sizing == sizeAuto || (n.sizing == sizePercent && avail >= unbounded)
}

// track returns the flex track for the slot, given its natural main-axis size
// and the container's main-axis size.
func (n SlotNode) track(natural, avail int) flex.Track {
	var t flex.Track
	switch {
	case n.natural(avail):
		t = flex.Auto(natural)
	case n.sizing == sizeFixed:
		t = flex.Fixed(n.n)
	case n.sizing == sizeFill:
		t = flex.Fill(n.n)
	default: // sizePercent
		t = flex.Auto(avail * n.n / 100)
	}
	t.Min = max(t.Min, n.min)
	if n.max > 0 {
		t.Max = n.max
	}
	t.Collapse = n.collapse
	return t
}

// FlexNode lays children out in a row or column. Build one with [Row] or
// [Column].
type FlexNode struct {
	meta

	children []Child
	vertical bool
	gap      int
	justify  flex.Justify
	align    Align
}

// Row lays children out left to right.
func Row(children ...Child) FlexNode { return FlexNode{children: children} }

// Column lays children out top to bottom.
func Column(children ...Child) FlexNode { return FlexNode{children: children, vertical: true} }

// Gap sets how many empty cells go between children.
func (n FlexNode) Gap(cells int) FlexNode { n.gap = cells; return n }

// Justify sets where children go on the main axis when none of them grows.
func (n FlexNode) Justify(j flex.Justify) FlexNode { n.justify = j; return n }

// Align sets where children go on the cross axis. The default is
// [Stretch].
func (n FlexNode) Align(a Align) FlexNode { n.align = a; return n }

// GridNode lays children out in equal-width columns. Build one with [Grid].
type GridNode struct {
	meta

	children         []Child
	cols, gapX, gapY int
}

// Grid lays children out in cols columns of equal width, filling one row
// after another. A cols below one means one column. A short last row keeps
// the column widths.
//
// Each row is as tall as its tallest cell. Extra height is shared equally
// between the rows. When there is too little height, the last rows are cut
// off first, as in a [Column]. A slot child sizes its content horizontally
// within its cell.
func Grid(cols int, children ...Child) GridNode {
	return GridNode{cols: max(cols, 1), children: children}
}

// Gap sets the horizontal and vertical space between cells.
func (n GridNode) Gap(x, y int) GridNode {
	n.gapX, n.gapY = max(x, 0), max(y, 0)
	return n
}

// WrapNode flows children at their natural sizes onto successive lines.
// Build one with [Wrap].
type WrapNode struct {
	meta

	children   []Child
	gapX, gapY int
}

// Wrap places children left to right, starting a new line when the next
// child does not fit. Each line is as tall as its tallest child. A child
// wider than the container gets a line of its own and is clipped. Slot
// sizing rules do not apply, so every child keeps its natural size.
func Wrap(children ...Child) WrapNode { return WrapNode{children: children} }

// Gap sets the horizontal space between children and the vertical space
// between lines.
func (n WrapNode) Gap(x, y int) WrapNode {
	n.gapX, n.gapY = max(x, 0), max(y, 0)
	return n
}

// BoxNode draws a Lip Gloss style's frame around a child: its margins,
// border, padding, and background. Build one with [Box].
type BoxNode struct {
	meta

	style    lipgloss.Style
	child    Child
	edges    []boxEdge
	borderT  float64
	borderFx []fx.Effect
	opaque   bool
}

// boxEdge is a child drawn over one side of a box's border, or over a
// [RuleNode], which has no sides and leaves side zero. The child goes
// at an end or in the middle as align says, or when exact is set, at cell at
// along the side.
type boxEdge struct {
	side  Direction
	align Align
	child Child
	at    int
	exact bool
}

// Box draws style's frame around child, which gets the space inside the
// frame. A box given less space than its frame takes is not drawn at all,
// because part of a frame would look broken.
//
// What is inside is drawn on the box's background, unless it has one of its own.
// The same goes for a box in reverse video, whose fill is its foreground color,
// or the terminal's if it has none. To keep something off that fill, put it in a
// box that is [BoxNode.Opaque].
func Box(st lipgloss.Style, child Child) BoxNode { return BoxNode{style: st, child: child} }

// MuteKeys sets whether the box keeps keys from what is in it while the focus is
// elsewhere. Without it, a node that can't take focus takes keys wherever the
// focus is, or whenever the focusable node around it has the focus (see
// [Root.Key]). Use it where many parts of a component can bind the same key, and
// only one of them should get it, such as the row under a list's cursor:
//
//	bloom.Box(st, row).MuteKeys(i != m.cursor)
//
// Muted keys aren't in [Root.Bindings], so help doesn't list them. A node in the
// box can still be focused, and then takes keys as it otherwise would. The mouse
// isn't affected.
func (n BoxNode) MuteKeys(mute bool) BoxNode { n.muted = mute; return n }

// Theme makes the components in the box draw with sc, which [Context.Theme]
// then returns to them. Pass the styles for the layer the box is filled
// with. For example, a list on a panel then shades its rows from the panel's
// color and not the page's:
//
//	panel := m.ui.Theme().On(style.Surface)
//	bloom.Box(panel.Fill().Padding(1, 2), m.list).Theme(panel)
//
// To change only part of the theme, use [BoxNode.Override].
func (n BoxNode) Theme(sc style.Scope) BoxNode {
	n.theme = sc
	return n
}

// Override makes the components in the box draw with the changes of o. They
// apply to the theme that the box would have without them, whether it comes
// from the root, a box around it, or [BoxNode.Theme]. Boxes inside each
// other therefore combine their overrides. The innermost wins where they
// change the same thing, except that tints add up. A nil o changes nothing:
//
//	var prod = style.NewOverride(style.WithTone(style.Primary, style.Danger))
//
//	bloom.Box(lipgloss.NewStyle(), server).Override(prod)
//
// The box's own style is not changed. Give the box an empty style, and let a
// component in it draw the frame with [Context.Theme].
//
// A box inside that is given [BoxNode.Theme] replaces the whole theme,
// including o. To keep o there, start from [Context.Theme], as in
// ctx.Theme().On(style.Raised), and not from the root's theme.
func (n BoxNode) Override(o *style.Override) BoxNode {
	n.override = o
	return n
}

// Edge draws child over side of the box's border, without taking space from
// what is inside the box. Use it, for example, for a title or a counter on
// the top border, or a [Scrollbar] on the right one.
//
// side is [Top], [Bottom], [Left], or [Right]. A corner, or a side without a
// border, shows nothing. On the top and bottom, children are one row tall
// and kept a cell away from the corners. On the left and right, they are one
// column wide, and a [Text] runs down the side, one character to a row.
//
// align sets where the child goes along the side:
//
//   - Children at [Start] and [End] are placed from that end inward, in the
//     order given.
//   - Children at [Center] share the middle of the space left by the others.
//   - A [Stretch] child takes all of the space left.
//
// Children are kept one cell apart. A child is given no more room than is
// left, and is not shown when there is none.
func (n BoxNode) Edge(side Direction, align Align, child Child) BoxNode {
	return n.edge(boxEdge{side: side, align: align, child: child})
}

// EdgeAt draws child over side of the box's border, starting at cell at
// along the side. Use it to join lines drawn inside the box to its border,
// for example with a ┬ where a column separator meets the top, or with a ├
// in place of a corner where boxes stack.
//
// at is counted from the top or left end of the side, where 0 is the corner.
// A negative at is counted back from the other end, where -1 is the far
// corner. A cell outside the side, or a side without a border, shows
// nothing.
//
// The child is given the room from at to the end of the side. It is one row
// tall on the top and bottom, and one column wide on the left and right,
// where a [Text] runs down the side as with [BoxNode.Edge].
//
// Children placed with EdgeAt take no room from those placed with Edge. Both
// are drawn in the order given, so a later child is drawn over an earlier
// one.
func (n BoxNode) EdgeAt(side Direction, at int, child Child) BoxNode {
	return n.edge(boxEdge{side: side, child: child, at: at, exact: true})
}

// edge adds e to the box's edges. It turns a Text on the left or right side
// so that it runs down the side.
func (n BoxNode) edge(e boxEdge) BoxNode {
	if e.side == Left || e.side == Right {
		e.child = stacked(e.child)
	}
	n.edges = withEdge(n.edges, e)
	return n
}

// withEdge returns edges with e added, unless it has no child. The children
// of edges are not changed.
func withEdge(edges []boxEdge, e boxEdge) []boxEdge {
	if e.child == nil || absent(e.child) {
		return edges
	}
	return append(slices.Clip(edges), e)
}

// stacked returns c for a line that runs down. A [Text] then has one
// character to a row.
func stacked(c Child) Child {
	if t, ok := c.(TextNode); ok {
		t.s, t.truncate = textfit.Stack(t.s), false
		return t
	}
	return c
}

// BorderFx applies effects to the box's frame for progress t. The frame is
// the border, padding, and background, without what is inside the box or on
// its edges. The effects of package [fx] made for borders, for example
// [fx.Chase], change only the border's cells. Effects that move cells do not
// move the frame.
func (n BoxNode) BorderFx(t float64, effects ...fx.Effect) BoxNode {
	n.borderT, n.borderFx = t, effects
	return n
}

// Opaque makes the box cover what is beneath a layer that is
// [LayerNode.Transparent], in its blank cells too. The page then shows around
// and between the boxes in the layer, but not through them, even if they have
// no background. As in any other layer, a cell without a background keeps the
// one beneath. The box's margins stay transparent. So do the blank cells of a
// layer drawn over the box, inside the transparent one, unless that layer is
// transparent too.
//
// Opaque also keeps the fill of a box in reverse video from what is in this box,
// for example a button that stands out from the fill by not being reversed. A
// fill with a background color is still kept, as in any other box.
//
// Elsewhere it changes nothing.
func (n BoxNode) Opaque() BoxNode { n.opaque = true; return n }

// bordered returns the part of r inside the box's margins, where r is the
// rectangle the box was given. The outer cells of the result are the box's
// border.
func (n BoxNode) bordered(r image.Rectangle) image.Rectangle {
	s := n.style
	return image.Rect(r.Min.X+s.GetMarginLeft(), r.Min.Y+s.GetMarginTop(),
		r.Max.X-s.GetMarginRight(), r.Max.Y-s.GetMarginBottom()).Intersect(r)
}

// frame is the number of cells a Lip Gloss style's frame takes on each side.
type frame struct {
	l, t, r, b     int // margins, border, and padding on each side
	mx, my         int // margins alone, across and down
	bl, bt, br, bb int // the border alone on each side
}

// frameOf returns the cells style's frame takes. Lip Gloss works out border
// sizes from the border's glyphs on every call, so the layout keeps the
// result for each box.
func frameOf(s lipgloss.Style) frame {
	f := frame{
		mx: s.GetHorizontalMargins(), my: s.GetVerticalMargins(),
		bl: s.GetBorderLeftSize(), bt: s.GetBorderTopSize(),
		br: s.GetBorderRightSize(), bb: s.GetBorderBottomSize(),
	}
	f.l = s.GetMarginLeft() + f.bl + s.GetPaddingLeft()
	f.t = s.GetMarginTop() + f.bt + s.GetPaddingTop()
	f.r = s.GetMarginRight() + f.br + s.GetPaddingRight()
	f.b = s.GetMarginBottom() + f.bb + s.GetPaddingBottom()
	return f
}

// Centered places child at its natural size in the middle of the space it is
// given.
func Centered(child Child) CenterNode { return CenterNode{child: child} }

// CenterNode places a child in the middle of its space. Build one with
// [Centered].
type CenterNode struct {
	meta

	child Child
}

// ScrollNode shows part of a child that is bigger than the space the scroll
// is given. Build one with [Scroll].
type ScrollNode struct {
	meta

	child      Child
	x, y       int
	horizontal bool
}

// Scroll gives child as much height as it wants and shows it from row
// offset, clipped to the space the scroll is given.
//
// The child is measured and drawn whole. A component with content far larger
// than the screen, for example a long log, should draw only the visible part
// itself instead.
//
// The focus can also move to nodes in the child that are scrolled out of
// sight. Use [Frame.Reveal] to find the offset that shows such a node.
func Scroll(child Child, offset int) ScrollNode {
	return ScrollNode{child: child, y: max(offset, 0)}
}

// X makes the child scroll sideways too, and shows it from column offset.
// The child then gets as much width as it wants, which suits lines that
// should not wrap. Without X, the child gets the scroll's width.
func (n ScrollNode) X(offset int) ScrollNode {
	n.x, n.horizontal = max(offset, 0), true
	return n
}

// content returns the space to measure the child in, for a scroll w cells
// wide. The height is unbounded, and so is the width when the scroll scrolls
// sideways.
func (n ScrollNode) content(w int) Size {
	if n.horizontal {
		w = unbounded
	}
	return Size{W: w, H: unbounded}
}

// Transition draws child with effects applied to its cells for progress t. t
// is 0 when the child starts to enter, and 1 when it is fully shown. See
// [fx.Effect].
func Transition(t float64, child Child, effects ...fx.Effect) TransitionNode {
	return TransitionNode{child: child, t: t, effects: effects}
}

// TransitionNode draws a child with effects. Build one with [Transition] or
// [Present].
type TransitionNode struct {
	meta

	child   Child
	t       float64
	effects []fx.Effect
	leaving bool // animating out of a Presence, so it takes no input
}

// Present draws child with p's progress while p is visible. While p is
// hidden, the child is absent: it takes neither space nor a gap in its
// container.
//
// While p animates out, the child is still drawn but takes no input. Its
// mouse handlers do not run, and its nodes cannot be focused, selected, or
// show tooltips.
func Present(p anim.Presence, child Child, effects ...fx.Effect) TransitionNode {
	if !p.Visible() {
		return TransitionNode{child: absentNode{}}
	}
	n := Transition(p.Progress(), child, effects...)
	n.leaving = !p.Shown()
	return n
}

type absentNode struct{}

func (n absentNode) Layout(Context) Child { return n }

// absent reports whether c is a hidden child that takes no space, or a slot
// or other single-child wrapper around one. An empty slot is not absent,
// because it still takes space.
func absent(c Child) bool {
	switch n := c.(type) {
	case absentNode:
		return true
	case SlotNode:
		return absent(n.child)
	case TransitionNode:
		return absent(n.child)
	case CenterNode:
		return absent(n.child)
	case ScrollNode:
		return absent(n.child)
	case LayerNode:
		return n.absent
	}
	return false
}

// DrawableNode draws a [uv.Drawable] onto the node's cells. Build one with
// [Drawable].
type DrawableNode struct {
	meta

	d      uv.Drawable
	cursor *tea.Cursor
}

// Drawable returns a node that draws d directly onto the node's cells,
// clipped to them. Its natural size is zero unless d implements [Measurer].
//
// d could draw other cells each time, so its rows are drawn again in every
// frame. If d implements [Incremental], only those that changed are.
func Drawable(d uv.Drawable) DrawableNode { return DrawableNode{d: d} }

// Incremental is implemented by a [uv.Drawable] that can tell what changed
// since the last frame, so that only that is drawn again. It is checked on the
// drawable of a [Drawable].
//
// Changed returns the part of area in which the drawable may draw other cells
// than prev did, which is the drawable that was in its place in the last
// frame. It returns an empty rectangle if they draw the same. It must return
// area if prev is something else, or if it can't tell. area is the one that
// Draw gets, and has the same size as in the last frame.
//
// A drawable that is a plain value with all that its cells depend on can be
// compared:
//
//	func (m meter) Changed(prev uv.Drawable, area uv.Rectangle) uv.Rectangle {
//		if prev == uv.Drawable(m) {
//			return uv.Rectangle{}
//		}
//		return area
//	}
//
// One that points to something that is changed in place can't, as prev points
// to the same. Give it a number that goes up with each change, and compare
// those.
//
// A change that isn't reported stays off the screen until something else has
// those rows drawn again. Draw may be called for rows that didn't change, and
// only for some of them. The screen it gets tells which are wanted with its
// Visible method (see [bloomfx.dev/bloom/canvas.Canvas.Screen]).
type Incremental interface {
	uv.Drawable
	Changed(prev uv.Drawable, area uv.Rectangle) uv.Rectangle
}

// Viewer is a component drawn from a string, for example a Bubbles
// component. Place one in a layout with [View].
type Viewer interface {
	View() string
}

// ViewNode draws a [Viewer] from its View string. Build one with [View].
type ViewNode struct {
	v Viewer
}

// View returns a node that draws v, for example a Bubbles component, from
// its View string. The string is requested at most once a frame, and only
// when the node is measured or drawn. The node is as big as the string,
// clipped to the space it is given, and its lines are not wrapped.
//
// Pass a pointer to a component kept in a model, for example &m.input, so
// that the component is not copied each frame.
//
// A v that is also a [Child] is still drawn from its View string, so a
// component's Layout can return a View of the component itself. To have such
// a component laid out instead, place it directly.
//
// v is checked for the interfaces that a component drawing its own cells can
// implement: [Measurer], [TextSource], [TextMap], and [Editable].
//
// The string is drawn as it is. It may hold commands that are written to the
// terminal instead of drawn, for example images. [Text] and [Viewport] drop
// such commands unless they are trusted, but View does not. A component that
// shows text from outside the program, for example from a file, should clean
// it with [bloomfx.dev/bloom/canvas.Sanitize] first.
func View(v Viewer) ViewNode { return ViewNode{v: v} }

// Layout implements [Child], returning the node itself.
func (n ViewNode) Layout(Context) Child { return n }

// MinSizeNode draws its child only when it is given at least a minimum size.
// Otherwise it draws a note saying that the space is too small. Build one
// with [MinSize].
type MinSizeNode struct {
	meta

	child Child
	min   Size
}

// MinSize draws child when it is given at least w×h cells. In a smaller
// space, it draws a note in the middle saying that the window is too small
// and what size it needs, for example "window too small, min 80x24". The
// note is only "window too small" where the rest does not fit. It is faded
// toward the terminal's background. A w or h of zero or less has no minimum
// on that axis.
//
// Use it around the root of a model's layout, for an application that cannot
// be used below some size:
//
//	func (m *model) View() tea.View {
//		return m.ui.View(bloom.MinSize(80, 24, m.layout()))
//	}
//
// When the child fits, the node's natural size is at least w×h. The node
// therefore gets its minimum in a slot sized by its content, and when it is
// drawn at its natural height, as [Root.Render] does for a height of zero.
//
// While the note is drawn, the child is not laid out, so its nodes are not
// in the frame. Their mouse handlers do not run, and [Focus] skips them.
// Keys still reach the model, which can compare its own size with the
// minimum to ignore them.
func MinSize(w, h int, child Child) MinSizeNode {
	return MinSizeNode{child: child, min: Size{W: max(w, 0), H: max(h, 0)}}
}

// Layout implements [Child], returning the child, or the note when the space
// is too small. While the child fits, only the sizes with a minimum are
// read, so the child is laid out again only when one of those changes.
func (n MinSizeNode) Layout(ctx Context) Child {
	var size Size
	if n.min.W > 0 {
		size.W = ctx.Width()
	}
	if n.min.H > 0 {
		size.H = ctx.Height()
	}
	if !n.tooSmall(size) {
		return n.child
	}
	return Centered(Transition(1, Text(n.note(ctx.Width())).Truncate(), tooSmallFade))
}

// tooSmall reports whether size is below the minimum on either axis.
func (n MinSizeNode) tooSmall(size Size) bool {
	return (n.min.W > 0 && size.W < n.min.W) || (n.min.H > 0 && size.H < n.min.H)
}

// tooSmallFade fades the note's text toward the terminal's background, so
// that it does not stand out on an otherwise empty screen.
var tooSmallFade = fx.Dim{Amount: 0.5}

// note returns the text drawn when the space is too small and w cells wide.
// It says what size the window needs, or only that the window is too small
// where that does not fit.
func (n MinSizeNode) note(w int) string {
	const short = "window too small"
	var need string
	switch {
	case n.min.H == 0:
		need = strconv.Itoa(n.min.W) + "w"
	case n.min.W == 0:
		need = strconv.Itoa(n.min.H) + "h"
	default:
		need = strconv.Itoa(n.min.W) + "x" + strconv.Itoa(n.min.H)
	}
	// The note is ASCII, so its length is its width.
	if full := short + ", min " + need; len(full) <= w {
		return full
	}
	return short
}
