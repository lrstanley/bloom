// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package bloom lays out Bubble Tea views, composites them, and routes input
// to them.
//
// A view is described each frame as a tree of nodes built from model state:
//
//   - [Row] and [Column] share space between children.
//   - [Box] draws a Lip Gloss frame around a child.
//   - [Overlay] puts [Layer]s, for example dialogs, over a base.
//   - [View] places a Bubble Tea component.
//
// For example:
//
//	bloom.Column(
//		bloom.Row(
//			bloom.Fixed(20, m.sidebar).ID(paneSidebar).Collapsible(1),
//			bloom.Fill(m.reader).ID(paneReader).Min(40),
//		),
//		m.statusbar,
//	)
//
// # Who sizes what
//
// Constraints go down, sizes come up, and parents place their children. A
// parent decides each child's rectangle, whether the child is collapsed, and
// how it is clipped.
//
// How a child takes part in sharing space is set where the child is placed,
// by wrapping it in a slot such as [Fixed] or [Fill]. The child does not set
// it. A child only knows the size it was given. A component builds its
// layout from that size in Layout, and a component that knows its natural
// size can implement [Measurer].
//
// # Rendering
//
// [Root] turns a tree into a [tea.View] each frame. Leaf strings are parsed
// into cells once and cached. Nodes are composited in tree order, each
// clipped to its parent. [fx] effects run on a node's cells, or on the frame
// beneath a layer. A frame identical to the previous one is not composited
// again.
//
// Mouse events run the handlers of the nodes under the pointer, using the
// geometry of the frame on screen. Handlers are made by package [on] and
// attached to a node with its On method.
//
// Layout is a pure function of the tree. A component that needs its size in
// Update can therefore call [Solve] there to compute the same rectangles.
//
// # Documentation
//
// See the [documentation] for guides and examples. It is also available for
// LLMs and agents as [llms.txt].
//
// [documentation]: https://bloomfx.dev/
// [llms.txt]: https://bloomfx.dev/llms.txt
package bloom

