// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay

import (
	"image"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// Reason is why a [Float], or something else over the page, closed.
type Reason uint8

// The reasons that a float, or something else over the page, closes.
const (
	// Closed means that the owner closed the float with [Float.Close], for
	// example once an option was picked.
	Closed Reason = iota
	// Escape means that the user pressed the float's close key, esc
	// by default.
	Escape
	// ClickOutside means that the user clicked anywhere except on the float
	// or what it's attached to.
	ClickOutside
	// AnchorGone means that the float's anchor left the screen, for example
	// by being scrolled out of sight.
	AnchorGone
	// FocusLeft means that the focus moved to something other than the float
	// and what had the focus when the float opened. Tab can do that, as can
	// a click on a field elsewhere.
	FocusLeft
	// PointerLeft means that the pointer moved off a hover card and what it's
	// attached to. See [NewHoverCard].
	PointerLeft
	// Moved means that a popover closed to open for another of its triggers.
	// See [Popover.For].
	Moved
	// CloseButton means that the user pressed the button that closes it, such as
	// the "×" of a sheet.
	CloseButton
	// DraggedShut means that the user dragged the edge of a sheet off the screen.
	DraggedShut
)

// String returns the reason's name, such as "escape".
func (r Reason) String() string {
	switch r {
	case Closed:
		return "closed"
	case Escape:
		return "escape"
	case ClickOutside:
		return "click outside"
	case AnchorGone:
		return "anchor gone"
	case FocusLeft:
		return "focus left"
	case PointerLeft:
		return "pointer left"
	case Moved:
		return "moved"
	case CloseButton:
		return "close button"
	case DraggedShut:
		return "dragged shut"
	}
	return "unknown"
}

// ClosedMsg is sent when a [Float] closes, and says why. A popover and a sheet
// send it too.
type ClosedMsg struct {
	// ID is the ID of what closed, such as from [Float.ID].
	ID     bloom.ID
	Reason Reason
}

// Float is something that floats next to something else, such as a
// dropdown's list, a menu or a submenu, a popover, or completions. It places
// all of them in the same way, and keeps them on screen.
//
// A float is placed against a side of its anchor, and lined up along that
// side. The anchor is a node, or a cell in it, such as where text is typed
// or where the user right clicked. If the float doesn't fit on that side,
// it flips to the other, and it shifts along the side to stay on screen. If
// it fits on neither side, it goes on the one with more room, and gets no
// bigger than that room, so a long list in it scrolls. It follows its
// anchor when the anchor moves or scrolls. An arrow on its edge can point
// at the anchor.
//
// An open float closes on esc and on a click anywhere else. It also closes
// when its anchor leaves the screen, if [Float.Update] is given each
// message. With the model's focus from [Float.Focus], closing the float
// gives the focus back to what had it when the float opened. The float then
// also closes when the focus moves, by any means, to something other than
// the float and what had the focus when it opened. In that case the focus
// stays where it went. Each close sends a [ClosedMsg].
//
// A float is not itself a child of a layout. Its owner, such as a select or
// a menu, puts the float's layer in its own layout. [Float.Attach] returns
// the node that opens the float together with the layer. [Float.Layer]
// returns only the layer, for an overlay of the owner's. Either way, the
// layer floats over the whole screen, so it can extend past the edges of a
// dialog it is in.
type Float struct {
	id     bloom.ID
	root   *bloom.Root // used for its theme, or nil
	anchor bloom.ID
	cell   image.Rectangle
	inCell bool
	side   bloom.Direction
	align  bloom.Align
	gap    int
	shift  int
	arrow  bool
	maxW   int
	maxH   int

	focus   *bloom.Focus
	around  bloom.ID           // a scope where the focus counts as in the float, or ""
	trigger bloom.ID           // what had the focus when the float opened
	held    bloom.FocusSession // the focus when it was last found on trigger or in the float

	open   bool
	seen   bool         // the layer was in a frame drawn since the float opened
	opened *bloom.Frame // the frame on screen when it opened, which can show an earlier opening

	// screen returns the frame on screen, so that Close can tell where the
	// focus is. It comes from the Context that the float's layer was last
	// laid out with, and is nil until then.
	screen    func() *bloom.Frame
	decorate  func(bloom.LayerNode) bloom.LayerNode
	onDismiss func(Reason) bool
	closed    func(Reason) // runs once the float has closed and given the focus back, if set

	styles styled.Styles[Styles]
	keys   key.Keys[KeyMap]
}

// New returns a closed float that goes below the node with ID anchor,
// lined up with its start and flush against it. It has the
// [DefaultKeyMap], and the [DefaultStyles] of the theme it is drawn with.
// [Float.Attach] uses the theme at the place it is attached. [Float.Layer]
// uses root's, or [style.Default] if root is nil.
func New(root *bloom.Root, anchor bloom.ID) *Float {
	return &Float{
		id:     bloom.NewID("overlay.float"),
		root:   root,
		anchor: anchor,
		side:   bloom.Bottom,
		align:  bloom.Start,
		styles: styled.New(func(sc style.Scope) Styles { return DefaultStyles(sc.Theme()) }),
		keys:   key.NewKeys(DefaultKeyMap()),
	}
}

// scope returns the ID of the focus scope the float's content is in.
func (f *Float) scope() bloom.ID { return f.id + "/content" }

// ID returns the float's ID. Its layer has this ID, and so does each
// [ClosedMsg] it sends.
func (f *Float) ID() bloom.ID { return f.id }

// SetID replaces the ID that [New] made. Use it to give the float an ID that
// the app looks up in its frames.
func (f *Float) SetID(id bloom.ID) *Float { f.id = id; return f }

// Anchor sets the node that the float is placed against, and uses the whole
// node, which undoes [Float.At].
func (f *Float) Anchor(id bloom.ID) *Float {
	f.anchor, f.inCell = id, false
	return f
}

// At places the float against r, a rectangle inside its anchor, instead of
// the whole anchor. r is relative to the anchor's top-left cell, as in
// [bloom.LayerNode.AnchorIn]. It can be a single cell, such as where text
// is typed.
//
// An empty r stands for the point at the top-left corner of the cell at
// r.Min. Use it for a menu at BottomRight, whose own top-left corner then
// goes where the user right clicked.
func (f *Float) At(r image.Rectangle) *Float {
	f.cell, f.inCell = r, true
	return f
}

// Side sets the side of the anchor that the float goes on, and how it lines
// up along that side. Bottom and Start puts it below the anchor, from the
// anchor's left edge. Right and Start puts it to the right, from the
// anchor's top. A corner, such as BottomRight, puts it beyond that corner,
// and ignores align. Stretch makes the float at least as long as the side,
// for example to make a select's list as wide as its field.
//
// See [bloom.LayerNode.AnchorTo] and [bloom.LayerNode.AnchorAlign].
func (f *Float) Side(side bloom.Direction, align bloom.Align) *Float {
	f.side, f.align = side, align
	return f
}

// Gap sets how many cells are kept between the float and its anchor. The
// default is zero, which puts the float flush against the anchor. The gap is
// kept on whichever side the float goes.
func (f *Float) Gap(cells int) *Float { f.gap = cells; return f }

// Shift moves the float along the side of its anchor by cells. For example,
// -1 lines up the first item of a submenu with the item that opened it, by
// making up for the submenu's border.
func (f *Float) Shift(cells int) *Float { f.shift = cells; return f }

// Arrow sets whether an arrow on the float's edge points at its anchor. The
// float is then drawn in its [Styles.Framed] box, whose line always shows.
// If there is a [Float.Gap], the arrow's stem crosses it and joins the float
// to its anchor. An arrow that is drawn outside the box gets a gap of at least
// one cell to go in.
//
// The arrow is drawn only if the float is against a side of its anchor, not
// a corner. It looks best from the middle: Side(bloom.Bottom, bloom.Center).
func (f *Float) Arrow(show bool) *Float { f.arrow = show; return f }

// Max sets the largest size of the float, including its box, as
// [bloom.LayerNode.Max] does. Content has its natural size up to w×h. Beyond
// that, text wraps and a list scrolls. For example, Max(40, 0) wraps a
// popover's help at 40 cells, and Max(0, 12) shows at most 10 rows of a list
// in a bordered box. If w or h is zero, only the room beside the anchor
// limits that axis.
func (f *Float) Max(w, h int) *Float {
	f.maxW, f.maxH = w, h
	return f
}

// OnDismiss sets fn to decide whether the float closes when the user asks it
// to. The user can press its close key ([Escape]), click outside it
// ([ClickOutside]), or move the focus out of it ([FocusLeft]). The pointer can
// also leave a hover card ([PointerLeft]), and a popover can open for another
// trigger ([Moved]). fn returns false to keep the float open. For example, a
// popover with unsaved input can ask first, and then call [Float.Close].
//
// If fn keeps the float open:
//
//   - The close key is still used, so it doesn't go on to what is around the
//     float, such as a dialog. The focus stays where it is.
//   - A click outside still reaches what it was on. The focus stays where
//     the click moved it, and fn isn't asked again about that move.
//
// [Float.Close] always closes the float, and so does its anchor leaving the
// screen ([AnchorGone]).
func (f *Float) OnDismiss(fn func(Reason) bool) *Float {
	f.onDismiss = fn
	return f
}

// Decorate sets fn to change the float's layer each time it is built. Use it
// for what Float has no option for, such as a shadow:
//
//	f.Decorate(func(l bloom.LayerNode) bloom.LayerNode { return l.Shadow(1, 1, fx.Dim{Amount: 0.6}) })
func (f *Float) Decorate(fn func(bloom.LayerNode) bloom.LayerNode) *Float {
	f.decorate = fn
	return f
}

// Focus sets the model's focus. When the float closes, it gives the focus
// back to what had it when the float opened. When the focus moves out of
// the float, [Float.Update] closes the float with [FocusLeft], and leaves
// the focus where it moved. Without Focus, the float doesn't read or change
// the focus.
func (f *Float) Focus(fc *bloom.Focus) *Float { f.focus = fc; return f }

// Styles sets how the float looks, whatever the theme. It replaces
// [DefaultStyles].
func (f *Float) Styles(st Styles) *Float { f.styles.Set(st); return f }

// StylesFunc sets fn to return the styles for the theme the float is drawn
// with. It replaces [DefaultStyles]. fn runs each time the float is drawn,
// so cache styles that are slow to make until what they're made from
// changes.
func (f *Float) StylesFunc(fn func(sc style.Scope) Styles) *Float {
	f.styles.Func(fn)
	return f
}

// KeyMap sets the float's bindings.
func (f *Float) KeyMap(km KeyMap) *Float { f.keys.Set(km); return f }

// Rebind makes the float take its keys from lk, such as an app's [key.Map],
// by the IDs of its bindings.
func (f *Float) Rebind(lk key.Lookup) *Float { f.keys.Use(lk); return f }

// st returns the float's styles for its root's theme, or for the
// [style.Default] theme if it has no root.
func (f *Float) st() Styles {
	if f.root == nil {
		return f.styles.Get()
	}
	return f.styles.On(f.root.Theme().Scope)
}

// km returns the float's bindings in effect, with any that Rebind changes.
func (f *Float) km() *KeyMap {
	f.keys.Sync()
	return f.keys.Get()
}

// IsOpen reports whether the float is open.
func (f *Float) IsOpen() bool { return f.open }

// focusLeft reports whether the focus has moved out of the float, according
// to frame. The focus is still in place if it's inside the float, or on what
// had it when the float opened. In that case focusLeft remembers it, so that
// the check is skipped until the focus moves again.
//
// frame may not have the node with the focus. If no frame drawn since the
// float opened has shown the float, that node can be one of the float's
// own, such as its first item, so the answer waits for a later frame.
// After that, such a node is outside the float, for example in a dialog
// that just opened.
func (f *Float) focusLeft(frame *bloom.Frame) bool {
	if f.focus == nil || f.focus.Holds(f.held) {
		return false
	}
	cur := f.focus.Current()
	if f.focus.Is(f.trigger) || f.focus.Within(frame, f.scope()) ||
		!f.around.IsZero() && f.focus.Within(frame, f.around) {
		f.held = f.focus.Session()
		return false
	}
	if _, known := frame.Rect(cur); !known && !cur.IsZero() && !f.seen {
		return false
	}
	return true
}

// Open opens the float, and remembers what has the focus, to give the focus
// back on closing. It does nothing if the float is already open.
func (f *Float) Open() tea.Cmd {
	if f.open {
		return nil
	}
	f.open, f.seen, f.opened = true, false, f.frame()
	f.trigger = ""
	if f.focus != nil {
		f.trigger, f.held = f.focus.Current(), f.focus.Session()
	}
	return nil
}

// retrigger has the open float give the focus back to what has it now, unless
// that is in the float.
func (f *Float) retrigger() {
	if f.focus != nil && !f.focus.Within(f.frame(), f.scope()) {
		f.trigger, f.held = f.focus.Current(), f.focus.Session()
	}
}

// frame returns the frame on screen, or nil if the float hasn't been drawn.
func (f *Float) frame() *bloom.Frame {
	if f.screen == nil {
		return nil
	}
	return f.screen()
}

// Toggle opens the float, or closes it with [Closed] if it is open.
func (f *Float) Toggle() tea.Cmd {
	if f.open {
		return f.Close()
	}
	return f.Open()
}

// Close closes the float, and returns a command that sends a [ClosedMsg]
// with [Closed]. It gives the focus back to what had it when the float
// opened, unless something outside the float has the focus now. It does
// nothing if the float is already closed.
func (f *Float) Close() tea.Cmd {
	return f.dismiss(Closed, f.frame())
}

// dismiss closes the float for reason. If the user asked for it, OnDismiss
// can keep the float open.
//
// The focus goes back to what had it when the float opened in three cases:
// nothing has the focus, something inside the float in frame has it, or what
// has it isn't in frame at all, such as an item of a float that was hidden
// with its anchor. If something else has the focus, such as a field that a
// click outside focused, that keeps it.
func (f *Float) dismiss(reason Reason, frame *bloom.Frame) tea.Cmd {
	if !f.open {
		return nil
	}
	if reason != Closed && reason != AnchorGone && f.onDismiss != nil && !f.onDismiss(reason) {
		// Remember the focus where it is now, so that Update doesn't ask fn
		// again about a move it has already been asked about.
		if f.focus != nil {
			f.held = f.focus.Session()
		}
		return nil
	}
	f.open = false
	// If the focus left the float, it stays where it went.
	if fc := f.focus; fc != nil && reason != FocusLeft {
		cur := fc.Current()
		back := cur.IsZero()
		if frame != nil && !back {
			_, shown := frame.Rect(cur)
			back = !shown || fc.Within(frame, f.scope())
		}
		if back && cur != f.trigger {
			fc.Set(f.trigger)
		}
	}
	if f.closed != nil {
		f.closed(reason)
	}
	id := f.id
	return func() tea.Msg { return ClosedMsg{ID: id, Reason: reason} }
}

// HandleKey closes the float if k is its close key, and reports whether
// it is. frame is the frame on screen. It's for a program that routes
// keys itself. With [bloom.Root.Update], the Root gives the key to the
// float's layer.
func (f *Float) HandleKey(k tea.KeyPressMsg, frame *bloom.Frame) (tea.Cmd, bool) {
	if !f.open || !f.km().Close.Matches(k) {
		return nil, false
	}
	return f.dismiss(Escape, frame), true
}

// Update closes the float when its anchor isn't in frame, the frame on
// screen. With the model's focus from [Float.Focus], it also closes the
// float when the focus has moved out of it.
//
// Pass it every message, after [bloom.Root.Update] and the rest of the app's
// Update have handled it, so that a float whose focus moved closes before
// the next frame is drawn. Update uses no messages itself, so it always
// reports false. If Update isn't called, the float doesn't close when the
// focus leaves, and is only hidden while its anchor is off screen.
//
// Once the float has been drawn, a focus on a node that no frame has shown
// yet counts as outside it, for example a field of a dialog that just
// opened. The float therefore also closes if its content changes and the
// focus moves to a node of the new content in the same Update.
func (f *Float) Update(_ tea.Msg, frame *bloom.Frame) (tea.Cmd, bool) {
	if !f.open || frame == nil {
		return nil, false
	}
	// A frame from before the float opened can contain the layer of an
	// earlier opening, and doesn't count.
	if _, ok := frame.Rect(f.id); ok && frame != f.opened {
		f.seen = true
	} else if f.seen {
		// The float was drawn since it opened, but isn't in this frame.
		// Bloom hides a layer whose anchor isn't on screen.
		return f.dismiss(AnchorGone, frame), false
	}
	if f.focusLeft(frame) {
		return f.dismiss(FocusLeft, frame), false
	}
	return nil, false
}

// Layer returns the float's layer, with content in its box. Put it in an
// overlay while the float is open, for example a context menu in an app's
// own overlay. A click anywhere except on the layer closes the float. The
// layer floats over the whole screen, as with [bloom.LayerNode.Float]. More
// can be set on the returned [bloom.LayerNode], such as a shadow.
//
// If a node toggles the float, such as a button, use [Float.Attach]
// instead. Otherwise a click on that node closes the float before the node
// toggles it.
func (f *Float) Layer(content bloom.Child) bloom.LayerNode {
	return f.layer(f.st(), content, true)
}

// Attach returns trigger, the node that opens the float, in an overlay with
// the float's layer, which shows content while the float is open. Use it in
// the layout of a component such as a select or a menu button. A click
// outside both trigger and the float closes the float, so a click on trigger
// can toggle it.
func (f *Float) Attach(trigger, content bloom.Child) bloom.Child {
	return f.attach(trigger, content, true)
}

// attach is Attach for one of several triggers. With here unset, the float is
// at another. The nodes are the same, so that what the trigger is doing, such as
// a press, goes on when the float moves to it.
func (f *Float) attach(trigger, content bloom.Child, here bool) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		if !here {
			return bloom.Overlay(trigger)
		}
		var layers []bloom.LayerNode
		if f.open {
			layers = append(layers, f.layer(f.styles.In(ctx), content, false))
		}
		return bloom.Overlay(trigger, layers...).On(on.ClickOutside(func() tea.Cmd {
			return f.dismiss(ClickOutside, ctx.Frame())
		}))
	})
}

