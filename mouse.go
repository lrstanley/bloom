// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"slices"
	"time"

	"bloomfx.dev/bloom/internal/textsel"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// doubleClick is the longest time between the clicks of a double click.
const doubleClick = 400 * time.Millisecond

// kinds is a set of [on.Kind]s.
type kinds uint16

const (
	leftClicks kinds = 1<<on.KindClick | 1<<on.KindPress
	hovers     kinds = 1 << on.KindHover
)

func kindsOf(k on.Kind) kinds { return 1 << k }

// clicks returns the kinds of handler a click with button runs.
func clicks(button tea.MouseButton) kinds {
	switch button { //nolint:exhaustive // Other buttons have no handlers.
	case tea.MouseLeft:
		return leftClicks
	case tea.MouseRight:
		return kindsOf(on.KindRightClick)
	case tea.MouseMiddle:
		return kindsOf(on.KindMiddleClick)
	}
	return 0
}

func has(handlers []on.Handler, k kinds) bool {
	for _, h := range handlers {
		if k&kindsOf(h.Kind()) != 0 {
			return true
		}
	}
	return false
}

// run appends the commands of the handlers of kinds k to cmds.
func run(cmds []tea.Cmd, handlers []on.Handler, k kinds, e on.Event) []tea.Cmd {
	cmds, _ = runTook(cmds, handlers, k, e)
	return cmds
}

// runTook appends the commands of the handlers of kinds k to cmds. It
// reports whether any of those handlers took e instead of passing it on
// with [on.Pass].
func runTook(cmds []tea.Cmd, handlers []on.Handler, k kinds, e on.Event) (_ []tea.Cmd, took bool) {
	for _, h := range handlers {
		if k&kindsOf(h.Kind()) != 0 {
			cmd, ok := h.Handle(e)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
			took = took || ok
		}
	}
	return cmds, took
}

// mouseTarget is a node that receives events across frames. It keeps where
// the node was and the handlers it had when last seen, in case the node
// leaves the frame.
type mouseTarget struct {
	key      nodeKey
	rect     image.Rectangle
	handlers []on.Handler
}

func (f *Frame) target(i int) mouseTarget {
	return mouseTarget{key: f.entries[i].key, rect: f.entries[i].rect, handlers: f.handlers[i]}
}

// event returns the event to give t for msg at p.
func (t *mouseTarget) event(msg tea.MouseMsg, p image.Point, inside bool) on.Event {
	return on.Event{
		Msg: msg, Screen: p, X: p.X - t.rect.Min.X, Y: p.Y - t.rect.Min.Y,
		W: t.rect.Dx(), H: t.rect.Dy(), Inside: inside,
	}
}

// mouse is the state a Root keeps between mouse events.
type mouse struct {
	// routed is the last event that OnMouse routed, which Update then skips.
	routed  tea.MouseMsg
	at      image.Point // where the pointer was last
	atOK    bool
	checked *Frame // the frame that hover and drag were last brought up to date with
	routing *Frame // the frame whose handlers route is running, for Context.Frame
	chain   []int  // scratch for the entries under the pointer

	next        []mouseTarget // scratch for the renderer's hovered
	press       press
	drag        *mouseTarget
	dragStart   image.Point
	lastClick   nodeKey // the node clicked last, if it has a double click handler
	lastClickAt time.Time
	lastClickP  image.Point // where on screen it was clicked

	// clicks counts the quick presses in a row on a selectable node, so that
	// a double click selects a word and a triple click a line. selKey is the
	// node of the last press.
	clicks textsel.Clicks
	selKey nodeKey

	held        heldClick // a click inside a selectable node that is held back
	heldSeq     int       // counts the clicks held back, so that a tick can tell whether its click is still held
	scrollChain []int     // scratch for scrolling the text being selected
}

// heldClick is a left click inside a selectable node that is held back until
// it can no longer become a double click, which would select a word instead
// (see [WithClickDelay]).
//
// targets are the nodes the click goes to, innermost first: the node
// clicked, and the nodes around it with left click handlers. They are kept
// as they were when the button came up. msg and p are the event to run their
// handlers with.
type heldClick struct {
	ok      bool
	targets []mouseTarget
	msg     tea.MouseMsg
	p       image.Point
}

// press is the button that is down and the nodes it went down on. click is
// the node that takes its click, and double the node that takes its double
// click. Their handlers run when the button comes up on them again. drag is
// the node whose drag took the press, if any. The nodes around it aren't
// clicked.
type press struct {
	button              tea.MouseButton
	click, double, drag nodeKey
	ok, doubleOK        bool
	hold                bool // the click is held back, as it may become a double click
}

