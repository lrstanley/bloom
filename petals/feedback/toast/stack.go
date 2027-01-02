// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toast

import (
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// DismissedMsg is sent when a toast starts to go, with the reason.
type DismissedMsg struct {
	// ID is the toast's [Toast.ID], or "" for one shown without one.
	ID     string
	Reason Reason
}

// Reason is why a toast went.
type Reason uint8

// Reasons a toast goes.
const (
	// Expired means that the toast's time ran out.
	Expired Reason = iota
	// Dismissed means that the user dismissed the toast, with a key
	// or a click on its ×, or that the app did, with [Stack.Dismiss]
	// or [Stack.Clear].
	Dismissed
	// Acted means that one of the toast's actions ran.
	Acted
	// Replaced means that a newer toast pushed the toast out, past
	// [Stack.Max]. With [Stack.Queue], none is.
	Replaced
)

var reasonNames = [...]string{"expired", "dismissed", "acted", "replaced"}

// String returns the reason's name, such as "expired".
func (r Reason) String() string {
	if int(r) < len(reasonNames) {
		return reasonNames[r]
	}
	return "reason(" + strconv.Itoa(int(r)) + ")"
}

// The stack's own messages, which [Stack.Update] handles.
type (
	// tickMsg means that a toast's time ran out, or that a countdown has to
	// be drawn again.
	tickMsg struct {
		s   *Stack
		gen int
	}
	// settledMsg means that the work of [Stack.Promise] is done and
	// returned t.
	settledMsg struct {
		s *Stack
		t Toast
	}
)

// frameEvery is how often a countdown is drawn while it moves. With motion
// off, it's drawn every stillEvery instead.
const (
	frameEvery = time.Second / 15
	stillEvery = time.Second / 2
)

// Stack holds the toasts on screen. It shows results and events briefly in a
// corner without taking the focus, with the newest nearest the edge. Make
// one with [New], put it over the app's layout with [Stack.Attach], and show
// toasts with [Stack.Show] and [Stack.Promise].
//
// Pass it every message, because its toasts come and go, count down, and
// spin on their own messages.
//
// It takes the focus only when the user presses [KeyMap] Focus, or when the
// app calls [Stack.Enter], to act on the toasts. For that it needs the
// model's focus, from [Stack.Focus].
type Stack struct {
	id      bloom.ID
	root    *bloom.Root
	styles  styled.Styles[Styles]
	variant Variant
	keys    key.Keys[KeyMap]
	focus   *bloom.Focus

	x, y      bloom.Align
	margin    int
	max       int
	queue     bool
	durations Durations
	now       func() time.Time

	items   []*item // on screen, in the order they came in
	waiting []*item // for room on screen, oldest first
	seq     int

	drawn  *Styles       // the styles last drawn or shown with, which ticks read
	ctx    bloom.Context // of the last layout, to measure with
	method ansi.Method   // how the terminal measures text, as of then

	entered bool // the focus is in the stack, after [Stack.Enter]
	hovered bool // the pointer is over the stack
	blurred bool // the terminal isn't focused
	gen     int  // the number of the last tick asked for
}

// item is a toast on screen, including one on its way in or out, or one that
// waits. A toast that waits has only its seq, t and count.
type item struct {
	seq      int
	t        Toast
	count    int
	presence anim.Presence

	// total is how long the toast shows, or zero if it has no countdown.
	// left is how much time was left at since. since is when the time last
	// started running, or zero while it's paused.
	total, left time.Duration
	since       time.Time

	bar     *feedback.Progress
	spin    *feedback.Spinner
	buttons []*control.Button
	hovered bool
}

// New returns an empty stack in the bottom right corner, one cell from the
// screen's edges, showing at most 3 toasts. It uses the [DefaultStyles] of
// root's theme and the [DefaultKeyMap].
func New(root *bloom.Root) *Stack {
	s := &Stack{
		id:        bloom.NewID("toast"),
		root:      root,
		keys:      key.NewKeys(DefaultKeyMap()),
		x:         bloom.End,
		y:         bloom.End,
		margin:    1,
		max:       3,
		durations: DefaultDurations(),
		now:       time.Now,
	}
	s.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc.Theme(), s.variant) })
	return s
}

// ID returns the stack's ID, which is also the ID of its layer.
func (s *Stack) ID() bloom.ID { return s.id }

// SetID sets the stack's ID, in place of the one [New] made.
func (s *Stack) SetID(id bloom.ID) *Stack { s.id = id; return s }

