// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// FocusKeyMap holds the keys that move the focus and press the focused node,
// for [Root.Key] and [Focus.HandleKey]. Rebind them by ID with [WithKeymap].
type FocusKeyMap struct {
	// Next moves the focus to the next node, as [Focus.Next] does.
	Next key.Binding
	// Prev moves the focus to the previous node, as [Focus.Prev] does.
	Prev key.Binding
	// Press runs the [on.Press] handlers of the focused node.
	Press key.Binding
}

// DefaultFocusKeyMap returns the default focus keys: tab and shift+tab
// move the focus, and enter and space press the focused node. Short
// help leaves out shift+tab, because it is only the reverse of tab
// (see [key.Binding.Secondary]).
func DefaultFocusKeyMap() FocusKeyMap {
	return FocusKeyMap{
		Next:  key.New("focus.next", "next", "tab"),
		Prev:  key.New("focus.prev", "previous", "shift+tab").WithSecondary(),
		Press: key.New("focus.press", "press", "enter", "space"),
	}
}

// defaultFocusKeys is [DefaultFocusKeyMap], for [Focus.HandleKey]. It is
// registered so that a [key.Map] knows its IDs.
var defaultFocusKeys = key.Register(DefaultFocusKeyMap())

// SequenceKeyMap holds the keys that work while a key sequence waits for its
// next key, for [Root.Key]. Except for Cancel, they take a key only when no
// binding continues the sequence with it, so "space ?" still runs where it's
// bound. Rebind them by ID with [WithKeymap].
type SequenceKeyMap struct {
	// Cancel drops the keys pressed so far. It takes its key before any
	// binding that continues the sequence with that key.
	Cancel key.Binding
	// Back drops the last key pressed, like going up a level in a which-key
	// popup. Dropping the only key ends the wait.
	Back key.Binding
	// Hint shows the hints of the sequence, which are the keys that continue
	// it, at once instead of after the delay given to [Root.SetKeyHints]. It
	// works only while hints are on.
	Hint key.Binding
}

// DefaultSequenceKeyMap returns the default sequence keys: esc cancels,
// backspace goes back a key, and ? shows the hints.
func DefaultSequenceKeyMap() SequenceKeyMap {
	return SequenceKeyMap{
		Cancel: key.New("keys.cancel", "cancel", "esc"),
		Back:   key.New("keys.back", "back", "backspace"),
		Hint:   key.New("keys.hint", "show keys", "?"),
	}
}

// Registered so that a [key.Map] knows the IDs of the sequence keys.
var _ = key.Register(DefaultSequenceKeyMap())

// WithSequenceKeys sets the keys that work while a sequence waits, replacing
// [DefaultSequenceKeyMap]. To turn one off, set its Disabled field.
func WithSequenceKeys(km SequenceKeyMap) Option { return func(c *config) { c.seqKeys = &km } }

// DragKeyMap holds the keys that work while the user drags a node that has an
// [on.Drag] handler, for [Root.Key]. Rebind them by ID with [WithKeymap].
//
// They take a key before everything else, so a dialog around the node doesn't
// close. [Root.Bindings] lists them only where a component shows them with
// [key.Show], as [DefaultDragKeyMap] with the keymap applied. To have that list
// follow another key, rebind it with [WithKeymap] rather than [WithDragKeys].
type DragKeyMap struct {
	// Cancel ends the drag, and puts back what it moved (see [on.Drag]).
	Cancel key.Binding
}

// DefaultDragKeyMap returns the default drag keys: esc cancels the drag.
func DefaultDragKeyMap() DragKeyMap {
	return DragKeyMap{Cancel: key.New("drag.cancel", "cancel drag", "esc")}
}

// Registered so that a [key.Map] knows the IDs of the drag keys.
var _ = key.Register(DefaultDragKeyMap())

// WithDragKeys sets the keys that work during a drag, replacing
// [DefaultDragKeyMap]. To turn one off, set its Disabled field.
func WithDragKeys(km DragKeyMap) Option { return func(c *config) { c.dragKeys = &km } }

// WithKeymap looks up every binding that [Root.Key] routes and
// [Root.Bindings] lists in lk, such as a [key.Map] of the user's keys. A
// binding rebound by ID is then rebound wherever it is used, and so are the
// focus keys. Later changes to a Map take effect too.
func WithKeymap(lk key.Lookup) Option { return func(c *config) { c.keymap = lk } }

// WithKeyTimeout sets how long [Root.Key] waits for the next key of a
// sequence, such as the second "g" of "g g". The default is one second.
//
// When the time runs out, a binding on the keys pressed so far runs, for
// example when "g" is bound too. If there is none, the keys are dropped, or
// with hints on (see [Root.SetKeyHints]), the sequence keeps waiting for its
// next key.
func WithKeyTimeout(d time.Duration) Option { return func(c *config) { c.keyTimeout = d } }

// WithFocusKeys sets the keys with which [Root.Key] moves the focus and
// presses the focused node, replacing [DefaultFocusKeyMap]. To turn one off,
// set its Disabled field.
func WithFocusKeys(km FocusKeyMap) Option { return func(c *config) { c.focusKeys = &km } }