// mouseEvent is the OnMouse handler of the view that [Root.View] made for
// frame f, which is on screen when Bubble Tea calls the handler. Bubble Tea
// calls it on the event loop, so mouse handlers run where Update does.
// Bubble Tea also runs the returned command on the event loop. That command
// therefore only returns a batch of the handlers' commands, which Bubble Tea
// runs in the background like those Update returns.
func (r *Root) mouseEvent(f *Frame, msg tea.MouseMsg) tea.Cmd {
	r.mouse.routed = msg
	cmd := r.route(f, msg)
	if cmd == nil {
		return nil
	}
	return func() tea.Msg { return tea.BatchMsg{cmd} }
}

// input handles the mouse messages that [Root.Update] gets, and keeps hover
// and drags up to date with the frame on screen.
func (r *Root) input(msg tea.Msg) tea.Cmd {
	s := &r.mouse
	switch msg := msg.(type) {
	case tea.MouseMsg:
		if s.routed != nil && s.routed == msg {
			s.routed = nil
			return nil
		}
		s.routed = nil
		return r.route(r.r.frame, msg)
	case tea.BlurMsg:
		// The button may come up in another window, which the terminal
		// doesn't always report.
		cmd, _ := r.CancelDrag()
		// The pointer may be anywhere now, so nothing is hovered until it
		// moves again.
		s.atOK = false
		return tea.Batch(r.hover([]tea.Cmd{cmd}, r.r.frame, nil, nil)...)
	}
	f := r.r.frame
	if f == nil || f == s.checked {
		return nil
	}
	s.checked = f
	r.checkSelect(f)
	// Text may have moved under a pointer that is held still. When it is
	// dragging the range of an Editable, the Head moves to the text now
	// under it.
	r.dragHeld()
	cmds := r.checkDrag(nil, f)
	if s.atOK {
		s.chain, _ = f.under(s.at, s.chain[:0])
		cmds = r.hover(cmds, f, nil, s.chain)
	}
	return tea.Batch(cmds...)
}

// route runs the handlers for msg in frame f.
func (r *Root) route(f *Frame, msg tea.MouseMsg) tea.Cmd {
	if f == nil {
		return nil
	}
	s := &r.mouse
	// The OnMouse of an older view routes that view's frame, which may not
	// be the last one drawn. Handlers that read Context.Frame get the frame
	// they are in.
	outer := s.routing
	s.routing = f
	defer func() { s.routing = outer }()
	m := msg.Mouse()
	p := image.Pt(m.X, m.Y)
	if s.checked != f {
		r.checkSelect(f)
	}
	s.at, s.atOK, s.checked = p, true, f
	chain, floor := f.under(p, s.chain[:0])
	s.chain = chain

	cmds := r.checkDrag(nil, f)
	switch msg.(type) {
	case tea.MouseClickMsg:
		if m.Button == tea.MouseLeft {
			// A drag that is still going missed its release, for example
			// because it was outside the window.
			cmds = r.endDrag(cmds, f, nil, p, chain, dragCanceled)
		}
		if r.r.focus != nil {
			r.r.focus.click(f, chain)
		}
		defer r.r.focus.clicking()()
		cmds = f.clickOutside(cmds, msg, p, chain, floor)
		cmds = f.down(cmds, msg, p, chain)
		s.press = press{button: m.Button}
		if i := f.innermost(chain, clicks(m.Button)); i >= 0 {
			s.press.click, s.press.ok = f.entries[i].key, true
		}
		if m.Button == tea.MouseLeft {
			cmds = r.pressLeft(cmds, f, msg, p, chain)
		}
	case tea.MouseReleaseMsg:
		defer r.r.focus.clicking()()
		if m.Button == tea.MouseLeft || m.Button == tea.MouseNone {
			cmds = r.endDrag(cmds, f, msg, p, chain, dragDone)
			if r.sel.dragging {
				r.moveSelect(f, p)
				if r.sel.moved {
					// Selecting text is not a click on the node it was
					// selected in.
					s.press.ok, s.press.doubleOK = false, false
				}
				cmds = append(cmds, r.endSelect())
			}
		}
		if pr := s.press; m.Button == pr.button || m.Button == tea.MouseNone {
			s.press = press{}
			cmds = r.release(cmds, f, msg, p, pr, chain)
		}
	case tea.MouseWheelMsg:
		cmds = f.offer(cmds, chain, kindsOf(on.KindScroll), msg, p, true)
	case tea.MouseMotionMsg:
		if m.Button == tea.MouseNone {
			// No button is down, so a press that is still pending missed
			// its release.
			s.press = press{}
			cmds = r.endDrag(cmds, f, nil, p, chain, dragCanceled)
			cmds = append(cmds, r.endSelect())
		} else {
			cmds = r.dragEvent(cmds, f, msg, p, chain, dragGoes)
			cmds = append(cmds, r.moveSelect(f, p))
		}
	}
	if cmd := r.tipMouse(f, msg, p, chain); cmd != nil {
		cmds = append(cmds, cmd)
	}
	cmds = f.offer(cmds, chain, kindsOf(on.KindMouse), msg, p, true)
	return tea.Batch(append(r.hover(cmds, f, msg, chain), r.takeHeldCmds())...)
}

