// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour

import (
	"image"
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/scope"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/internal/tall"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
)

// wait is how long a step's target can take to show, for example once
// [Step.Before] has switched to its tab. After that, the callout goes in the
// middle of the screen.
const wait = 100 * time.Millisecond

// Step is one stop of a [Tour].
type Step struct {
	// Target is the ID of the node that the step is about, which can be
	// anywhere in the page. A step without one, or whose target isn't on
	// screen, has its callout in the middle of the screen.
	Target bloom.ID
	// Title is a few words, and Text explains. Both can have styles of their
	// own, such as a key in bold.
	Title, Text string
	// Items go below the text, each with a bullet. Use them for the highlights
	// of a release.
	Items []string
	// Body goes below the items, for what the fields above can't show.
	Body bloom.Child
	// Side is the side of the target that the callout goes on, such as
	// [bloom.Right]. It goes on another if there's no room. The zero value is
	// below, or wherever there's room.
	Side bloom.Direction

	// Before runs when the tour comes to the step, from either direction. Use
	// it to bring the target on screen, for example by switching to its tab.
	// It can be nil.
	Before func() tea.Cmd
	// When reports whether the step is part of the tour now. A step that isn't
	// is left out, and isn't counted. Nil always is.
	When func() bool
}

// EndMsg reports that a [Tour] ended.
type EndMsg struct {
	// ID is the ID of the tour, from [Tour.ID].
	ID bloom.ID
	// Step is the index of the step it ended at.
	Step int
	// Finished is whether the user got through all of it, rather than skipped
	// the rest.
	Finished bool
}

// SeenMsg reports that the user has seen a step of a tour from [NewBeacons].
// [Tour.Seen] has all of them.
type SeenMsg struct {
	// ID is the ID of the tour, from [Tour.ID].
	ID bloom.ID
	// Step is the index of the step.
	Step int
}

// Tour leads the user through a page. It dims all but the part that a step is
// about, puts a ring around that, and explains it in a callout beside it. Make
// one with [New], and put it over the app's layout with [Tour.Attach]:
//
//	m.tour = tour.New(
//		tour.Step{Target: m.folders.ID(), Title: "Folders live here", Text: "Press g then a letter to jump."},
//		tour.Step{Target: m.search.ID(), Title: "Find anything", Text: "Search looks in every folder."},
//	).Focus(&m.focus)
//	...
//	return m.tour.Attach(page) // m.tour.Start() shows it
//
// While a callout is open the tour is modal: only its own keys and buttons
// work. Esc skips the rest.
//
// [NewWhatsNew] makes one that shows what a release brought, and [NewBeacons]
// one that marks each target with a dot, for the user to open in any order.
type Tour struct {
	id      bloom.ID
	steps   []Step
	title   string
	tone    style.Tone
	width   int
	beacons bool

	next, back, skip *control.Button
	dots             *nav.Paginator
	dot              *feedback.Dot // drawn at each beacon

	focus *bloom.Focus
	onEnd func(EndMsg) tea.Cmd

	on     bool
	at     int          // the step whose callout is open, or -1
	seen   map[int]bool // the steps seen, with beacons
	scroll tall.Body

	moved   time.Time       // when the tour came to the step
	stepped bool            // whether that was from another, rather than on opening
	from    image.Rectangle // what was lit then
	lit     image.Rectangle // what the last layout lit

	styles styled.Styles[Styles]
	keys   key.Keys[KeyMap]
}

// New returns a tour of steps that hasn't started, in the [style.Primary] tone,
// with the [DefaultKeyMap] and the [StylesFor] its tone.
func New(steps ...Step) *Tour {
	t := &Tour{
		id:    bloom.NewID("overlay.tour"),
		steps: steps,
		width: 46,
		next:  control.NewButton(""),
		back:  control.NewButton("").Variant(style.Ghost),
		skip:  control.NewButton("").Variant(style.Ghost),
		dots:  nav.NewPaginator(0).Look(nav.PaginatorDots).Jumps(false).KeyMap(nav.PaginatorKeyMap{}),
		dot:   feedback.NewDot(""),
		at:    -1,
		seen:  map[int]bool{},
		keys:  key.NewKeys(DefaultKeyMap()),
	}
	t.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, t.tone) })
	t.dot.StylesFunc(func(style.Scope) feedback.DotStyles { return t.styles.Get().Beacon })
	t.next.OnPress(t.Next)
	t.back.OnPress(t.Back)
	t.skip.OnPress(t.Skip)
	t.dots.OnChange(func(msg nav.PageMsg) tea.Cmd {
		if in := t.included(); msg.Index < len(in) {
			return t.Go(in[msg.Index])
		}
		return nil
	})
	return t.Tone(style.Primary).sync()
}