// keyState is what a Root keeps between key presses.
type keyState struct {
	lookup  key.Lookup
	timeout time.Duration
	focus   FocusKeyMap
	seqKeys SequenceKeyMap
	drag    DragKeyMap

	// hintDelay is how long a sequence waits before its hints show. It is
	// negative while hints are off. hinting is whether the hints show now.
	hintDelay time.Duration
	hinting   bool

	// pending holds the keys of a sequence pressed so far. seq numbers the
	// waits, so that the end of an earlier wait is not taken for the end of
	// this one.
	pending []tea.KeyPressMsg
	seq     int

	// drawing is set while [Root.Render] draws. read is what [Root.Bindings]
	// returned during that time, which describes the frame before. It is
	// valid only when readOK is set.
	drawing bool
	read    []KeyScope
	readOK  bool
}

// keyTimeoutMsg ends the wait for the next key of a sequence.
type keyTimeoutMsg struct {
	root *Root
	seq  int
}

// keyHintMsg ends the delay before a sequence's hints show.
type keyHintMsg struct {
	root *Root
	seq  int
}

// Key gives msg, if it is a key press, to the key handlers of the last frame
// drawn (see [TextNode.Keys]). It returns their command, and reports whether
// a handler used the key.
//
// [Root.Update] calls Key for a model that gives it every message. Call Key
// yourself, instead of Update, to take some keys before the layout does, or
// to handle the keys it didn't use:
//
//	case tea.KeyPressMsg:
//		if msg.String() == "ctrl+z" {
//			return m, tea.Suspend // a key the model takes before anything else
//		}
//		cmd, used := m.ui.Key(msg)
//		if !used {
//			cmd = tea.Batch(cmd, m.key(msg)) // keys nothing in the layout used
//		}
//		return m, cmd // not to Update too, which would press it again
//
// Return the command even when the key wasn't used. A key that interrupts a
// sequence can go unused after the binding on the earlier keys ran.
//
// Keys go to the focused node first (see [WithFocus]). They then go outward
// to each node around it, up to the modal layer it is in or the root, so the
// innermost binding of a key wins.
//
// A node that can't take focus, such as a table, a banner or a popup menu,
// takes keys wherever the focus is, unless it is inside a focusable node
// or a muted box (see [BoxNode.MuteKeys]) that isn't on that path. It joins the path just before the nearest node
// around it that is on the path. With nothing focused, only nodes like these
// take keys, and only those inside the topmost modal layer if one is open.
//
// Along the path, a key is offered in this order:
//
//  1. A node that captures every key ([key.CaptureAll]), such as an open
//     dropdown, and the nodes inside it, take the key first. Of several, that
//     is the one on top, so a menu goes before the embedded terminal under it.
//  2. Bindings with [key.Binding.Priority] come next, on any node of the
//     path, even past a modal layer. A node that captures text
//     ([key.CaptureText]) takes text before these bindings, but not chords.
//  3. Every node then takes its turn, innermost first. Each runs its
//     handlers in the order they were given. The focused node is pressed by
//     [FocusKeyMap.Press] after its own handlers. Of the nodes that join the
//     path at the same place, one that captures text takes text first, so an
//     open filter gets the letters that a button beside it is bound to.
//  4. The focus keys that move the focus come last, as in [Focus.HandleKey].
//
// While the user drags a node, esc cancels the drag, and nothing else gets
// that key (see [DragKeyMap]).
//
// A handler can leave a key to the next handler. One made by [key.Do] does
// so by returning [on.Pass], and one made by [key.Func] by reporting that it
// didn't use the key.
//
// A key that starts a sequence, such as the first "g" of "g g", is taken,
// and the next keys finish the sequence. While a sequence waits,
// [Root.Pending] reports the keys pressed so far. Esc drops them, and
// backspace drops the last one (see [SequenceKeyMap]). When a key doesn't
// continue the sequence, the binding on the earlier keys runs, if one still
// works, and then the key is handled on its own.
//
// [Root.Update] calls Key with each key press. A program that calls Key
// itself must therefore keep key presses from Update, and still pass it
// every other message. Those messages end a sequence's wait (see
// [WithKeyTimeout]) and show its hints (see [Root.SetKeyHints]).
func (r *Root) Key(msg tea.Msg) (tea.Cmd, bool) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil, false
	}
	cmd, used := r.pressKey(k)
	return tea.Batch(cmd, r.update(k)), used
}

// pressKey gives k to the key handlers, as described by [Root.Key].
func (r *Root) pressKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if r.r.frame == nil {
		return nil, false
	}
	if r.r.focus != nil {
		r.r.focus.sawKey()
	}
	var canceled tea.Cmd
	if r.mouse.drag != nil && r.DragKeys().Cancel.Matches(k) {
		var ok bool
		if canceled, ok = r.CancelDrag(); ok {
			return canceled, true
		}
	}
	cmd, used := r.pressKeys(k)
	return tea.Batch(canceled, cmd), used
}

