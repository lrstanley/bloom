// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package key

import (
	"reflect"
	"strconv"

	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// Handler is what a bloom node does with a key. It is made by [Do], [Show],
// [Func], [Swallow] or [Captures], and given to the node with its Keys
// method. A node's handlers get a key in the order they were given.
type Handler struct {
	kind    handlerKind
	b       Binding
	run     func() tea.Cmd
	fn      func(tea.KeyPressMsg) (tea.Cmd, bool)
	when    func() bool
	capture Capture
	swallow bool
}

type handlerKind uint8

const (
	kindDo handlerKind = iota + 1
	kindShow
	kindFunc
	kindCapture
)

// Do runs fn when b is pressed. fn can return [on.Pass] to leave the key to
// the nodes around this one, as if b weren't bound here. For example, a list
// inside a scrolling form can pass on "down" when it is already at its
// last row.
func Do(b Binding, fn func() tea.Cmd) Handler {
	return Handler{kind: kindDo, b: b, run: fn}
}

// Show lists b with the node's bindings, for help, which-key and the
// palette, but doesn't take its keys. Use it for a node whose Update matches
// b itself. A key that presses b goes on to the nodes around this one, and
// then back to the program.
func Show(b Binding) Handler { return Handler{kind: kindShow, b: b} }

// Func gives fn every key press that reaches the node, in turn with the
// node's other handlers. A text input uses it to receive what is typed,
// for example.
//
// fn reports whether it used the key. A key it didn't use goes on to the
// nodes around this one. The command that fn returns runs in either case, so
// a component can return one, for example to make its cursor blink, whether
// it used the key or not. A widget's Update can often be called directly:
//
//	key.Func(func(msg tea.KeyPressMsg) (tea.Cmd, bool) { return in.Update(msg, frame) })
func Func(fn func(tea.KeyPressMsg) (tea.Cmd, bool)) Handler {
	return Handler{kind: kindFunc, fn: fn}
}

// Swallow takes every key that reaches it, in turn with the node's other
// handlers. No key goes on to the handlers after it or to the nodes around
// this one. For example, a search field can use it to keep the app's keys
// from running while the user types:
//
//	search.Keys(
//		key.Captures(key.CaptureAll),
//		key.Do(cancel, stopSearch),
//		key.Swallow(), // every other key stops here
//	)
//
// A [Func] that uses every key has the same effect, but help can't tell that
// it does. With Swallow, bloom's Root.Bindings lists the bindings that don't
// get their keys as shadowed, so help doesn't offer them.
//
// A [Binding.Priority] binding takes its keys before Swallow, unless the
// node captures every key ([CaptureAll]).
func Swallow() Handler {
	return Handler{kind: kindFunc, fn: func(tea.KeyPressMsg) (tea.Cmd, bool) { return nil, true }, swallow: true}
}

// Capture is which keys a node takes before the nodes around it do. It
// applies while the node is on the path that keys take. That is while the
// node or one inside it has focus. A node that can't take focus is on the
// path wherever the focus is (see bloom's Root.Key).
type Capture uint8

const (
	// CaptureNone takes keys in turn. Bindings with [Binding.Priority] get a
	// key first, then the focused node, then the nodes around it.
	CaptureNone Capture = iota
	// CaptureText takes keys that type text, such as letters and space,
	// before anything else does. That includes [Binding.Priority] bindings
	// on such keys. Chords such as ctrl+s still go to priority bindings
	// first. Use it for text inputs, so that typing "q" doesn't quit.
	CaptureText
	// CaptureAll takes every key before anything else does, including esc
	// and the keys of priority bindings. Use it, for example, for the list
	// of an open dropdown or for completions. A key that the node doesn't
	// use still goes on in turn.
	CaptureAll
)

var captureNames = [...]string{"none", "text", "all"}

// String returns the capture's name, such as "text".
func (c Capture) String() string {
	if int(c) < len(captureNames) {
		return captureNames[c]
	}
	return "capture(" + strconv.Itoa(int(c)) + ")"
}

// Captures makes the node capture keys as c says. If several nodes on the
// path that keys take do this, one that captures every key goes before one
// that captures text, such as an open menu over the text input with the focus.
// Of several that capture every key, the one on top goes first. Of several that
// capture text, the innermost does.
func Captures(c Capture) Handler { return Handler{kind: kindCapture, capture: c} }

// When makes h work only while fn reports true. For example, "delete" might
// only work while a row is selected. While fn reports false, help lists the
// binding as inactive. fn is called when keys arrive and when bindings are
// listed, so it should be quick.
func (h Handler) When(fn func() bool) Handler {
	h.when = fn
	return h
}

// Binding returns the binding of a handler made by [Do] or [Show]. It
// returns false for other handlers, which have none.
func (h Handler) Binding() (Binding, bool) {
	return h.b, h.kind == kindDo || h.kind == kindShow
}

// Shows reports whether h was made by [Show], and so only lists its binding.
func (h Handler) Shows() bool { return h.kind == kindShow }

// Active reports whether h works now. It does if it has no [Handler.When]
// function, or if that function reports true.
func (h Handler) Active() bool { return h.when == nil || h.when() }

// Capture returns the [Capture] of a handler made by [Captures], or
// [CaptureNone] for any other handler.
func (h Handler) Capture() Capture { return h.capture }

// Run runs a handler made by [Do]. It returns the handler's command and
// whether the handler used the key. It returns false if the handler returned
// [on.Pass], and for every other kind of handler. bloom calls Run. It is
// exported for tests and for programs that route keys some other way.
func (h Handler) Run() (tea.Cmd, bool) {
	if h.kind != kindDo || h.run == nil {
		return nil, false
	}
	cmd := h.run()
	if passes(cmd) {
		return nil, false
	}
	return cmd, true
}

// Handle gives msg to a handler made by [Func] or [Swallow]. It returns the
// handler's command and whether the handler used msg. For any other kind of
// handler it does nothing and returns false.
func (h Handler) Handle(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if h.kind != kindFunc || h.fn == nil {
		return nil, false
	}
	return h.fn(msg)
}

// IsFunc reports whether h was made by [Func] or by [Swallow], which is a
// kind of Func.
func (h Handler) IsFunc() bool { return h.kind == kindFunc }

// Swallows reports whether h was made by [Swallow].
func (h Handler) Swallows() bool { return h.swallow }

// pass is the code pointer of [on.Pass], used to recognize it.
var pass = reflect.ValueOf(on.Pass).Pointer()

// passes reports whether cmd is [on.Pass].
func passes(cmd tea.Cmd) bool { return cmd != nil && reflect.ValueOf(cmd).Pointer() == pass }