import (
	"cmp"
	"slices"
	"strconv"
	"sync/atomic"

	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Child is anything that can be placed in a layout. Every node of this
// package is a Child, and so is any component that builds its own layout for
// the space it is given, which lets the layout change with the size. Use
// [View] to place a component drawn from a View string, for example a
// Bubbles component, and [Text] to place a plain string.
//
// Layout must not change the component. It is called while measuring as well
// as for the final layout, and its result is reused for any space that
// differs only in a size it did not read from ctx.
//
// A component can return a node, another component, or nil to show nothing.
// Most of this package's nodes return themselves from Layout, because bloom
// lays them out without calling it.
//
// A component may also be used where a string is wanted, for example by a
// program that doesn't use bloom. It can draw itself there with [Render], or
// with a [Root] it keeps, which skips drawing a frame that did not change.
type Child interface {
	Layout(ctx Context) Child
}

// LayoutFunc is a function that builds a layout for the space it is given,
// used as a [Child]. Use it for a responsive piece of a layout that doesn't
// need a type of its own. A nil LayoutFunc lays out nothing, like a nil
// child.
//
//	bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
//		if ctx.Width() < 80 {
//			return bloom.Column(sidebar, body)
//		}
//		return bloom.Row(bloom.Fixed(30, sidebar), bloom.Fill(body))
//	})
type LayoutFunc func(ctx Context) Child

// Layout implements [Child], calling f.
func (f LayoutFunc) Layout(ctx Context) Child {
	if f == nil {
		return nil
	}
	return f(ctx)
}

// Measurer is implemented by a component that knows its natural size, so
// that bloom does not measure what the component lays out or draws. It is
// checked on a component, on the [Viewer] of a [View], and on the drawable
// of a [Drawable].
//
// Measure returns the size the component wants within avail, and the result
// is clamped to avail. Return the size the component needs instead of avail,
// because avail is unbounded when a layout is drawn at its natural size.
//
// A component that measures text here, or in its Update, has no [Context] to
// ask how. It should use the [Context.WidthMethod] of its last Layout, and
// [ansi.WcWidth] before its first one, as a [Root] does. When the terminal
// reports another method, the root asks for a second frame, in which Measure
// then knows it.
type Measurer interface {
	Measure(avail Size) Size
}

// Size is a width and height in cells.
type Size struct {
	W, H int
}

// String returns the size as width by height, for example "80x24".
func (s Size) String() string { return strconv.Itoa(s.W) + "x" + strconv.Itoa(s.H) }

// Context is passed to a component's Layout, and describes the space the
// component has and where it is.
//
// bloom records which sizes a component reads, and calls Layout again only
// when one of those sizes changes. A component that never reads its size,
// for example because it leaves sizing to the nodes it returns, is laid out
// once a frame wherever it is.
//
// A size can also be read after Layout returns, by a component it returned
// or by the item builder of a list. Such a read gives the size of the space
// the component is being laid out in at that time.
type Context struct {
	space  *laidSpace
	wc     bool          // text is measured with ansi.WcWidth rather than ansi.GraphemeWidth
	screen func() *Frame // returns the Root's frame on screen; nil outside a Root
	side   Direction     // the side of its node that the component's layer is on; see Side
	wheel  int           // rows scrolled by one step of the mouse wheel; see WheelStep
	theme  style.Scope   // the styles the component draws with; see Theme
	images ImageSupport  // how the terminal draws pictures; see ImageSupport

	focused, focusOK bool   // how the focus reaches the component; see Focus
	focus            *Focus // the Root's focus, for Measure; nil without one
}

// laidSpace is the space a component is laid out in, read through the
// [Context] the component was given. reads records which sizes were read, as
// readW and readH. A size that was not read is updated when the layout is
// reused in another space.
//
// The fields are atomic because a component may keep its Context and read it
// from any goroutine. Such a read only makes the component's next layout
// depend on more sizes.
type laidSpace struct {
	w, h  atomic.Int64
	reads atomic.Uint32
}

// Bits of laidSpace.reads, set for each size of a [Context] that was read.
const (
	readW = 1 << iota
	readH
)

// Width returns the width available. Once layout is done it is the exact
// width the component was given.
func (c Context) Width() int {
	if c.space == nil {
		return 0
	}
	c.space.reads.Or(readW)
	return int(c.space.w.Load())
}

// Height returns the height available. Once layout is done it is the exact
// height the component was given.
func (c Context) Height() int {
	if c.space == nil {
		return 0
	}
	c.space.reads.Or(readH)
	return int(c.space.h.Load())
}

// Size returns the space available, its width and height together.
func (c Context) Size() Size {
	return Size{W: c.Width(), H: c.Height()}
}

// Measure returns the size c takes in a w×h space. This is its natural size,
// cut to w×h, as in a slot that is sized to its content. A w or h of zero or
// less is unbounded on that axis. Use it in a component that arranges its
// children by their sizes.
//
// It measures c as it would be laid out in this component's place: with its
// [Context.WidthMethod], its [Context.Theme], and its [Context.Focus]. The
// function [Measure] knows none of those.
//
//	func (b buttons) Layout(ctx bloom.Context) bloom.Child {
//		row := bloom.Row(b.all...).Gap(2)
//		if ctx.Measure(0, 1, row).W > ctx.Width() {
//			return bloom.Column(b.all...)
//		}
//		return row
//	}
func (c Context) Measure(w, h int, child Child) Size {
	pool := &engines[c.WidthMethod()]
	e, _ := pool.Get().(*engine)
	defer pool.Put(e)
	e.screen, e.side, e.wheel, e.theme, e.images = c.screen, c.side, c.wheel, c.theme, c.images
	e.focus, e.focused, e.focusOK = c.focus, c.focused, c.focusOK
	defer func() {
		e.screen, e.side, e.wheel, e.theme, e.images = nil, 0, 0, style.Scope{}, ImageSupport{}
		e.focus, e.focused, e.focusOK = nil, false, false
	}()
	return e.sizeOf(w, h, child)
}

// WheelStep returns how many rows, or columns when scrolling sideways, one
// step of the mouse wheel scrolls. It is for a component that handles the
// wheel itself, and matches what a viewport given [ViewportNode.OnScroll]
// does. The value is set on the Root with [WithWheelStep], and defaults to
// [DefaultWheelStep].
func (c Context) WheelStep() int { return cmp.Or(c.wheel, DefaultWheelStep) }

// Theme returns the styles to draw the component with. They come from the
// root's theme (see [WithTheme]), for the [style.Layer] the component is
// drawn on. The nearest box around the component given [BoxNode.Theme] sets
// that layer. Without one, it is the page's background. Boxes given
// [BoxNode.Override] change parts of the theme.
//
// Outside a [Root], for example in [Render], it returns the scope of
// [style.Default].
//
//	func (s sidebar) Layout(ctx bloom.Context) bloom.Child {
//		t := ctx.Theme()
//		return bloom.Box(t.Box(style.Idle), bloom.Text(s.title).Style(t.Heading()))
//	}
func (c Context) Theme() style.Scope {
	if c.theme.Theme() == nil {
		return style.Default().Scope
	}
	return c.theme
}

// Focus reports whether the component should look focused, based on the
// model's focus (see [WithFocus]). ok is set when a node around the
// component can take the focus (see [BoxNode.Focusable]). focused is set
// when the nearest such node has the focus. A cursor inside the component is
// shown, and keys reach the component, under the same condition.
//
// Use it for a part of another component that doesn't take the focus itself,
// for example the rows of a list or the field of a picker. The part then
// looks focused while its owner has the focus, whatever its own focus state
// says.
//
// ok is false when no node around the component can take the focus, or when
// the Root has no [Focus]. Keys then reach the component wherever the focus
// is. focused is false for a component that is animating out.
func (c Context) Focus() (focused, ok bool) { return c.focused, c.focusOK }

// Side returns the side or corner of a node that the component's layer was
// placed against with [LayerNode.AnchorTo]. It is the opposite of the side
// asked for when the layer did not fit there. A menu can use it to decide
// which of its edges faces the node.
//
// It reports false for a component that is not in a layer, or whose layer is
// not anchored to a node.
func (c Context) Side() (Direction, bool) { return c.side, c.side != 0 }

// Frame returns the frame on screen at the time it is called, which may be
// later than when the component was laid out. It is for the mouse handlers a
// component makes, which can use it to read where the component's parts
// ended up. For example, a handler can find which items of a [List] were
// shown, or whether a node was laid out at all.
//
// In a handler, it returns the frame the event was found in. Called from
// Layout itself, it returns the frame before the one being laid out. Outside
// a [Root], for example in [Render], it returns nil. Lookups on a nil Frame
// find nothing.
func (c Context) Frame() *Frame {
	if c.screen == nil {
		return nil
	}
	return c.screen()
}

// unbounded is the size given on an axis to content that may be larger than
// its viewport, for example the content of a [Scroll].
const unbounded = 1 << 20

// Align sets where a child goes on the cross axis of a [Row] or [Column], or
// on either axis of a [Layer].
type Align uint8

const (
	// Stretch makes a child as big as the space it is in. It is the default
	// for children of a row or column.
	Stretch Align = iota
	// Start puts a child at the top or left.
	Start
	// Center puts a child in the middle.
	Center
	// End puts a child at the bottom or right.
	End
)

var alignNames = [...]string{"stretch", "start", "center", "end"}

// String returns the alignment's name, for example "center".
func (a Align) String() string {
	if int(a) < len(alignNames) {
		return alignNames[a]
	}
	return "align(" + strconv.Itoa(int(a)) + ")"
}

// offset returns where to place a child of size n in a space of size avail.
func (a Align) offset(n, avail int) int {
	switch a {
	case Center:
		return (avail - n) / 2
	case End:
		return avail - n
	case Stretch, Start:
	}
	return 0
}

// Direction is a side or a corner of a node or of the screen. It says, for
// example, where a layer is anchored to a node, or where an effect starts.
type Direction = fx.Direction

// The sides and corners of a node or of the screen.
const (
	Bottom      = fx.Bottom
	Top         = fx.Top
	Left        = fx.Left
	Right       = fx.Right
	TopLeft     = fx.TopLeft
	TopRight    = fx.TopRight
	BottomLeft  = fx.BottomLeft
	BottomRight = fx.BottomRight
)

// meta holds the input settings any node can have: its ID, focus, cursor,
// mouse and key handlers, hover style, tooltip, and theme.
type meta struct {
	id         ID
	focusable  bool
	scope      bool
	muted      bool // keys go into the node only while the focus is in it; see BoxNode.MuteKeys
	selectable bool
	// unselectable leaves the node out of a selection around it.
	unselectable bool
	noTip        bool // text cut to fit in the node shows no tooltip; inherited by every box inside it
	tipOpen      bool // the node's tooltip is pinned open
	cursor       *tea.Cursor
	handlers     []on.Handler
	keys         []key.Handler
	hover        *lipgloss.Style
	tip          *tooltip
	theme        style.Scope     // the styles a box's content is drawn with; see BoxNode.Theme
	override     *style.Override // changes to theme, or to the one it inherits; see BoxNode.Override
}

// with returns handlers with more added. It never writes to the backing
// array of handlers, which a copy of the node may share.
func with[H any](handlers, more []H) []H {
	return append(slices.Clip(handlers), more...)
}

// ID names a node, for focus, for lookups such as [Frame.Rect], and for
// anchoring and layout animation. IDs must be unique in a frame, because two
// nodes with the same ID can't be told apart.
//
// Make the IDs of an application or a component with [NewID], which never
// returns the same ID twice, even for the same name. Make the IDs of their
// parts with [ID.Sub]:
//
//	var (
//		buttonConfirm = bloom.NewID("confirm")
//		dialogConfirm = bloom.NewID("confirm") // not the button's
//	)
//
//	type tabs struct{ id bloom.ID }
//
//	func newTabs() tabs { return tabs{id: bloom.NewID("tabs")} }
//
//	// in Layout, tab i:
//	bloom.Text(label).ID(t.id.Sub(i))
//
// Any string is an ID too, which is convenient in a small program or a test.
// Keeping such IDs unique is up to you:
//
//	bloom.Fixed(24, m.sidebar).ID("sidebar")
//	m.ui.Click("sidebar")
//
// The empty ID means no ID. [ID.IsZero] reports it.
type ID string

// IsZero reports whether id is the empty ID, which names no node. It is the
// zero value of ID.
func (id ID) IsZero() bool { return id == "" }

// ids counts the IDs made by NewID.
var ids atomic.Uint64

// NewID returns an ID that no other call returns, whatever its name. The ID
// is name followed by a number, for example "select#3".
//
// Call it once and keep the result. Keep an application's IDs in package
// variables. Make a component's ID when the component is made, so that each
// instance has its own. A component that holds an ID can be copied.
func NewID(name string) ID {
	return ID(name + "#" + strconv.FormatUint(ids.Add(1), 10))
}

// Sub returns the ID of a part of the node with ID id. The part can be
// named, as in Sub("title"), or one of many, as in Sub(i) for row i.
//
// The result is id followed by "/" and the part. Two IDs made by [NewID]
// from names without a "/" therefore never share a part. Keeping the parts
// of one ID apart is up to you: Sub(1) and Sub("1") are the same ID, and so
// are Sub("a/b") and Sub("a").Sub("b").
//
// Each call makes a new string, which is cheap enough to do in Layout for a
// node drawn every frame. Keep the result to make the string only once.
func (id ID) Sub[P string | int](part P) ID {
	if p, ok := any(part).(string); ok {
		return id + "/" + ID(p)
	}
	i, _ := any(part).(int) // P is string or int
	var n [20]byte
	return id + "/" + ID(strconv.AppendInt(n[:0], int64(i), 10))
}