// pressKeys gives k to the key handlers, along with the keys of the sequence
// that is waiting, if any.
func (r *Root) pressKeys(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if len(r.keys.pending) == 0 {
		return r.press([]tea.KeyPressMsg{k})
	}
	pending := r.keys.pending
	sk := r.SequenceKeys()
	if sk.Cancel.Matches(k) {
		r.clearPending()
		return nil, true
	}
	// The hints stay while the sequence goes on, and are hidden when
	// it ends.
	r.keys.pending = nil
	if cmd, used := r.press(append(slices.Clip(pending), k)); used {
		if len(r.keys.pending) == 0 {
			r.clearPending()
		}
		return cmd, true
	}
	switch {
	case sk.Back.Matches(k) && len(pending) > 1:
		return r.wait(pending[:len(pending)-1]), true
	case sk.Back.Matches(k):
		r.clearPending()
		return nil, true
	case r.keys.hintDelay >= 0 && sk.Hint.Matches(k):
		r.keys.pending, r.keys.hinting = pending, true
		return nil, true
	}
	// k doesn't continue the sequence. Run a binding on the keys before k,
	// if there is one, then handle k on its own.
	r.clearPending()
	cmd := r.finish(pending)
	next, used := r.press([]tea.KeyPressMsg{k})
	return tea.Batch(cmd, next), used
}

// Pending returns the keys pressed so far of the sequence that is
// waiting, written as a sequence is, such as "space f". It returns ""
// when none is waiting. Show the keys in a pending-keys indicator with
// [key.Format] or [key.Kbd], and find the bindings that continue the
// sequence with [key.HasPrefix].
func (r *Root) Pending() string {
	var sb strings.Builder
	for i, k := range r.keys.pending {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(k.String())
	}
	return sb.String()
}

// Hinting reports whether to show hints for the sequence that is waiting,
// such as a which-key popup of the keys that continue [Root.Pending]. It is
// true when hints are on (see [Root.SetKeyHints]), and either their delay
// has passed or [SequenceKeyMap.Hint] was pressed.
//
// With hints on, a sequence waits for its next key without a timeout,
// because its hints show. The exception is when the keys pressed so far have
// a binding of their own, such as "g" beside "g g". That binding still runs
// when the wait ends.
func (r *Root) Hinting() bool { return r.keys.hinting && len(r.keys.pending) > 0 }

// SetKeyHints turns on hints for sequences, for example for a which-key
// popup. Hints show once a sequence has waited delay for its next key, or at
// once when [SequenceKeyMap.Hint] is pressed (see [Root.Hinting]).
//
// A negative delay turns hints off, which is the default. It also leaves the
// Hint key to the bindings, and ends any sequence that is waiting.
func (r *Root) SetKeyHints(delay time.Duration) {
	r.keys.hintDelay = delay
	if delay < 0 {
		r.clearPending()
	}
}

// SetPending sets the keys of the waiting sequence to seq, as though they
// had been pressed, and returns the command that ends the wait for the next
// key. seq is written as a sequence is, such as "space g". An empty seq ends
// the wait. A seq that isn't [key.Valid] does nothing.
//
// Use it for clicks in a which-key popup, to go into a group or back out of
// it. If the hints were showing, they stay.
func (r *Root) SetPending(seq string) tea.Cmd {
	if seq == "" {
		r.clearPending()
		return nil
	}
	strokes, err := key.Parse(seq)
	if err != nil {
		return nil
	}
	pressed := make([]tea.KeyPressMsg, len(strokes))
	for i, s := range strokes {
		pressed[i] = s.Msg()
	}
	return r.wait(pressed)
}

// SequenceKeys returns the keys that work while a sequence waits, after
// applying the keymap (see [WithSequenceKeys] and [WithKeymap]). Use it to
// show them, for example in a which-key popup.
func (r *Root) SequenceKeys() SequenceKeyMap {
	sk := r.keys.seqKeys
	return SequenceKeyMap{Cancel: r.resolve(sk.Cancel), Back: r.resolve(sk.Back), Hint: r.resolve(sk.Hint)}
}

// DragKeys returns the keys that work during a drag, after applying the keymap
// (see [WithDragKeys] and [WithKeymap]). Use it to show them in a hint.
func (r *Root) DragKeys() DragKeyMap {
	return DragKeyMap{Cancel: r.resolve(r.keys.drag.Cancel)}
}

// KeyScope lists the bindings of one node on the path that keys take.
// [Root.Bindings] returns it.
type KeyScope struct {
	// ID is the node's ID, or "" for a node without one.
	ID ID
	// Modal is set for a modal layer. Only priority bindings are reached
	// past it.
	Modal bool
	// Bindings are the node's bindings, and those of the nodes without IDs
	// that are listed with it (see [Root.Bindings]). They are in layout
	// order, and in the order they were given within each node. The keymap
	// has been applied to them. Past a modal layer, only those with
	// [key.Binding.Priority] are listed.
	Bindings []KeyBinding
}

// KeyBinding is a binding listed by [Root.Bindings].
type KeyBinding struct {
	key.Binding

	// Active reports whether the binding works now, which is when it has
	// no [key.Handler.When] or its When reports true. Help shows only
	// active bindings.
	Active bool
	// Shadowed reports whether none of the binding's keys reach it. Earlier
	// bindings may take them all, a focused node that captures text may type
	// them, or an earlier [key.Swallow] may take every key.
	//
	// When only some keys are taken, Shadowed is false. Keys then holds only
	// the keys that still reach the binding, and [key.Binding.Help] is
	// cleared, so that help shows a key that works.
	Shadowed bool
}

