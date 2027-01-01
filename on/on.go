// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package on makes mouse handlers for bloom nodes. Attach them with a node's
// On method:
//
//	bloom.Text(name).On(
//		on.Click(func() tea.Cmd { m.selected = i; return nil }),
//		on.DoubleClick(func() tea.Cmd { return m.open(i) }),
//		on.RightClick(on.Msg(menuMsg{i})),
//	)
//
// Handlers run on the Bubble Tea event loop, like Update does. They can
// therefore change the model directly, and return a command, which runs in
// the background. Handlers must not block.
//
// A handler can change the real model only if it can reach it, for example
// through a pointer receiver. A handler built in a component kept by value
// can instead send a message with [Msg], for the component's Update to
// handle.
//
// Each kind of event goes to the innermost node under the pointer that has a
// handler for it. The nodes around that node don't get it. A row's [Click]
// and its pane's [Scroll] therefore work side by side. [Hover] is an
// exception: every node under the pointer is hovered.
//
// A handler that has no use for an event can return [Pass] to give it to the
// node around it. For example, a pane that is scrolled to its end can hand
// the wheel to the page, as a browser does.
//
// A modal layer takes every event from what is beneath it.
package on

import (
	"image"
	"reflect"
	"strconv"

	tea "charm.land/bubbletea/v2"
)

// Event is a mouse event at a node.
type Event struct {
	// Msg is the Bubble Tea event, in screen coordinates. It is nil when no
	// mouse event caused the handler to run. That happens, for example, when
	// a dialog covers a hovered node, when a drag is canceled, or when a key
	// runs a [Press] handler.
	Msg tea.MouseMsg
	// Screen is where the pointer is on screen.
	Screen image.Point
	// X and Y are where the pointer is, relative to the node's top-left
	// cell. For a box, that cell is the outer corner of its border. During a
	// drag they can be outside the node.
	X, Y int
	// W and H are the node's size.
	W, H int
	// Inside reports whether the pointer is over the node. It is false when
	// the pointer is outside the node, or over something drawn on top of it.
	Inside bool
	// Start is where a drag started, on screen.
	Start image.Point
	// Done is set on the last event of a drag. The drag ends when the button
	// comes up, or when it is canceled.
	Done bool
	// Canceled is set together with Done when a drag ends any other way than
	// by the button coming up, as described at [Drag]. What was dragged then
	// goes back to where it was. Msg is nil, and the pointer's position says
	// nothing about where to drop it.
	Canceled bool
}

// Kind is a kind of event that a [Handler] takes.
type Kind uint8

// The kinds of event. Each function of this package that makes a [Handler]
// makes one for a single kind.
const (
	KindClick Kind = iota + 1 // [Click] and [ClickAt]
	KindPress
	KindRightClick // [RightClick] and [RightClickAt]
	KindMiddleClick
	KindDoubleClick
	KindScroll // [Scroll] and [ScrollAt]
	KindHover
	KindDrag
	KindClickOutside
	KindDown
	KindMouse
)

var kindNames = [...]string{
	"", "click", "press", "right-click", "middle-click", "double-click", "scroll", "hover",
	"drag", "click-outside", "down", "mouse",
}

// String returns the kind's name, for example "right-click".
func (k Kind) String() string {
	if k > 0 && int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "kind(" + strconv.Itoa(int(k)) + ")"
}

// Handler is a mouse handler for a node, made by one of the functions of
// this package.
type Handler struct {
	kind Kind
	fn   func(Event) tea.Cmd
}

// Kind returns the kind of event the handler takes.
func (h Handler) Kind() Kind { return h.kind }

// Handle runs the handler for e. It returns the handler's command, and
// whether the handler took the event. When the handler returned [Pass], the
// command is nil and the event was not taken.
//
// bloom calls Handle. It is exported for tests, and for programs that route
// events some other way.
func (h Handler) Handle(e Event) (tea.Cmd, bool) {
	if h.fn == nil {
		return nil, false
	}
	cmd := h.fn(e)
	if passes(cmd) {
		return nil, false
	}
	return cmd, true
}