// NewWhatsNew returns a tour that shows what a release brought, such as "What's
// new in 0.9", in the [style.Secondary] tone. Give its steps [Step.Items], and
// a [Step.Target] where there's something to point at.
func NewWhatsNew(title string, steps ...Step) *Tour {
	return New(steps...).Title("✦ " + title).Tone(style.Secondary)
}

// NewBeacons returns a tour that marks the target of each step with a dot. The
// user opens the callouts in any order, with a click, or with tab and enter.
// Once a step has been seen, its dot goes, and the tour ends with the last.
//
// Unlike other tours, the page works as usual around the dots. Each step needs
// a [Step.Target]. Keep [Tour.Seen] for the next run of the program, and give
// it back with [Tour.SetSeen].
func NewBeacons(steps ...Step) *Tour {
	t := New(steps...)
	t.beacons = true
	return t.sync()
}

// sync passes the tour's options on to its buttons.
func (t *Tour) sync() *Tour {
	km := t.keys.Get()
	t.next.SetID(t.id.Sub("next")).ShowKey(km.Next).FocusFrom(t.focus)
	t.back.SetID(t.id.Sub("back")).ShowKey(km.Back).FocusFrom(t.focus)
	t.skip.SetID(t.id.Sub("skip")).ShowKey(km.Skip).FocusFrom(t.focus)
	t.dots.SetID(t.id.Sub("dots"))
	return t
}

// km returns the tour's bindings in effect. If they changed, it first updates
// the keys that the buttons show.
func (t *Tour) km() *KeyMap {
	if t.keys.Sync() {
		t.sync()
	}
	return t.keys.Get()
}

// ID returns the tour's ID. The callout has this ID, and so does each message
// the tour sends.
func (t *Tour) ID() bloom.ID { return t.id }

// SetID replaces the ID that [New] made. The IDs of the tour's parts are made
// from it. Set it before the tour starts.
func (t *Tour) SetID(id bloom.ID) *Tour { t.id = id; return t.sync() }

// Title sets the title of the whole tour, which is on the callout's top edge.
// The number of the step then goes between the buttons, in place of the dots.
func (t *Tour) Title(s string) *Tour { t.title = s; return t }

// Tone sets the tone of the callout, the ring and the beacons. It replaces the
// tour's styles.
func (t *Tour) Tone(tone style.Tone) *Tour {
	t.tone = tone
	t.styles.Reset()
	t.next.Tone(tone).Variant(style.Solid)
	t.dots.Tone(tone)
	return t
}

// Width sets how wide the callout is, including its border. It's the same for
// all steps, so that the buttons stay in place. The default is 46. The callout
// is narrower if the screen is.
func (t *Tour) Width(cells int) *Tour { t.width = cells; return t }

// Focus sets the model's focus. While a callout is open, it keeps the focus
// inside. When it closes, it gives the focus back to what had it before.
//
// Without Focus, the buttons can't be reached with tab, and neither can the
// dots of [NewBeacons]. The keys of the callout and clicks still work.
func (t *Tour) Focus(f *bloom.Focus) *Tour { t.focus = f; return t.sync() }

// OnEnd sets fn to run when the tour ends, in place of sending an [EndMsg]. Use
// it, for example, to remember not to show the tour again.
func (t *Tour) OnEnd(fn func(EndMsg) tea.Cmd) *Tour { t.onEnd = fn; return t }

// Styles sets how the tour looks, whatever the theme. It replaces the styles of
// its [Tour.Tone].
func (t *Tour) Styles(st Styles) *Tour { t.styles.Set(st); return t }

// StylesFunc sets fn to return the styles for the theme the tour is drawn with,
// in place of those of its [Tour.Tone]. fn runs each time the tour is drawn, so
// cache styles that are slow to make until what they're made from changes.
func (t *Tour) StylesFunc(fn func(sc style.Scope) Styles) *Tour { t.styles.Func(fn); return t }

// KeyMap sets the tour's bindings.
func (t *Tour) KeyMap(km KeyMap) *Tour { t.keys.Set(km); return t.sync() }

// Rebind makes the tour and its buttons take their keys from lk, such as an
// app's [key.Map], by the IDs of their bindings.
func (t *Tour) Rebind(lk key.Lookup) *Tour {
	t.keys.Use(lk)
	for _, b := range t.buttons() {
		b.Rebind(lk)
	}
	return t.sync()
}

func (t *Tour) buttons() [3]*control.Button { return [...]*control.Button{t.skip, t.back, t.next} }