// Bindings returns the bindings that keys reach in the last frame drawn. Use
// it to build help, a which-key popup, a command palette or a footer. Run
// one of the bindings with [Root.Run].
//
// The bindings are grouped by node, innermost first, in the order [Root.Key]
// gives the nodes keys. The focus keys come at the end of the outermost node
// that ordinary keys reach. A node without an ID that takes keys wherever
// the focus is, such as a button's own key, doesn't get a scope of its own.
// Its bindings are listed, in layout order, with the nearest node around it
// that has an ID or that the focused node is in.
//
// Bindings made with [key.Show] are listed too, and one whose
// [key.Handler.When] is false is listed as inactive. A binding that is
// turned off ([key.Binding.Disabled]) or has no keys isn't listed, because
// it takes no keys.
//
// Call Bindings while the layout is laid out, in a [LayoutFunc] or a
// component's Layout. If the bindings changed with the frame, [Root.Render]
// then draws the frame again, so that the list matches the frame drawn. They
// change, for example, when a key, a click or a timer opens a dialog or
// moves the focus. Called earlier, while the layout is still being built,
// Bindings lists those of the frame before.
func (r *Root) Bindings() []KeyScope {
	out := r.bindings()
	if r.keys.drawing {
		r.keys.read, r.keys.readOK = out, true
	}
	return out
}

// bindings returns the list for [Root.Bindings]. It takes the steps a
// key goes through, marks shadowed bindings in that order, and groups
// the bindings by node along the path. Each node's are in the order they
// were given.
func (r *Root) bindings() []KeyScope {
	f := r.r.frame
	if f == nil {
		return nil
	}
	kr := r.keyRoute(f)
	steps := r.keySteps(&kr, false)

	rows := keyRows(steps, kr.typed())

	// The focus keys that move the focus go at the end of the home node's
	// bindings, or in a scope of their own when there is no home node.
	byEntry := map[int][]int{} // the steps of each entry, with the focus keys' at -1
	for n, st := range steps {
		// A binding that is turned off or has no keys takes no keys, so it
		// isn't listed.
		if !st.h.IsFunc() && st.b.Enabled() {
			byEntry[st.entry] = append(byEntry[st.entry], n)
		}
	}
	// A node without an ID that keys reach wherever the focus is, such as a
	// button's own key, doesn't get a scope of its own. It is listed with
	// the nearest node around it that has an ID, is a modal layer, or is on
	// the focus path, so that help lists it where it belongs. The nodes of a
	// scope are listed in layout order, each with its handlers in the order
	// they were given.
	named := func(i int) bool {
		e := &f.entries[i]
		chain := slices.Contains(kr.path, i) && !slices.Contains(kr.joined, i)
		return !e.id.IsZero() || e.modal || chain
	}
	owner := func(i int) int {
		for i >= 0 && !named(i) {
			i = f.entries[i].parent
		}
		return i // -1 when there is none, which makes an unnamed scope of its own
	}
	// A scope is placed where its own node is on the path, innermost first.
	// If its own node isn't on the path, the first of its nodes decides.
	var order []int
	members := map[int][]int{}
	at := map[int]int{}
	for n, i := range kr.path {
		o := owner(i)
		if _, ok := members[o]; !ok {
			order = append(order, o)
			at[o] = n
		}
		if o == i {
			at[o] = n
		}
		members[o] = append(members[o], i)
	}
	slices.SortStableFunc(order, func(a, b int) int { return at[a] - at[b] })

	var out []KeyScope
	homeListed := false
	for _, o := range order {
		var mine []int
		home := false
		for _, i := range members[o] {
			mine = append(mine, byEntry[i]...)
			home = home || i == kr.home
		}
		slices.SortStableFunc(mine, func(a, b int) int {
			if c := steps[a].entry - steps[b].entry; c != 0 {
				return c
			}
			return steps[a].index - steps[b].index
		})
		if home {
			mine = append(mine, byEntry[-1]...)
			homeListed = true
		}
		s := KeyScope{}
		if o >= 0 {
			s.ID, s.Modal = f.entries[o].id, f.entries[o].modal
		}
		for _, n := range mine {
			s.Bindings = append(s.Bindings, rows[n])
		}
		if len(s.Bindings) > 0 {
			out = append(out, s)
		}
	}
	if !homeListed && len(byEntry[-1]) > 0 {
		s := KeyScope{}
		for _, n := range byEntry[-1] {
			s.Bindings = append(s.Bindings, rows[n])
		}
		out = append(out, s)
	}
	return out
}