// Variant sets how each toast is drawn: as a [Card], a [Bar] or a [Pill].
// The default is [Card].
func (s *Stack) Variant(v Variant) *Stack { s.variant = v; s.styles.Reset(); return s }

// Styles sets how the toasts look, whatever the theme. It replaces the
// styles of the stack's [Stack.Variant].
func (s *Stack) Styles(st Styles) *Stack { s.styles.Set(st); return s }

// StylesFunc sets fn to return the toasts' styles, in place of those of the
// stack's [Stack.Variant]. It's called each time the toasts are drawn, with
// the scope of the theme they're drawn with. If the styles are slow to make,
// have fn keep them until what they're made from changes.
func (s *Stack) StylesFunc(fn func(sc style.Scope) Styles) *Stack {
	s.styles.Func(fn)
	return s
}

func (s *Stack) st() Styles { return s.styles.On(s.root.Theme().Scope) }

// KeyMap sets the stack's keys.
func (s *Stack) KeyMap(km KeyMap) *Stack { s.keys.Set(km); return s }

// Rebind makes the stack take its keys from lk, such as the user's keymap.
// They're looked up by the IDs of the bindings in its [KeyMap].
func (s *Stack) Rebind(lk key.Lookup) *Stack { s.keys.Use(lk); return s }

func (s *Stack) km() *KeyMap { return s.keys.Get() }

// Focus gives the stack the model's focus, so that [KeyMap] Focus can move
// it to the toasts and back. Without it, the toasts never take the focus,
// but the keys of their actions and clicks still work.
func (s *Stack) Focus(f *bloom.Focus) *Stack { s.focus = f; return s }

// Position sets the corner or edge where the toasts stack. The default is
// the bottom right corner, which is [bloom.End] for both x and y.
//
// The newest toast is nearest the edge: at the bottom of the stack, or at
// the top if y is [bloom.Start]. Toasts slide in from the left or right side
// they sit on. If x is centered, they slide in from the top or bottom.
func (s *Stack) Position(x, y bloom.Align) *Stack { s.x, s.y = x, y; return s }

// Margin sets how many cells the toasts keep from the screen's edges. The
// default is 1.
func (s *Stack) Margin(cells int) *Stack { s.margin = max(cells, 0); return s }

// Max sets the most toasts shown at once. The default is 3. Zero or less
// sets no limit.
//
// When a new toast goes past it, the oldest one without actions goes, or the
// oldest if they all have some. The toast under the pointer or with the
// focus stays, unless there's no other to push out. To push out none, and
// have new toasts wait, use [Stack.Queue].
func (s *Stack) Max(n int) *Stack { s.max = n; return s }

// Queue sets whether new toasts wait while [Stack.Max] are shown, rather than
// push one out. They come in as others go, oldest first, and their time
// starts then. A count such as "+4 more" shows how many wait. It's off by
// default.
//
// A toast that shows until it's dismissed, or a [Loading] one, keeps its
// place until it goes, however many wait. If the queue is turned off, those
// that wait come in on the next message.
func (s *Stack) Queue(on bool) *Stack { s.queue = on; return s }

// Durations sets how long toasts show, by their tone and whether
// they have actions. It applies to toasts that don't set their own
// with [Toast.Duration].
func (s *Stack) Durations(d Durations) *Stack { s.durations = d; return s }

// Len returns how many toasts are shown. It doesn't count those on their
// way out, or those that wait: see [Stack.Waiting].
func (s *Stack) Len() int {
	n := 0
	for _, it := range s.items {
		if it.presence.Shown() {
			n++
		}
	}
	return n
}

// Waiting returns how many toasts wait to be shown, with [Stack.Queue].
func (s *Stack) Waiting() int { return len(s.waiting) }

// Show shows t, in one of these ways:
//
//   - If a toast with the same [Toast.ID] is shown or waiting, t takes its
//     place, and is counted up if it says the same.
//   - If t has no ID, and a toast without one that says the same is shown or
//     waiting, that toast is counted up, as in "Connection lost ×3".
//   - Otherwise t is added as the newest toast. If [Stack.Max] are shown
//     already, one of them goes, or t waits if the stack has a [Stack.Queue].
//
// The time of a toast that's shown starts over. That of one that waits
// starts once it's shown. Return the command, which brings the toast in.
func (s *Stack) Show(t Toast) tea.Cmd {
	st := s.st()
	s.drawn = &st // the current styles, for ticks that come before the toast is drawn
	if it := find(s.shown(), &t); it != nil {
		it.say(t)
		return tea.Batch(s.set(it, &st), s.schedule())
	}
	if it := find(s.waiting, &t); it != nil {
		it.say(t)
		return nil
	}
	var it *item
	if t.id != "" && len(s.waiting) == 0 && s.room() {
		if it = find(s.items, &t); it != nil {
			// It's on its way out, so bring it back as the newest.
			s.items = slices.DeleteFunc(s.items, func(o *item) bool { return o == it })
		}
	}
	if it == nil {
		s.seq++
		it = &item{seq: s.seq}
	}
	it.t, it.count = t, 1
	s.waiting = append(s.waiting, it)
	return s.admit(&st)
}