// SetSteps replaces the steps. If the tour is at a step that's no longer there,
// it ends without a message.
func (t *Tour) SetSteps(steps ...Step) {
	t.steps = steps
	if t.at >= len(steps) {
		t.End()
	}
}

// IsOn reports whether the tour has started, and hasn't ended. A tour from
// [NewBeacons] can be on with no callout open.
func (t *Tour) IsOn() bool { return t.on }

// Index returns the index of the step whose callout is open, or -1 if none is.
func (t *Tour) Index() int { return t.at }

// Seen returns the indexes of the steps that the user has seen, in order, for a
// tour from [NewBeacons].
func (t *Tour) Seen() []int {
	var out []int
	for i := range t.steps {
		if t.seen[i] {
			out = append(out, i)
		}
	}
	return out
}

// SetSeen sets which steps the user has seen, by their indexes. Set it before
// [Tour.Start].
func (t *Tour) SetSeen(steps ...int) {
	clear(t.seen)
	for _, i := range steps {
		t.seen[i] = true
	}
}

// includes reports whether step i is part of the tour now.
func (t *Tour) includes(i int) bool {
	return i >= 0 && i < len(t.steps) && (t.steps[i].When == nil || t.steps[i].When())
}

// included returns the indexes of the steps that are part of the tour now.
func (t *Tour) included() []int {
	in := make([]int, 0, len(t.steps))
	for i := range t.steps {
		if t.includes(i) {
			in = append(in, i)
		}
	}
	return in
}

// beside returns the index of the closest step to that at i in direction by,
// or -1 if there's none.
func (t *Tour) beside(i, by int) int {
	for i += by; i >= 0 && i < len(t.steps); i += by {
		if t.includes(i) {
			return i
		}
	}
	return -1
}

// unseen returns the index of the first step after i that has a beacon, going
// around at the end, or -1 if there's none.
func (t *Tour) unseen(i int) int {
	for n := range t.steps {
		if j := (i + 1 + n) % len(t.steps); t.includes(j) && !t.seen[j] {
			return j
		}
	}
	return -1
}

// Start starts the tour at its first step, or shows the dots of one from
// [NewBeacons]. It does nothing if the tour is on, or if there's nothing to
// show.
func (t *Tour) Start() tea.Cmd {
	if t.on {
		return nil
	}
	if !t.beacons {
		return t.Go(t.beside(-1, 1))
	}
	t.on = t.unseen(-1) >= 0
	if !t.on {
		return nil
	}
	return t.dot.SetLive(true)
}

// Go opens the callout of the step at index i, and starts the tour if it isn't
// on. It does nothing if there's no such step, or if its [Step.When] leaves it
// out.
func (t *Tour) Go(i int) tea.Cmd {
	if !t.includes(i) || i == t.at {
		return nil
	}
	var cmds []tea.Cmd
	if t.beacons && !t.on {
		cmds = append(cmds, t.dot.SetLive(true))
	}
	t.stepped = t.at >= 0
	if !t.stepped {
		t.lit = image.Rectangle{}
		if t.focus != nil {
			t.focus.Push(t.id)
		}
	}
	t.on, t.at, t.scroll = true, i, tall.Body{}
	t.from, t.moved = t.lit, time.Now()
	if t.focus != nil && (!t.back.Focused() || !t.hasBack()) && (!t.skip.Focused() || !t.remaining()) {
		cmds = append(cmds, t.next.Focus())
	}
	if before := t.steps[i].Before; before != nil {
		cmds = append(cmds, before())
	}
	if tr := t.styles.Get().Move; tr.Move && !t.from.Empty() {
		cmds = append(cmds, redraw.Frames(0, tr.Duration))
	}
	return tea.Batch(append(cmds, redraw.After(wait))...)
}

// hasBack reports whether there's a step to go back to.
func (t *Tour) hasBack() bool { return !t.beacons && t.beside(t.at, -1) >= 0 }

// Next goes to the next step. After the last, the tour ends as finished. In a
// tour from [NewBeacons], it closes the callout, whose step has then been seen.
func (t *Tour) Next() tea.Cmd {
	if t.at < 0 {
		return nil // a second press, before the callout left the screen
	}
	if !t.beacons {
		if i := t.beside(t.at, 1); i >= 0 {
			return t.Go(i)
		}
		return t.end(true)
	}
	i := t.at
	t.seen[i] = true
	msg := SeenMsg{ID: t.id, Step: i}
	seen := func() tea.Msg { return msg }
	on := t.unseen(i)
	if on < 0 {
		return tea.Sequence(seen, t.end(true))
	}
	t.close()
	if t.focus != nil && t.focus.Is(t.beaconID(i)) { // which is gone
		t.focus.Set(t.beaconID(on))
	}
	return seen
}