// Pass is the command a handler returns to pass its event on, as though its
// node had no handler for it. The event then goes to the nearest node around
// it with a handler for the event, and so on outward, until a handler takes
// it or none is left. Return Pass itself, without calling it, as with
// [tea.Quit]:
//
//	on.Scroll(func(_, dy int) tea.Cmd {
//		next := min(max(m.cursor+dy, 0), len(m.items)-1)
//		if next == m.cursor {
//			return on.Pass // the form around the list scrolls instead
//		}
//		m.cursor = next
//		return nil
//	})
//
// Return it only when the handler changed nothing, because the nodes around
// it act on the event too. Pass can't be batched with another command.
// [tea.Batch] of Pass and nil is Pass, but a batch of Pass and any other
// command takes the event.
//
// Pass works for the events that go to one node: those of [Click],
// [ClickAt], [RightClick], [RightClickAt], [MiddleClick], [DoubleClick],
// [Press], [Scroll], [ScrollAt], and [Mouse]. A left click goes to the next [Click],
// [ClickAt], or [Press] handler, whichever comes first. When a key ran a
// [Press] handler, Pass leaves the key to the program, as described in
// [bloom.Root.Key].
//
// A [Drag] stays with the node it started on, and Pass only leaves its click to
// the nodes around, as described there.
//
// For the other kinds, Pass is the same as nil. [Hover], [Down], and
// [ClickOutside] already run for every node they apply to.
//
// [bloom.Root.Key]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Key
func Pass() tea.Msg { return nil }

// pass is the address of the code of [Pass]. Functions can't be compared, so
// this address is compared instead. It is unique to Pass, because Pass is
// declared at the top level and is not a closure.
var pass = reflect.ValueOf(Pass).Pointer()

// passes reports whether cmd is [Pass].
func passes(cmd tea.Cmd) bool { return cmd != nil && reflect.ValueOf(cmd).Pointer() == pass }

func simple(kind Kind, fn func() tea.Cmd) Handler {
	return Handler{kind: kind, fn: func(Event) tea.Cmd { return fn() }}
}

// Click runs fn when the left button is pressed and released over the
// node.
func Click(fn func() tea.Cmd) Handler { return simple(KindClick, fn) }

// ClickAt is like [Click], and passes fn the event with where the button was
// released.
func ClickAt(fn func(e Event) tea.Cmd) Handler { return Handler{kind: KindClick, fn: fn} }

// RightClick runs fn when the right button is pressed and released over
// the node.
func RightClick(fn func() tea.Cmd) Handler { return simple(KindRightClick, fn) }

// RightClickAt is like [RightClick], and passes fn the event with where the
// button was released. Use it, for example, to open a menu there.
func RightClickAt(fn func(e Event) tea.Cmd) Handler { return Handler{kind: KindRightClick, fn: fn} }

// MiddleClick runs fn when the middle button is pressed and released over
// the node.
func MiddleClick(fn func() tea.Cmd) Handler { return simple(KindMiddleClick, fn) }

// DoubleClick runs fn on the second of two left clicks on the node in quick
// succession and in the same place, give or take a column. The node's [Click]
// handlers still run for both clicks.
func DoubleClick(fn func() tea.Cmd) Handler { return simple(KindDoubleClick, fn) }

// Press runs fn when the node is clicked with the left button, like [Click],
// or when enter or space is pressed while the node has the focus. The keys
// are handled by [bloom.Root.Update].
//
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
func Press(fn func() tea.Cmd) Handler { return simple(KindPress, fn) }

// Scroll runs fn when the wheel turns over the node. dy is 1 for each step
// down and -1 for each step up. dx is 1 for each step right and -1 for each
// step left. Each event is one step, on one axis.
//
// When fn can't use a step, it can return [Pass] to give the step to the
// node around it. For example, a list can pass on a step down when its
// cursor is already on the last item. The wheel over a field that can't
// scroll that way then scrolls the form it is in.
//
// The first handler that takes a step takes all of it, even when it moves
// less than a whole step. Each step is handled on its own, even within a
// quick turn of the wheel.
func Scroll(fn func(dx, dy int) tea.Cmd) Handler {
	return ScrollAt(func(_ Event, dx, dy int) tea.Cmd { return fn(dx, dy) })
}