// pressLeft handles the left button going down at p, and starts the drag
// or the selection it begins. chain holds the entries of frame f under
// the pointer.
func (r *Root) pressLeft(cmds []tea.Cmd, f *Frame, msg tea.MouseMsg, p image.Point, chain []int) []tea.Cmd {
	s := &r.mouse
	// A left press anywhere ends the selection and the flash of the last
	// copy, and may start another selection. The range of an Editable is
	// kept until another selection starts.
	r.checkHeld()
	if !r.sel.held {
		r.sel = selection{}
	}
	r.flash = selection{}
	if i := f.innermost(chain, kindsOf(on.KindDoubleClick)); i >= 0 {
		s.press.double, s.press.doubleOK = f.entries[i].key, true
	}
	// The innermost node that drags or selects takes the drag. In a node
	// that does both, the drag handler wins.
	i := f.dragTarget(chain, p)
	if i >= 0 && has(f.handlers[i], kindsOf(on.KindDrag)) {
		cmds = r.settleHeld(cmds, nodeKey{}, p)
		t := f.target(i)
		s.drag, s.dragStart = &t, p
		return r.dragEvent(cmds, f, msg, p, chain, dragGoes)
	}
	var k nodeKey
	if i >= 0 {
		k = f.entries[i].key
	}
	cmds = r.settleHeld(cmds, k, p)
	if i >= 0 && r.startSelect(f, i, p, msg.Mouse().Mod) && r.clickDelay {
		// This press may be the first of a double click, which selects a
		// word instead of clicking.
		if r.sel.unit == textsel.UnitCell {
			s.press.hold = true
		} else {
			s.press.ok = false
		}
	}
	return cmds
}

// release runs the click handlers of the node that pr went down on, if the
// button came up on the node too. When they pass the click on, the handlers
// of the nodes around it run. When a drag took the press, no click or double
// click handler runs further out than the node dragged.
func (r *Root) release(cmds []tea.Cmd, f *Frame, msg tea.MouseMsg, p image.Point, pr press, chain []int) []tea.Cmd {
	s := &r.mouse
	if pr.drag != (nodeKey{}) {
		// When the node is gone, such as a button that its press removed,
		// what is left under the pointer isn't clicked.
		dragged := func(i int) bool { return f.entries[i].key == pr.drag }
		chain = chain[:slices.IndexFunc(chain, dragged)+1]
	}
	if from := f.from(chain, pr.click); pr.ok && from != nil {
		if pr.hold {
			cmds = append(cmds, r.holdClick(f, from, msg, p))
		} else {
			cmds = f.offer(cmds, from, clicks(pr.button), msg, p, true)
		}
	}
	from := f.from(chain, pr.double)
	if !pr.doubleOK || from == nil {
		// A click elsewhere breaks up a double click on the node.
		s.lastClick = nodeKey{}
		return cmds
	}
	now := r.now()
	if s.lastClick == pr.double && now.Sub(s.lastClickAt) <= doubleClick && textsel.Near(s.lastClickP, p, clickSlop) {
		// A third click starts the next double click.
		s.lastClick = nodeKey{}
		return f.offer(cmds, from, kindsOf(on.KindDoubleClick), msg, p, true)
	}
	s.lastClick, s.lastClickAt, s.lastClickP = pr.double, now, p
	return cmds
}