// layer returns the float's layer in st, showing content. If outside is set, a
// click outside the layer closes the float.
func (f *Float) layer(st Styles, content bloom.Child, outside bool) bloom.LayerNode {
	box := st.Box
	if f.arrow {
		box = st.Framed
	}
	dx, dy := f.side.Vector()
	gap := f.gap
	if f.arrow && st.Arrow.Outside && (dx == 0 || dy == 0) {
		gap = max(gap, 1) // a corner has no arrow
	}
	off := image.Pt(-dx*gap, -dy*gap)
	if dx == 0 {
		off.X = f.shift
	} else if dy == 0 {
		off.Y = f.shift
	}

	// Make the handlers in the box's layout, so that when they run they can
	// use ctx to get the frame on screen.
	body := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		f.screen = ctx.Frame
		handlers := make([]on.Handler, 0, 1)
		if outside {
			handlers = append(handlers, on.ClickOutside(func() tea.Cmd {
				return f.dismiss(ClickOutside, ctx.Frame())
			}))
		}
		// Make the box a focus scope, to tell whether the focus is
		// inside it.
		return bloom.Auto(bloom.Box(box, content).On(handlers...).Keys(
			key.Do(f.km().Close, func() tea.Cmd { return f.dismiss(Escape, ctx.Frame()) }),
		)).ID(f.scope()).Scope()
	})

	l := bloom.Layer(body).ID(f.id).
		AnchorTo(f.anchor, f.side).AnchorAlign(f.align).
		Offset(off.X, off.Y).
		Max(f.maxW, f.maxH).
		Float()
	if f.inCell {
		l = l.AnchorIn(f.cell)
	}
	if f.arrow {
		l = l.Arrow(st.Arrow)
	}
	if st.Open.Enabled() {
		l = l.Enter(st.Open.Options(), fx.Fade{})
	}
	if st.Close.Enabled() {
		l = l.Exit(st.Close.Options(), fx.Fade{})
	}
	if f.decorate != nil {
		l = f.decorate(l)
	}
	return l
}