// ScrollAt is like [Scroll], and also passes fn the event with where the
// pointer is. Use it, for example, to zoom around the pointer.
func ScrollAt(fn func(e Event, dx, dy int) tea.Cmd) Handler {
	return Handler{kind: KindScroll, fn: func(e Event) tea.Cmd {
		w, _ := e.Msg.(tea.MouseWheelMsg)
		switch w.Button { //nolint:exhaustive // Only the wheel scrolls.
		case tea.MouseWheelUp:
			return fn(e, 0, -1)
		case tea.MouseWheelDown:
			return fn(e, 0, 1)
		case tea.MouseWheelLeft:
			return fn(e, -1, 0)
		case tea.MouseWheelRight:
			return fn(e, 1, 0)
		}
		return Pass
	}}
}

// Hover runs fn with true when the pointer moves onto the node, and with
// false when it leaves. It also runs fn with false when something drawn on
// top of the node covers it. That is noticed with the next message after the
// frame is drawn.
//
// Terminals report the pointer moving with no button down only in
// [tea.MouseModeAllMotion]. The view from [bloomfx.dev/bloom.Root.View] asks
// for that mode while a node has a Hover handler.
//
// Terminals do not report the pointer leaving the window, so the hover ends
// when the window loses focus. This works only with [tea.View.ReportFocus]
// set.
func Hover(fn func(over bool) tea.Cmd) Handler {
	return Handler{kind: KindHover, fn: func(e Event) tea.Cmd { return fn(e.Inside) }}
}

// Drag runs fn when the left button goes down over the node, and each time
// the pointer moves while the button is held, wherever the pointer is. When
// the button comes up, fn runs once more with Done set.
//
// A drag can also be canceled. fn then runs once more with both Done and
// Canceled set, and should undo what the drag did. A drag is canceled when:
//
//   - esc is pressed, which no key handler then sees (see [bloom.DragKeyMap])
//   - the node leaves the frame, or a modal layer covers it
//   - the terminal loses focus, which it reports only with
//     [tea.View.ReportFocus] set
//   - the button came up without the terminal saying so, for example outside
//     the window, which is noticed with the next mouse event
//
// A handler that only checks Done takes a canceled drag for a finished one.
// For a drag that has nothing to put back, such as one that scrolls, that is
// fine. Nothing is clicked after a drag is canceled with esc or because the
// terminal lost focus.
//
// A drag takes the press it starts with. When the button comes up without the
// pointer having moved, that is a click on the node and the nodes inside it,
// but not on the nodes around it, so a slider can be in a row that can be
// clicked. To leave that click to the nodes around, return [Pass] when Done is
// set. Once the pointer has moved, nothing is clicked.
//
// A drag follows its node from frame to frame by the node's ID. A node
// without an ID is followed by where it is inside the nearest node with an
// ID around it, or in the tree when there is none. A node that moves within
// the tree while it is dragged therefore needs an ID, or a node around it
// that has an ID and moves with it.
//
// [bloom.DragKeyMap]: https://pkg.go.dev/bloomfx.dev/bloom#DragKeyMap
func Drag(fn func(e Event) tea.Cmd) Handler { return Handler{kind: KindDrag, fn: fn} }

// ClickOutside runs fn when a mouse button goes down anywhere but on the
// node, for example to close a menu. The click still reaches the node it is
// on. On a modal layer, fn runs for a click on the backdrop, and the layer
// still keeps that click from what is beneath it.
func ClickOutside(fn func() tea.Cmd) Handler { return simple(KindClickOutside, fn) }

// Down runs fn when a mouse button goes down on the node or on a node inside
// it, for example to bring a window to the front. Unlike a click, it doesn't
// wait for the button to come up.
//
// Down takes nothing from the nodes inside: their clicks and drags still
// run. The Down handlers of every node the pointer is in run, innermost
// first. It is the opposite of [ClickOutside].
func Down(fn func() tea.Cmd) Handler { return simple(KindDown, fn) }

// Mouse runs fn for every mouse event over the node: presses, releases,
// the wheel, and motion. The event is in e.Msg.
func Mouse(fn func(e Event) tea.Cmd) Handler { return Handler{kind: KindMouse, fn: fn} }

// Msg returns a function that sends msg to Update, to pass to a handler such
// as [Click]. Use it to change state in Update instead of in the handler:
//
//	bloom.Text(name).On(on.Click(on.Msg(selectMsg(i))))
func Msg(msg tea.Msg) func() tea.Cmd {
	return func() tea.Cmd { return func() tea.Msg { return msg } }
}