// holdClick holds back the click of msg at p until it can no longer become a
// double click. The click is on chain[0] of frame f, and may be passed on to
// the nodes around it, which follow in chain. It returns the command that
// runs the click later.
func (r *Root) holdClick(f *Frame, chain []int, msg tea.MouseMsg, p image.Point) tea.Cmd {
	m := &r.mouse
	m.heldSeq++
	m.held = heldClick{ok: true, targets: []mouseTarget{f.target(chain[0])}, msg: msg, p: p}
	for _, i := range chain[1:] {
		if has(f.handlers[i], leftClicks) {
			m.held.targets = append(m.held.targets, f.target(i))
		}
	}
	seq := m.heldSeq
	wait := max(doubleClick-r.now().Sub(m.clicks.Time()), 0)
	return r.after(wait, func(time.Time) tea.Msg { return clickMsg{root: r, seq: seq} })
}

// settleHeld decides what happens to the click held back, if any, when the
// button goes down at p on the selectable node with key k. If this press
// makes it a double click, the held click is dropped. Otherwise it runs now,
// before the press.
func (r *Root) settleHeld(cmds []tea.Cmd, k nodeKey, p image.Point) []tea.Cmd {
	if !r.mouse.held.ok {
		return cmds
	}
	if r.continuesClick(k, p) {
		r.mouse.held = heldClick{}
		return cmds
	}
	return r.runHeld(cmds)
}

// runHeldClick runs the click held back when msg is its tick and no press
// has come since.
func (r *Root) runHeldClick(msg tea.Msg) tea.Cmd {
	c, ok := msg.(clickMsg)
	if !ok || c.root != r || !r.mouse.held.ok || c.seq != r.mouse.heldSeq {
		return nil
	}
	return tea.Batch(r.runHeld(nil)...)
}

// runHeld runs the click held back, passing it outward as any click is. It
// uses the handlers that the nodes have in the frame on screen, in case the
// view has made new ones since.
func (r *Root) runHeld(cmds []tea.Cmd) []tea.Cmd {
	h := r.mouse.held
	r.mouse.held = heldClick{}
	f := r.r.frame
	outer := r.mouse.routing
	r.mouse.routing = f
	defer func() { r.mouse.routing = outer }()
	defer r.r.focus.clicking()()
	for _, t := range h.targets {
		if f != nil {
			if i := f.find(t.key); i >= 0 {
				t.handlers = f.handlers[i]
			}
		}
		var took bool
		if cmds, took = runTook(cmds, t.handlers, leftClicks, t.event(h.msg, h.p, true)); took {
			break
		}
	}
	return cmds
}

// innermost returns the first entry of chain that has a handler of kinds k,
// or -1.
func (f *Frame) innermost(chain []int, k kinds) int {
	for _, i := range chain {
		if has(f.handlers[i], k) {
			return i
		}
	}
	return -1
}

// offer runs handlers of kinds k for msg at p. It starts with the first
// entry of chain that has any. When all of an entry's handlers pass the
// event on with [on.Pass], it goes to the next entry that has any,
// until a handler takes it. inside is whether p is over the entries,
// for [on.Event.Inside].
func (f *Frame) offer(cmds []tea.Cmd, chain []int, k kinds, msg tea.MouseMsg, p image.Point, inside bool) []tea.Cmd {
	for _, i := range chain {
		if !has(f.handlers[i], k) {
			continue
		}
		t := f.target(i)
		var took bool
		if cmds, took = runTook(cmds, t.handlers, k, t.event(msg, p, inside)); took {
			break
		}
	}
	return cmds
}

// from returns the part of chain that starts at the entry with key k and
// continues with the entries around it, or nil when k isn't in chain.
func (f *Frame) from(chain []int, k nodeKey) []int {
	for j, i := range chain {
		if f.entries[i].key == k {
			return chain[j:]
		}
	}
	return nil
}

// dragTarget returns the first entry of chain that is selectable or has a
// drag handler, or -1. p is where the press is. A press on an inset of a
// viewport selects nothing, since it isn't on the viewport's text.
func (f *Frame) dragTarget(chain []int, p image.Point) int {
	for _, i := range chain {
		e := &f.entries[i]
		if e.selectable && e.isVP && e.vp.onInset(p.Y-e.rect.Min.Y) && !has(f.handlers[i], kindsOf(on.KindDrag)) {
			return -1
		}
		if e.selectable || has(f.handlers[i], kindsOf(on.KindDrag)) {
			return i
		}
	}
	return -1
}