// say makes the toast it say what t does. If it said the same already, it's
// counted up.
func (it *item) say(t Toast) {
	if it.t.same(&t) {
		it.count++
	} else {
		it.count = 1
	}
	it.t = t
}

// room reports whether another toast can come in. Without a queue, it always
// can, because one is pushed out to make room.
func (s *Stack) room() bool { return !s.queue || s.max <= 0 || s.Len() < s.max }

// admit brings in the toasts that wait, oldest first, while there's room for
// them, and pushes out those past the most that can be shown. The time of a
// toast starts here, not when it was sent.
func (s *Stack) admit(st *Styles) tea.Cmd {
	var cmds []tea.Cmd
	for len(s.waiting) > 0 && s.room() {
		it := s.waiting[0]
		s.waiting = slices.Delete(s.waiting, 0, 1)
		s.items = append(s.items, it)
		cmds = append(cmds, s.set(it, st), it.enter(st.Enter))
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(append(cmds, s.trim(), s.schedule())...)
}

// trim pushes out toasts past the most that can be shown. The oldest without
// actions go first, and then the oldest with some. The toast under the pointer
// or with the focus goes only if there's no other, and the newest never does.
func (s *Stack) trim() tea.Cmd {
	items := s.shown()
	over := len(items) - s.max
	if s.max <= 0 || over <= 0 {
		return nil
	}
	need := func(it *item) int {
		switch {
		case it.hovered || s.hasFocus(it):
			return 2
		case len(it.t.actions) > 0:
			return 1
		}
		return 0
	}
	slices.SortStableFunc(items[:len(items)-1], func(a, b *item) int { return need(a) - need(b) })
	cmds := make([]tea.Cmd, 0, over)
	for _, it := range items[:over] {
		cmds = append(cmds, s.hide(it, Replaced))
	}
	return tea.Batch(cmds...)
}

// find returns the newest toast in items that t replaces or counts up, or
// nil. If t has an ID, that's one with the same ID. Otherwise it's one
// without an ID that says the same.
func find(items []*item, t *Toast) *item {
	for _, it := range slices.Backward(items) {
		if it.t.id == t.id && (t.id != "" || it.t.same(t)) {
			return it
		}
	}
	return nil
}

// set starts the time of the toast it over, and makes the spinner, countdown
// bar and buttons that it needs for what it says now.
func (s *Stack) set(it *item, st *Styles) tea.Cmd {
	t := &it.t
	var cmd tea.Cmd
	switch {
	case t.loading && it.spin == nil:
		it.spin = feedback.NewSpinner("").Styles(st.Spinner)
		cmd = it.spin.Start()
	case !t.loading && it.spin != nil:
		it.spin.Finish(feedback.Running)
		it.spin = nil
	}
	it.total, it.left, it.since = 0, 0, time.Time{}
	if d := s.durations.of(t); !t.loading && d > 0 {
		it.total, it.left = d, d
		if !s.paused() {
			it.since = s.now()
		}
	}
	if it.total > 0 && it.bar == nil {
		it.bar = feedback.NewProgress().Readouts(0)
	}
	it.buttons = it.buttons[:0]
	for _, a := range t.actions {
		b := control.NewButton(a.Label).SetID(s.id.Sub(strconv.Itoa(it.seq) + "/action/" + strconv.Itoa(len(it.buttons)))).
			OnPress(func() tea.Cmd { return s.act(it, a) })
		if a.Key.Enabled() {
			b = b.ShowKey(a.Key)
		}
		it.buttons = append(it.buttons, b)
	}
	return cmd
}

// Promise shows loading, a [Loading] toast, while work runs. The toast that
// work returns then takes its place, such as a [Success] or an [Error] one,
// and its time starts then. work runs on its own goroutine, as a command
// does. Return the command, which brings the toast in and runs work.
//
//	return m.toasts.Promise(toast.Loading("Publishing release"), func() toast.Toast {
//		if err := publish(); err != nil {
//			return toast.Error("Couldn't publish").Detail(err.Error())
//		}
//		return toast.Success("Published v2.14.0")
//	})
func (s *Stack) Promise(loading Toast, work func() Toast) tea.Cmd {
	if loading.id == "" {
		s.seq++
		loading.id = string(s.id.Sub("promise/" + strconv.Itoa(s.seq)))
	}
	id := loading.id
	return tea.Batch(s.Show(loading), func() tea.Msg {
		return settledMsg{s: s, t: work().ID(id)}
	})
}

// Dismiss dismisses the toast with the given ID, if it's shown or waiting.
// Return the command, which takes the toast away.
func (s *Stack) Dismiss(id string) tea.Cmd {
	for _, it := range s.items {
		if it.t.id == id && it.presence.Shown() {
			return s.hide(it, Dismissed)
		}
	}
	for i, it := range s.waiting {
		if it.t.id == id {
			s.waiting = slices.Delete(s.waiting, i, i+1)
			return dismissed(it, Dismissed)
		}
	}
	return nil
}

// Clear dismisses every toast, those that wait too. Return the command,
// which takes the toasts away.
func (s *Stack) Clear() tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(s.items)+len(s.waiting))
	// Those that wait go first, so they don't come in as the others go.
	for _, it := range s.waiting {
		cmds = append(cmds, dismissed(it, Dismissed))
	}
	s.waiting = nil
	for _, it := range s.items {
		if it.presence.Shown() {
			cmds = append(cmds, s.hide(it, Dismissed))
		}
	}
	return tea.Batch(cmds...)
}