// keyRows returns the bindings of steps as [Root.Bindings] lists them, one
// per step. typed reports whether a node that captures text takes text keys
// before the bindings of entry do.
func keyRows(steps []keyStep, typed func(entry int) bool) []KeyBinding {
	// A key shadows a binding when an earlier step takes the key. A step of
	// an earlier node also shadows a sequence when it takes the sequence's
	// first keys, because it then never waits for the rest. A binding that
	// is only shown takes no keys, so it shadows nothing.
	seen := map[string]int{} // the turn that takes each key
	swallowed := false       // whether an earlier handler takes every key
	rows := make([]KeyBinding, len(steps))
	for n, st := range steps {
		kb := KeyBinding{Binding: st.b, Active: st.b.Enabled() && st.h.Active()}
		switch {
		case st.h.Swallows():
			swallowed = swallowed || st.h.Active()
		case swallowed && kb.Active && !st.h.IsFunc():
			kb.Shadowed = len(kb.Keys) > 0
		case kb.Active && !st.h.IsFunc():
			text := typed(st.entry)
			var reach []string // the keys that nothing earlier takes
			for _, k := range kb.Keys {
				strokes := strings.Fields(k)
				norm := strings.Join(strokes, " ")
				_, taken := seen[norm]
				for i := 1; i < len(strokes) && !taken; i++ {
					t, ok := seen[strings.Join(strokes[:i], " ")]
					taken = ok && t != st.turn
				}
				if !taken && (!text || !key.TypesText(k)) {
					reach = append(reach, k)
				}
				// A key that's typed before it gets here is left for the
				// bindings that do get it, which can come later in steps.
				if _, ok := seen[norm]; !ok && !st.h.Shows() && (!text || !key.TypesText(k)) {
					seen[norm] = st.turn
				}
			}
			kb.Shadowed = len(reach) == 0 && len(kb.Keys) > 0
			if !kb.Shadowed && len(reach) < len(kb.Keys) {
				// List only the keys that reach the binding, because help
				// shows them.
				kb.Keys, kb.Help = reach, ""
			}
		}
		rows[n] = kb
	}
	return rows
}

// Run runs the binding with id as though its key were pressed, for example
// from a command palette or a menu. The binding must be one that keys reach
// in the last frame drawn. Run reports whether a binding ran and used the
// key. The IDs of the focus keys work too.
func (r *Root) Run(id string) (tea.Cmd, bool) {
	if r.r.frame == nil {
		return nil, false
	}
	kr := r.keyRoute(r.r.frame)
	for _, st := range r.keySteps(&kr, false) {
		if st.h.IsFunc() || st.h.Shows() || st.b.ID != id || !st.b.Enabled() || !st.h.Active() {
			continue
		}
		if cmd, used := st.h.Run(); used {
			return cmd, true
		}
	}
	return nil, false
}

// runNextMsg asks root's Update to run the binding with id.
type runNextMsg struct {
	root *Root
	id   string
}

// RunNext returns a command that runs the binding with id in the next frame,
// rather than in the one on screen. Bubble Tea draws the model again before
// the command's message reaches [Root.Update], which then runs the binding
// as [Root.Run] does.
//
// Use it in something that closes as it runs a binding, such as a command
// palette or a help screen. Its modal layer keeps keys from the binding
// until the layer is gone.
func (r *Root) RunNext(id string) tea.Cmd {
	msg := runNextMsg{root: r, id: id}
	return func() tea.Msg { return msg }
}

// runNext runs the binding that a command of [Root.RunNext] asked for.
func (r *Root) runNext(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(runNextMsg); ok && m.root == r {
		cmd, _ := r.Run(m.id)
		return cmd
	}
	return nil
}

// keyRoute is the path keys take in a frame.
type keyRoute struct {
	f *Frame
	// path are the entries keys go to, innermost first.
	path []int
	// stop is how many entries of path ordinary bindings reach. It ends
	// after the first modal layer, whose own bindings are reached too.
	stop int
	// all is the index in path of the topmost node that captures every key,
	// or -1. text is that of the innermost one that captures text.
	all, text int
	// typing is path in the order it's offered text while a node captures text.
	// A node that captures every key goes first, with those inside it. Of the
	// nodes that joined the path at the same place, so does the one that captures
	// text.
	typing []int
	// focus is the entry of the focused node, or -1 when that node isn't on
	// the path.
	focus int
	// home is the entry the focus keys are listed with, or -1.
	home int
	// joined holds the entries on path that are neither the focused node nor
	// around it. They can't take focus, and take keys wherever the focus is.
	joined []int
}

// typed returns a function that reports whether a node that captures text takes
// text before the bindings of entry do. Those on plain text then never run from
// the keyboard. The focus keys, whose entry is -1, come after every node.
func (kr *keyRoute) typed() func(entry int) bool {
	if kr.text < 0 {
		return func(int) bool { return false }
	}
	ahead := make([]bool, len(kr.f.entries))
	for _, i := range kr.typing {
		ahead[i] = true
		if i == kr.path[kr.text] {
			break
		}
	}
	return func(entry int) bool { return entry < 0 || !ahead[entry] }
}

// typingOrder returns the order of [keyRoute.typing]. inner is the focus path, up
// to a modal layer.
func (kr *keyRoute) typingOrder(inner []int) []int {
	if kr.text < 0 {
		return kr.path
	}
	// The nodes that joined at the same place as the one that captures text are
	// next to it, up to the nearest node of the focus path.
	from := kr.text
	for from > 0 && !slices.Contains(inner, kr.path[from-1]) {
		from--
	}
	order := slices.Clone(kr.path)
	kr.f.first(order[from:kr.text+1], kr.path[kr.text])
	if kr.all >= 0 {
		kr.f.first(order[:kr.stop], kr.path[kr.all])
	}
	return order
}

// first moves the entries of path that are node or inside it to its front, and
// keeps the order otherwise.
func (f *Frame) first(path []int, node int) {
	var rest []int
	n := 0
	for _, i := range path {
		if f.within(i, node) {
			path[n] = i
			n++
		} else {
			rest = append(rest, i)
		}
	}
	copy(path[n:], rest)
}