// clickOutside runs the [on.ClickOutside] handlers of the nodes that take
// events at p, except for the nodes in chain, which the click is on.
func (f *Frame) clickOutside(cmds []tea.Cmd, msg tea.MouseMsg, p image.Point, chain []int, floor int) []tea.Cmd {
	k := kindsOf(on.KindClickOutside)
	for i := floor; i < len(f.entries); i++ {
		if has(f.handlers[i], k) && !slices.Contains(chain, i) {
			t := f.target(i)
			cmds = run(cmds, t.handlers, k, t.event(msg, p, false))
		}
	}
	return cmds
}

// down runs the [on.Down] handlers of every entry in chain, innermost first,
// for a button going down at p. chain holds the entries under the pointer.
func (f *Frame) down(cmds []tea.Cmd, msg tea.MouseMsg, p image.Point, chain []int) []tea.Cmd {
	k := kindsOf(on.KindDown)
	for _, i := range chain {
		if has(f.handlers[i], k) {
			t := f.target(i)
			cmds = run(cmds, t.handlers, k, t.event(msg, p, true))
		}
	}
	return cmds
}

// dragEnd is whether a drag ends with an event, and how.
type dragEnd uint8

const (
	dragGoes     dragEnd = iota // the drag goes on
	dragDone                    // the button came up
	dragCanceled                // it ends some other way
)

// dragEvent runs the drag handlers of the node being dragged, if any, for an
// event at p. chain holds the entries under the pointer. end is whether the
// drag ends with this event.
func (r *Root) dragEvent(cmds []tea.Cmd, f *Frame, msg tea.MouseMsg, p image.Point, chain []int, end dragEnd) []tea.Cmd {
	s := &r.mouse
	if s.drag == nil {
		return cmds
	}
	if p != s.dragStart && s.press.button == tea.MouseLeft {
		// Dragging is not a click on what was dragged, even when the pointer
		// comes back to where it started. It isn't half of a double click
		// either, so dragging a title bar twice in a row doesn't double
		// click it. Another button pressed meanwhile still clicks.
		s.press.ok, s.press.doubleOK = false, false
	}
	e := s.drag.event(msg, p, f.from(chain, s.drag.key) != nil)
	e.Start, e.Done, e.Canceled = s.dragStart, end != dragGoes, end == dragCanceled
	cmds, took := runTook(cmds, s.drag.handlers, kindsOf(on.KindDrag), e)
	if e.Done && took && s.press.button == tea.MouseLeft {
		s.press.drag = s.drag.key
	}
	return cmds
}

// endDrag ends the drag that is going on, if any. msg is nil for one that is
// canceled, so that a press isn't taken for the start of a drag.
func (r *Root) endDrag(cmds []tea.Cmd, f *Frame, msg tea.MouseMsg, p image.Point, chain []int, end dragEnd) []tea.Cmd {
	cmds = r.dragEvent(cmds, f, msg, p, chain, end)
	r.mouse.drag = nil
	return cmds
}

// CancelDrag cancels the drag in progress, as esc does: its [on.Drag] handler
// runs once more, with Canceled set. It returns the handler's command, and
// reports whether there was a drag. The button is still down, but moving or
// releasing it does nothing more to the node, and the release isn't a click.
//
// [Root.Key] cancels a drag with the keys of [DragKeyMap]. Call CancelDrag for
// a program that doesn't give its keys to the Root, or to end a drag for a
// reason of the program's own. Selecting text isn't a drag in this sense.
func (r *Root) CancelDrag() (tea.Cmd, bool) {
	s, f := &r.mouse, r.r.frame
	if s.drag == nil || f == nil {
		return nil, false
	}
	// A dialog that was just drawn over the node has ended the drag already.
	cmds := r.checkDrag(nil, f)
	if s.drag == nil || !has(s.drag.handlers, kindsOf(on.KindDrag)) {
		return tea.Batch(cmds...), false
	}
	if s.press.button == tea.MouseLeft {
		s.press.ok, s.press.doubleOK = false, false
	}
	return tea.Batch(r.endDrag(cmds, f, nil, s.at, nil, dragCanceled)...), true
}

// checkDrag updates the node being dragged from frame f. It cancels the drag
// when the node is gone, is animating out, or is covered by a modal layer.
func (r *Root) checkDrag(cmds []tea.Cmd, f *Frame) []tea.Cmd {
	s := &r.mouse
	if s.drag == nil {
		return cmds
	}
	// A node that is animating out keeps the handlers it had, which are told
	// that the drag ended.
	i := f.find(s.drag.key)
	if i >= 0 && !f.entries[i].leaving {
		*s.drag = f.target(i)
	}
	if i < 0 || f.entries[i].leaving || covered(f.entries, i, false) {
		return r.endDrag(cmds, f, nil, s.at, nil, dragCanceled)
	}
	return cmds
}