// dismissed returns a command that sends the [DismissedMsg] of the toast it.
func dismissed(it *item, r Reason) tea.Cmd {
	msg := DismissedMsg{ID: it.t.id, Reason: r}
	return func() tea.Msg { return msg }
}

// hide starts the toast it on its way out, and sends a [DismissedMsg] with
// reason r. The next toast that waits comes in. If the toast has the focus,
// the focus moves off it.
func (s *Stack) hide(it *item, r Reason) tea.Cmd {
	if !it.presence.Shown() {
		return nil
	}
	if it.spin != nil {
		it.spin.Finish(feedback.Running)
	}
	it.left, it.since = it.remaining(s.now()), time.Time{}
	st := s.st()
	// The next toast comes in before the focus moves, so the focus stays in
	// the stack if that's the only one left.
	cmds := []tea.Cmd{it.leave(st.Leave), dismissed(it, r), s.admit(&st)}
	if s.hasFocus(it) {
		cmds = append(cmds, s.refocus(it))
	}
	return tea.Batch(cmds...)
}

// enter brings the toast in with transition tr, or at once if tr isn't
// enabled. A toast that's still on its way out turns back from where it is.
// The returned command moves the toast.
func (it *item) enter(tr style.Transition) tea.Cmd {
	if tr.Enabled() && it.presence.Visible() {
		return it.presence.Show()
	}
	it.presence = anim.NewPresence(tr.Options()...)
	if !tr.Enabled() {
		now := time.Now()
		it.presence.ShowAt(now.Add(-time.Second))
		it.presence.Advance(now)
		return nil
	}
	return it.presence.Show()
}

// leave takes the toast away with transition tr, or at once if tr isn't
// enabled. The returned command moves the toast.
//
// A toast that's fully in gets a new presence made from tr, because the one
// it came in with uses the transition for entering. A toast still coming in
// keeps its presence, and turns back from where it is.
func (it *item) leave(tr style.Transition) tea.Cmd {
	if tr.Enabled() && it.presence.Animating() {
		return it.presence.Hide()
	}
	now := time.Now()
	it.presence = anim.NewPresence(tr.Options()...)
	it.presence.ShowAt(now.Add(-time.Hour))
	it.presence.Advance(now)
	if !tr.Enabled() {
		it.presence.HideAt(now.Add(-time.Second))
		it.presence.Advance(now)
		return nil
	}
	return it.presence.Hide()
}

// act dismisses the toast it and runs a, one of its actions. It does nothing
// if the toast is already on its way out.
func (s *Stack) act(it *item, a Action) tea.Cmd {
	if !it.presence.Shown() {
		return nil
	}
	cmd := s.hide(it, Acted)
	if a.Run != nil {
		cmd = tea.Batch(cmd, a.Run())
	}
	return cmd
}