func (r *Root) keyRoute(f *Frame) keyRoute {
	kr := keyRoute{f: f, all: -1, text: -1, focus: -1}
	modal := -1
	for i := len(f.entries) - 1; i >= 0; i-- {
		if e := &f.entries[i]; e.modal && !e.leaving {
			modal = i
			break
		}
	}
	start := -1
	if fo := r.r.focus; fo != nil {
		if i := f.index(fo.Current()); i >= 0 && (modal < 0 || f.within(i, modal)) {
			start, kr.focus = i, i
		} else if sc := f.index(fo.Scope()); sc >= 0 && (modal < 0 || f.within(sc, modal)) {
			start = sc
		}
	}
	if start < 0 {
		start = modal
	}
	var chain []int // the focused node and the nodes around it, innermost first
	for i := start; i >= 0; i = f.entries[i].parent {
		chain = append(chain, i)
	}
	stop := len(chain)
	for n, i := range chain {
		if f.entries[i].modal {
			stop = n + 1
			break
		}
	}
	inner, outer := chain[:stop], chain[stop:]

	joins := f.unfocusable(chain, stop, modal)
	for n, i := range inner {
		kr.path = append(kr.path, joins[n]...)
		kr.path = append(kr.path, i)
	}
	kr.path = append(kr.path, joins[len(inner)]...)
	for _, js := range joins {
		kr.joined = append(kr.joined, js...)
	}
	kr.stop = len(kr.path)
	kr.path = append(kr.path, outer...)

	// The focus keys are listed with the outermost node of the focus path
	// that ordinary keys reach. With no focus path, they are listed with the
	// outermost node on the path.
	kr.home = -1
	if len(inner) > 0 {
		kr.home = inner[len(inner)-1]
	} else {
		for _, i := range kr.path[:kr.stop] {
			if f.entries[i].parent < 0 {
				kr.home = i
			}
		}
	}

	for n, i := range kr.path[:kr.stop] {
		level := key.CaptureNone
		for _, h := range f.keys[i] {
			if c := h.Capture(); c != key.CaptureNone && h.Active() {
				level = c
			}
		}
		switch {
		case level == key.CaptureAll && (kr.all < 0 || i > kr.path[kr.all]):
			// Entries are in the order they're drawn, and a node comes after
			// those around it. So this is the innermost one too, if one is
			// inside the other.
			kr.all = n
		case level == key.CaptureText && kr.text < 0:
			kr.text = n
		}
	}
	kr.typing = kr.typingOrder(inner)
	return kr
}

// unfocusable finds the nodes with keys that take them wherever the focus
// is, such as a table, a banner or a popup menu. These can't take focus, and
// aren't in a muted box or inside a focusable node that is off the path.
//
// chain is the focused node and the nodes around it, and stop is how many of
// them ordinary keys reach. The result groups the nodes by where they join
// the path. For n below stop, group n holds the nodes that go before
// chain[n], the nearest node around them on the path. Group stop holds those
// that go at the end. Each group is innermost and topmost first. When modal
// is an open modal layer, only the nodes inside it are included.
func (f *Frame) unfocusable(chain []int, stop, modal int) [][]int {
	joins := make([][]int, stop+1)
	for _, i := range slices.Backward(f.keyed) {
		e := &f.entries[i]
		if e.focusable || e.muted || e.leaving || slices.Contains(chain, i) || (modal >= 0 && !f.within(i, modal)) {
			continue
		}
		at := stop
		for p := e.parent; p >= 0; p = f.entries[p].parent {
			if n := slices.Index(chain[:stop], p); n >= 0 {
				at = n
				break
			}
			if f.entries[p].focusable || f.entries[p].muted {
				at = -1
				break
			}
		}
		if at >= 0 {
			joins[at] = append(joins[at], i)
		}
	}
	return joins
}

// KeysIn returns the key handlers of the nodes inside the node with id that take
// keys while it has the focus. Those are the nodes that can't take focus
// themselves, and aren't inside another node that can or in a muted box (see
// [BoxNode.MuteKeys]). They're in the order that [Root.Key] gives them keys. The
// node's own handlers aren't among them.
//
// Use it in the HandleKey method of a component that shows what the program gives
// it, so that keys bound there also work in a program that routes keys itself
// (see [key.Run]):
//
//	func (l *List) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
//		return key.Run(k, append(f.KeysIn(l.id), l.handlers()...)...)
//	}
//
// It returns nil when no node has the ID.
func (f *Frame) KeysIn(id ID) []key.Handler {
	at := f.index(id)
	if at < 0 || f.entries[at].leaving {
		return nil
	}
	var out []key.Handler
	for _, i := range f.unfocusable([]int{at}, 1, -1)[0] {
		out = append(out, f.keys[i]...)
	}
	return out
}

// keyStep is a handler and its place in the order in which handlers get
// a key.
type keyStep struct {
	h key.Handler
	b key.Binding // the handler's binding, with the keymap applied
	// turn numbers the node's turn. A binding waits for more keys when a
	// longer sequence that starts with its keys is bound in the same turn.
	turn int
	// entry is the entry the handler is on, and index is the handler's
	// position among that entry's handlers. For the focus keys, entry is -1.
	entry, index int
}