// Back goes to the step before, if there is one.
func (t *Tour) Back() tea.Cmd {
	if t.at < 0 || !t.hasBack() {
		return nil
	}
	return t.Go(t.beside(t.at, -1))
}

// Skip ends the tour before it's finished, as esc does. In a tour from
// [NewBeacons], it closes the callout, and leaves its dot for later.
func (t *Tour) Skip() tea.Cmd {
	if t.at < 0 {
		return nil
	}
	if t.beacons {
		t.close()
		return nil
	}
	return t.end(false)
}

// End ends the tour without a message. With beacons, their dots go too. It does
// nothing if the tour isn't on.
func (t *Tour) End() {
	t.close()
	t.on = false
	t.dot.SetLive(false)
	for i := range t.steps {
		if t.beacons && t.focus != nil && t.focus.Is(t.beaconID(i)) {
			t.focus.Clear()
		}
	}
}

// close closes the callout, and gives the focus back.
func (t *Tour) close() {
	if t.at < 0 {
		return
	}
	t.at = -1
	scope.Leave(t.focus, t.id)
}

// end ends the tour because the user got to its end, or skipped the rest.
func (t *Tour) end(finished bool) tea.Cmd {
	msg := EndMsg{ID: t.id, Step: t.at, Finished: finished}
	t.End()
	if t.onEnd != nil {
		return t.onEnd(msg)
	}
	return func() tea.Msg { return msg }
}

// handlers returns the bindings of the callout, without those of its buttons.
func (t *Tour) handlers() []key.Handler {
	km := t.km()
	// The buttons show these keys, so short help doesn't repeat them.
	own := []key.Handler{
		key.Do(km.Next.WithSecondary(), t.Next),
		key.Do(km.Back.WithSecondary(), t.Back).When(t.hasBack),
		key.Do(km.Skip.WithSecondary(), t.Skip),
	}
	return append(own, t.scroll.Handlers(km.Up, km.Down, km.PageUp, km.PageDown)...)
}

// HandleKey handles key press k while a callout is open, and reports whether it
// used it. frame is the frame on screen. It's for a program that routes keys
// itself. With [bloom.Root.Update], the Root gives keys to the tour's nodes.
//
// A callout is modal, so while [Tour.Index] isn't -1, don't give keys that the
// tour doesn't use to what's under it. If a petal in the step's [Step.Body] has
// the focus, give it the key first.
func (t *Tour) HandleKey(k tea.KeyPressMsg, frame *bloom.Frame) (tea.Cmd, bool) {
	if t.at < 0 {
		return nil, false
	}
	for _, b := range t.buttons() {
		if cmd, used := b.HandleKey(k); used {
			return cmd, true
		}
	}
	if t.focus != nil { // tab, and nodes of the body that can be pressed
		if cmd, used := t.focus.HandleKey(k, frame); used {
			return cmd, true
		}
	}
	return key.Run(k, t.handlers()...)
}

// Update handles the timers of the buttons and the beacons, and keeps the light
// on its target as the page changes. It reports whether the tour used msg.
//
// Pass it every message, after [bloom.Root.Update]. frame is the frame on screen.
func (t *Tour) Update(msg tea.Msg, frame *bloom.Frame) (tea.Cmd, bool) {
	beat, used := t.dot.Update(msg)
	cmds := []tea.Cmd{beat}
	for _, b := range t.buttons() {
		cmd, ok := b.Update(msg)
		cmds, used = append(cmds, cmd), used || ok
	}
	if !t.on {
		return tea.Batch(cmds...), used
	}
	if t.at >= 0 {
		t.scroll.Follow(t.focus, frame, t.id.Sub("body"))
	}
	// The light and the dots go where their targets were in the last frame. If
	// this message moves a target, for example because the screen has a new size,
	// they need another frame to follow. While a callout is open, the Root draws
	// one, unless nothing moves.
	switch msg.(type) {
	case redraw.Msg, bloom.QuietMsg:
	default:
		if st := t.styles.Get(); t.at < 0 && !used || !st.Open.Enabled() && !st.Close.Enabled() || !anim.Animates() {
			cmds = append(cmds, func() tea.Msg { return redraw.Msg{} })
		}
	}
	return tea.Batch(cmds...), used
}

// remaining reports whether the tour has a step after this one.
func (t *Tour) remaining() bool { return !t.beacons && t.beside(t.at, 1) >= 0 }

// position returns which of the tour's steps the callout is at, from 0, and how
// many there are.
func (t *Tour) position() (i, n int) {
	in := t.included()
	i, _ = slices.BinarySearch(in, t.at) // how many come before, even if it has gone since
	return max(min(i, len(in)-1), 0), len(in)
}