// paused reports whether the toasts' time is paused. It is while the
// pointer is over them, while the focus is in them, or while the terminal
// isn't focused.
func (s *Stack) paused() bool { return s.hovered || s.entered || s.blurred }

// remaining returns how much of its time the toast has left at now.
func (it *item) remaining(now time.Time) time.Duration {
	if it.since.IsZero() {
		return it.left
	}
	return it.left - now.Sub(it.since)
}

// pause stops the toasts' time or starts it again, to match what paused
// reports. Call it when that changes. The returned command continues
// the countdowns.
func (s *Stack) pause() tea.Cmd {
	now := s.now()
	run := !s.paused()
	for _, it := range s.items {
		if it.total <= 0 || !it.presence.Shown() {
			continue
		}
		switch {
		case run && it.since.IsZero():
			it.since = now
		case !run && !it.since.IsZero():
			it.left, it.since = it.remaining(now), time.Time{}
		}
	}
	return s.schedule()
}

// schedule returns a command for the next tick, or nil if no toast is
// counting down. The tick comes when a toast's time runs out or a countdown
// has to be drawn again, whichever is first. It replaces the last tick asked
// for, which is ignored when it comes.
func (s *Stack) schedule() tea.Cmd {
	s.gen++
	if s.paused() {
		return nil
	}
	now := s.now()
	next := time.Duration(-1)
	every := frameEvery
	if anim.Motion() == anim.Off {
		every = stillEvery
	}
	// Use the styles last drawn with, so that a StylesFunc doesn't run on
	// every tick.
	st := s.drawn
	if st == nil {
		fresh := s.st()
		st = &fresh
	}
	for _, it := range s.items {
		if it.since.IsZero() || !it.presence.Shown() {
			continue
		}
		d := max(it.remaining(now), 0)
		if st.Countdown {
			d = min(d, every)
		}
		if next < 0 || d < next {
			next = d
		}
	}
	if next < 0 {
		return nil
	}
	msg := tickMsg{s: s, gen: s.gen}
	return tea.Tick(next, func(time.Time) tea.Msg { return msg })
}

// expire hides the toasts whose time is up.
func (s *Stack) expire() tea.Cmd {
	now := s.now()
	var cmds []tea.Cmd
	for _, it := range s.items {
		if !it.since.IsZero() && it.presence.Shown() && it.remaining(now) <= 0 {
			cmds = append(cmds, s.hide(it, Expired))
		}
	}
	return tea.Batch(cmds...)
}

// Update handles the stack's own messages, and reports whether it used msg.
// Those messages move its toasts in and out, run their time and spinners,
// and deliver the result of a [Stack.Promise]. Pass it every message. It
// also reads the terminal's focus from the program's messages, because the
// toasts' time is paused while the terminal isn't focused.
//
// Keys don't go through Update. They reach the stack through its layout,
// with [bloom.Root.Update]: see [Stack.Attach].
func (s *Stack) Update(msg tea.Msg) (tea.Cmd, bool) {
	var cmds []tea.Cmd
	used := false
	switch msg := msg.(type) {
	case tickMsg:
		if msg.s != s {
			break
		}
		used = true
		if msg.gen == s.gen {
			cmds = append(cmds, s.expire(), s.schedule())
		}
	case settledMsg:
		if msg.s != s {
			break
		}
		used = true
		cmds = append(cmds, s.Show(msg.t))
	case tea.BlurMsg:
		s.blurred = true
		cmds = append(cmds, s.pause())
	case tea.FocusMsg:
		s.blurred = false
		cmds = append(cmds, s.pause())
	}
	for _, it := range s.items {
		if cmd := it.presence.Update(msg); cmd != nil {
			cmds, used = append(cmds, cmd), true
		}
		if it.spin != nil {
			if cmd, ok := it.spin.Update(msg); ok {
				cmds, used = append(cmds, cmd), true
			}
		}
	}
	// Remove the toasts that have finished leaving.
	s.items = slices.DeleteFunc(s.items, func(it *item) bool {
		if it.presence.Visible() {
			return false
		}
		if it.spin != nil {
			it.spin.Finish(feedback.Running)
		}
		return true
	})
	// There may be room for more since [Stack.Max] or [Stack.Queue] was set.
	cmds = append(cmds, s.admit(s.drawn), s.checkFocus())
	return tea.Batch(cmds...), used
}

// cardID returns the ID of the node of the toast it.
func (s *Stack) cardID(it *item) bloom.ID { return s.id.Sub(it.seq) }