// keySteps returns the handlers of kr in the order a key goes to them. text
// is whether the key, or the first key of a sequence, types text:
//
//  1. the node that captures every key and the nodes inside it;
//  2. the priority bindings of every node, unless text is set and a node
//     captures text;
//  3. every node's handlers, innermost first, without the priority bindings
//     that already had their turn, and with the focused node's press after
//     its own handlers. For text, they are in the order of [keyRoute.typing];
//  4. the focus keys that move the focus.
func (r *Root) keySteps(kr *keyRoute, text bool) []keyStep {
	f, fo, fk := kr.f, r.r.focus, r.FocusKeys()
	path := kr.path
	if text {
		path = kr.typing
	}
	var out []keyStep
	turn := 0
	add := func(n int, onlyPriority, skipPriority bool) {
		i := path[n]
		hs := f.keys[i]
		for j, h := range hs {
			b, ok := h.Binding()
			switch {
			case h.IsFunc():
				if onlyPriority {
					continue
				}
			case !ok:
				continue
			default:
				b = r.resolve(b)
				if (onlyPriority && !b.Priority) || (skipPriority && b.Priority) {
					continue
				}
			}
			out = append(out, keyStep{h: h, b: b, turn: turn, entry: i, index: j})
		}
		if i == kr.focus && !onlyPriority && fo.pressable(f) {
			out = append(out, keyStep{h: pressHandler(f, fo, fk.Press), b: fk.Press, turn: turn, entry: i, index: len(hs)})
		}
		turn++
	}

	// A node that captures every key takes its turn first, with the nodes
	// inside it.
	early := make([]bool, len(path))
	if kr.all >= 0 {
		at := kr.path[kr.all]
		for n, i := range path[:kr.stop] {
			if f.within(i, at) {
				early[n] = true
				add(n, false, false)
			}
		}
	}
	priority := !text || kr.text < 0
	if priority {
		for n := range path {
			if !early[n] {
				add(n, true, false)
			}
		}
	}
	for n := range path[:kr.stop] {
		if !early[n] {
			add(n, false, priority)
		}
	}
	if fo != nil {
		next := key.Do(fk.Next, func() tea.Cmd { fo.Next(f); return nil })
		prev := key.Do(fk.Prev, func() tea.Cmd { fo.Prev(f); return nil })
		out = append(out,
			keyStep{h: next, b: fk.Next, turn: turn, entry: -1, index: 0},
			keyStep{h: prev, b: fk.Prev, turn: turn, entry: -1, index: 1},
		)
	}
	return out
}

// pressHandler returns the handler of b that presses the node focused in f,
// as [FocusKeyMap.Press] does. It passes the key on when the node no longer
// has the focus, because an earlier handler may have moved it.
func pressHandler(f *Frame, fo *Focus, b key.Binding) key.Handler {
	id := fo.Current()
	return key.Do(b, func() tea.Cmd {
		if fo.Is(id) {
			if cmd, used := fo.press(f); used {
				return cmd
			}
		}
		return on.Pass
	})
}

// press gives the keys pressed, a single key or the keys of a sequence, to
// the handlers of the last frame drawn, in turn. It reports whether a
// handler used them, or they start a sequence that waits for its next key.
// Whether the first key types text decides the order of the handlers.
func (r *Root) press(pressed []tea.KeyPressMsg) (tea.Cmd, bool) {
	kr := r.keyRoute(r.r.frame)
	steps := r.keySteps(&kr, key.IsText(pressed[0]))
	// kept holds the commands of raw handlers that didn't use the key, such
	// as the one that makes a text input's cursor blink again. They run
	// whichever handler uses the key.
	var kept []tea.Cmd
	done := func(cmd tea.Cmd, used bool) (tea.Cmd, bool) {
		if len(kept) == 0 {
			return cmd, used
		}
		return tea.Batch(append(kept, cmd)...), used
	}
	for _, st := range steps {
		if !st.h.Active() || st.h.Shows() {
			continue
		}
		if st.h.IsFunc() {
			// Raw handlers take single keys, not the rest of a sequence.
			if len(pressed) == 1 {
				cmd, used := st.h.Handle(pressed[0])
				if used {
					return done(cmd, true)
				}
				if cmd != nil {
					kept = append(kept, cmd)
				}
			}
			continue
		}
		switch st.b.Match(pressed...) {
		case key.Partial:
			return done(r.wait(pressed), true)
		case key.Full:
			if startsSequence(steps, st.turn, pressed) {
				return done(r.wait(pressed), true)
			}
			if cmd, used := st.h.Run(); used {
				return done(cmd, true)
			}
		case key.NoMatch:
		}
	}
	return done(nil, false)
}

// startsSequence reports whether pressed is the start of a longer sequence
// bound in the same turn, on a binding that works now. A binding on pressed
// alone waits for that sequence.
func startsSequence(steps []keyStep, turn int, pressed []tea.KeyPressMsg) bool {
	for _, st := range steps {
		if st.turn == turn && st.h.Active() && !st.h.Shows() && !st.h.IsFunc() && st.b.Match(pressed...) == key.Partial {
			return true
		}
	}
	return false
}