// covered reports whether a modal layer drawn after entry i takes
// events from some part of it. A layer that is animating out counts
// only when leaving is set. checkDrag leaves it unset, because such a
// layer passes events to the modal layer beneath it, where the drag
// began; see [Frame.hit].
func covered(entries []entry, i int, leaving bool) bool {
	for j := i + 1; j < len(entries); j++ {
		if e := &entries[j]; e.modal && (leaving || !e.leaving) && e.block.Overlaps(entries[i].vis) {
			return true
		}
	}
	return false
}

// hover runs the [on.Hover] handlers of the nodes that the pointer left and
// of those it moved onto, and records which nodes are hovered, for hover
// styles. chain holds the entries of frame f that are now under the pointer.
func (r *Root) hover(cmds []tea.Cmd, f *Frame, msg tea.MouseMsg, chain []int) []tea.Cmd {
	s, hovered := &r.mouse, r.r.hovered
	next := s.next[:0]
	if s.atOK && f != nil {
		for _, i := range chain {
			if f.entries[i].hoverable || has(f.handlers[i], hovers) {
				next = append(next, f.target(i))
			}
		}
	}
	for _, t := range hovered {
		if containsKey(next, t.key) {
			continue
		}
		// A node still in the frame has new handlers. A node that is gone
		// keeps its last ones, and so does a node that no longer takes
		// input, such as one in a layer animating out. An on.Hover that was
		// told the pointer came is therefore always told that it left.
		if f != nil {
			if i := f.find(t.key); i >= 0 && !f.entries[i].leaving {
				t = f.target(i)
			}
		}
		cmds = run(cmds, t.handlers, hovers, t.event(msg, s.at, false))
	}
	// The pointer leaves the innermost node first, and enters it last.
	for i := len(next) - 1; i >= 0; i-- {
		if t := &next[i]; !containsKey(hovered, t.key) {
			cmds = run(cmds, t.handlers, hovers, t.event(msg, s.at, true))
		}
	}
	clear(hovered)
	r.r.hovered, s.next = next, hovered[:0]
	return cmds
}

func containsKey(ts []mouseTarget, k nodeKey) bool {
	return slices.ContainsFunc(ts, func(t mouseTarget) bool { return t.key == k })
}

// ClickAt runs the handlers for a click of the left button at x, y, and
// returns their commands. The click is a press and a release with nothing
// drawn between them. ClickAt is for tests, which can also pass any
// [tea.MouseMsg] to [Root.Update].
func (r *Root) ClickAt(x, y int) tea.Cmd {
	return tea.Batch(
		r.route(r.r.frame, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}),
		r.route(r.r.frame, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}),
	)
}

// Click runs the handlers for a click of the left button on the node with ID
// id, as [Root.ClickAt] does. It clicks the middle of the part of the node
// that is on screen. It reports whether the node is on screen.
func (r *Root) Click(id ID) (tea.Cmd, bool) {
	f := r.r.frame
	i := f.index(id)
	if i < 0 || f.entries[i].vis.Empty() {
		return nil, false
	}
	v := f.entries[i].vis
	return r.ClickAt((v.Min.X+v.Max.X-1)/2, (v.Min.Y+v.Max.Y-1)/2), true
}

// ThrottleMouse returns a filter for [tea.WithFilter] that drops wheel and
// motion events arriving less than every after the last one of the same kind
// that was let through. Use it when the terminal sends these events faster
// than frames can be drawn, because each event let through costs a frame.
//
// A dropped event is not made up for. The wheel scrolls less, and when the
// pointer stops right after a dropped event, hover isn't updated until the
// pointer moves again.
func ThrottleMouse(every time.Duration) func(tea.Model, tea.Msg) tea.Msg {
	var wheel, motion time.Time
	return func(_ tea.Model, msg tea.Msg) tea.Msg {
		var last *time.Time
		switch msg.(type) {
		case tea.MouseWheelMsg:
			last = &wheel
		case tea.MouseMotionMsg:
			last = &motion
		default:
			return msg
		}
		now := time.Now()
		if now.Sub(*last) < every {
			return nil
		}
		*last = now
		return msg
	}
}