// hasFocus reports whether the toast it has the focus.
func (s *Stack) hasFocus(it *item) bool {
	return s.entered && s.focus != nil && s.focus.Is(s.cardID(it))
}

// scope returns the ID of the stack's focus scope.
func (s *Stack) scope() bloom.ID { return s.id.Sub("scope") }

// shown returns the toasts that are shown, oldest first. It leaves out those
// on their way out.
func (s *Stack) shown() []*item {
	out := make([]*item, 0, len(s.items))
	for _, it := range s.items {
		if it.presence.Shown() {
			out = append(out, it)
		}
	}
	return out
}

// Focused reports whether the focus is on a toast in the stack.
func (s *Stack) Focused() bool { return s.entered }

// Enter moves the focus to the newest toast, as [KeyMap] Focus does. It does
// nothing if no toast is shown, or if the stack doesn't have the model's
// focus (see [Stack.Focus]).
func (s *Stack) Enter() tea.Cmd {
	items := s.shown()
	if s.entered || s.focus == nil || len(items) == 0 {
		return nil
	}
	s.focus.Push(s.scope())
	s.focus.Set(s.cardID(items[len(items)-1]))
	s.entered = true
	return s.pause()
}

// Leave moves the focus back to where it was before [Stack.Enter].
func (s *Stack) Leave() tea.Cmd {
	if !s.entered {
		return nil
	}
	s.entered = false
	if s.focus != nil && s.focus.Scope() == s.scope() {
		s.focus.Pop()
	}
	return s.pause()
}

// toggle enters the stack, or leaves it.
func (s *Stack) toggle() tea.Cmd {
	if s.entered {
		return s.Leave()
	}
	return s.Enter()
}

// focused returns the toast with the focus and its index among those shown,
// or nil and -1 if there is none.
func (s *Stack) focused() (it *item, at int) {
	if !s.entered || s.focus == nil {
		return nil, -1
	}
	for i, it := range s.shown() {
		if s.focus.Is(s.cardID(it)) {
			return it, i
		}
	}
	return nil, -1
}

// refocus moves the focus off the toast it, which is on its way out. The focus goes
// to the next older toast, or to the oldest one left if none is older. If no
// toast is left, the focus leaves the stack.
func (s *Stack) refocus(it *item) tea.Cmd {
	items := s.shown()
	if len(items) == 0 {
		return s.Leave()
	}
	at := 0
	for i, o := range items {
		if o.seq < it.seq {
			at = i
		}
	}
	s.focus.Set(s.cardID(items[at]))
	return nil
}

// checkFocus updates the stack if the focus left it some other way, for
// example because the app popped its scope. If the focus is still in the
// stack but on no toast, checkFocus moves it to the newest one.
func (s *Stack) checkFocus() tea.Cmd {
	if !s.entered || s.focus == nil {
		return nil
	}
	if s.focus.Scope() != s.scope() {
		s.entered = false
		return s.pause()
	}
	if it, _ := s.focused(); it == nil {
		if items := s.shown(); len(items) > 0 {
			s.focus.Set(s.cardID(items[len(items)-1]))
			return nil
		}
		return s.Leave()
	}
	return nil
}

// move moves the focus down the screen by d toasts, or up if d is negative,
// and stops at the ends. The newest toast is at the bottom, or at the top if
// the stack is at the top of the screen.
func (s *Stack) move(d int) tea.Cmd {
	_, at := s.focused()
	items := s.shown()
	if at < 0 || len(items) == 0 {
		return nil
	}
	if s.y == bloom.Start {
		d = -d // the newest is at the top, so down is toward the oldest
	}
	s.focus.Set(s.cardID(items[min(max(at+d, 0), len(items)-1)]))
	return nil
}

// dismissFocused dismisses the toast with the focus, if there is one.
func (s *Stack) dismissFocused() tea.Cmd {
	if it, _ := s.focused(); it != nil {
		return s.hide(it, Dismissed)
	}
	return nil
}

// actFocused runs the first action of the toast with the focus, or dismisses
// the toast if it has none.
func (s *Stack) actFocused() tea.Cmd {
	it, _ := s.focused()
	switch {
	case it == nil:
		return nil
	case len(it.t.actions) == 0:
		return s.hide(it, Dismissed)
	}
	return s.act(it, it.t.actions[0])
}

// setHover records whether the pointer is over the stack, which pauses its
// toasts' time.
func (s *Stack) setHover(over bool) tea.Cmd {
	if s.hovered == over {
		return nil
	}
	s.hovered = over
	return s.pause()
}