// ending returns the handlers of the bindings on exactly the keys pressed
// that work now. [Root.finish] tries them in turn.
func (r *Root) ending(pressed []tea.KeyPressMsg) []key.Handler {
	kr := r.keyRoute(r.r.frame)
	var out []key.Handler
	for _, st := range r.keySteps(&kr, key.IsText(pressed[0])) {
		if !st.h.IsFunc() && !st.h.Shows() && st.h.Active() && st.b.Match(pressed...) == key.Full {
			out = append(out, st.h)
		}
	}
	return out
}

// finish ends a sequence that no more keys come for. It runs the first
// binding on the keys pressed that works now, and returns its command.
func (r *Root) finish(pressed []tea.KeyPressMsg) tea.Cmd {
	for _, h := range r.ending(pressed) {
		if cmd, used := h.Run(); used {
			return cmd
		}
	}
	return nil
}

// wait keeps the keys pressed as a sequence that more keys may finish. The
// keys count as used. It returns the command that ends the wait.
func (r *Root) wait(pressed []tea.KeyPressMsg) tea.Cmd {
	s := &r.keys
	s.pending = pressed
	s.seq++
	seq := s.seq
	timeout := r.after(s.timeout, func(time.Time) tea.Msg { return keyTimeoutMsg{root: r, seq: seq} })
	switch {
	case s.hintDelay < 0 || s.hinting:
		return timeout
	case s.hintDelay == 0:
		s.hinting = true
		return timeout
	}
	return tea.Batch(timeout, r.after(s.hintDelay, func(time.Time) tea.Msg { return keyHintMsg{root: r, seq: seq} }))
}

func (r *Root) clearPending() {
	r.keys.pending, r.keys.hinting = nil, false
}

// keyHint shows the hints of the waiting sequence when msg is the end of
// their delay.
func (r *Root) keyHint(msg tea.Msg) {
	if h, ok := msg.(keyHintMsg); ok && h.root == r && h.seq == r.keys.seq && len(r.keys.pending) > 0 && r.keys.hintDelay >= 0 {
		r.keys.hinting = true
	}
}

// keyTimeout ends the wait for the next key of a sequence when msg is the
// end of that wait. It runs the binding on the keys pressed so far, if one
// works now.
func (r *Root) keyTimeout(msg tea.Msg) tea.Cmd {
	t, ok := msg.(keyTimeoutMsg)
	if !ok || t.root != r || t.seq != r.keys.seq || len(r.keys.pending) == 0 || r.r.frame == nil {
		return nil
	}
	if r.keys.hintDelay >= 0 && len(r.ending(r.keys.pending)) == 0 {
		return nil // its hints show, or will, so it keeps waiting for the next key
	}
	pending := r.keys.pending
	r.clearPending()
	return r.finish(pending)
}

// resolve returns b with the keymap applied.
func (r *Root) resolve(b key.Binding) key.Binding {
	if r.keys.lookup != nil {
		return r.keys.lookup.Resolve(b)
	}
	return b
}

// FocusKeys returns the keys that move the focus and press the focused node,
// after applying the keymap (see [WithFocusKeys] and [WithKeymap]). Use it
// to show them in a hint, or in a widget that does something of its own when
// the focus leaves it.
func (r *Root) FocusKeys() FocusKeyMap {
	fk := r.keys.focus
	return FocusKeyMap{Next: r.resolve(fk.Next), Prev: r.resolve(fk.Prev), Press: r.resolve(fk.Press)}
}

// FocusPath returns the IDs of the nodes that keys go to while the node with
// ID id has focus, innermost first. These are the node and the nodes around
// it that have IDs, up to the modal layer it is in, or the root. The result
// is nil when the node is not in the frame. Use it to route keys along the
// same path in Update, instead of with [Root.Key].
func (f *Frame) FocusPath(id ID) []ID {
	var out []ID
	for i := f.index(id); i >= 0; i = f.entries[i].parent {
		e := &f.entries[i]
		if !e.id.IsZero() {
			out = append(out, e.id)
		}
		if e.modal {
			break
		}
	}
	return out
}

// within reports whether entry i is entry anc or inside it.
func (f *Frame) within(i, anc int) bool {
	for ; i >= 0; i = f.entries[i].parent {
		if i == anc {
			return true
		}
	}
	return false
}

// checkKeys panics when a node of a frame binds one key more than once (see
// [key.HandlerConflicts]), because one of the two bindings would never run.
// Like [checkIDs], it is only called in test binaries.
func checkKeys(entries []entry, keys [][]key.Handler) {
	for i, hs := range keys {
		if len(hs) < 2 {
			continue
		}
		for _, c := range key.HandlerConflicts(hs...) {
			ids := make([]string, len(c.Bindings))
			for j, b := range c.Bindings {
				ids[j] = b.ID
			}
			panic("bloom: the node " + debugID(entries[i].id) + " binds " + strconv.Quote(c.Key) + " with more than one of its bindings: " +
				strings.Join(ids, ", ") + "; give one a When, or bind it on another node")
		}
	}
}

// keyedOf returns the entries that have key handlers. keys is indexed
// by entry.
func keyedOf(keys [][]key.Handler) []int {
	var out []int
	for i, k := range keys {
		if len(k) > 0 {
			out = append(out, i)
		}
	}
	return out
}
