// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"errors"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Option is one of the options of a [Choice] whose values have type T.
type Option[T comparable] struct {
	// Value is the choice's value while the option is chosen.
	Value T
	// Label names the option. Detail says more about it, under the label,
	// for [Radios] and [Cards]. The other looks don't show it.
	Label, Detail string
	// Key chooses the option while the choice has focus, for example "b" or
	// "alt+b". If the key is one letter of the label, with or without
	// modifiers, that letter is underlined.
	Key string
	// Disabled shows the option but keeps it from being chosen. The keys
	// pass over it. Why is its tooltip, for example "needs a paid plan",
	// which also shows for a while after a click on the option or a press of
	// its key.
	Disabled bool
	Why      string
}

// ErrRequired is the error of a [Choice.Required] choice while no option is
// chosen.
var ErrRequired = errors.New("required")

// ChoiceMsg is sent when the user chooses another option, by a choice that
// has no [Choice.OnChange].
type ChoiceMsg[T comparable] struct {
	// ID is the ID of the choice.
	ID bloom.ID
	// Index is the index of the option chosen, and Value is its value.
	Index int
	Value T
}

// Choice lets the user choose one of a few options. It's laid out as radio
// buttons, segments, cards or a cycle, as the [ChoiceLook] of its styles
// says. It's one stop for tab. As with radio buttons, moving with its keys
// also chooses. Make one with [NewChoice].
type Choice[T comparable] struct {
	id       bloom.ID
	opts     []Option[T]
	chosen   int  // -1 for none
	auto     bool // chosen by default, not by the user or the program
	required bool
	shown    bool // the error shows, because [Choice.Check] was called
	across   bool
	styles   styled.Styles[ChoiceStyles]
	look     ChoiceLook
	tone     style.Tone
	keys     key.Keys[ChoiceKeyMap]
	disabled bool

	focus   *bloom.Focus
	focused bool

	onChange func(ChoiceMsg[T]) tea.Cmd

	now     func() time.Time
	hovered int         // -1 for none
	method  ansi.Method // how the terminal measures text, as of the last layout

	// pinned is the option whose Why shows until pinTo, after a click on it
	// or a press of its key. It's -1 for none.
	pinned int
	pinTo  time.Time

	// The thumb of segments slides to the chosen option from cells
	// [fromX, fromX+fromW), starting at slideAt.
	fromX, fromW float64
	slideAt      time.Time
	slideFor     style.Transition
	frames       anim.Ticker
}

// NewChoice returns a choice of opts with the default styles and keys, laid
// out down. The first option that can be chosen starts chosen, unless the
// choice is made [Choice.Required].
func NewChoice[T comparable](opts ...Option[T]) *Choice[T] {
	c := &Choice[T]{
		id:      bloom.NewID("choice"),
		tone:    style.Primary,
		keys:    key.NewKeys(DefaultChoiceKeyMap()),
		now:     time.Now,
		chosen:  -1,
		auto:    true,
		hovered: -1,
		pinned:  -1,
		frames:  anim.NewTicker(anim.FPS(60)),
	}
	c.styles = styled.New(func(sc style.Scope) ChoiceStyles { return ChoiceStylesFor(sc, c.look, c.tone) })
	c.SetOptions(opts...)
	return c
}

// ID returns the choice's ID. It's the ID of the choice's node in the frame,
// which takes focus.
func (c *Choice[T]) ID() bloom.ID { return c.id }

// SetID sets the choice's ID, in place of the one [NewChoice] made. Use
// it to give the choice an ID the program knows, for example to focus it
// with [bloom.Focus].
func (c *Choice[T]) SetID(id bloom.ID) *Choice[T] { c.id = id; return c }

// SetOptions replaces the options. A value chosen by the user or the program
// stays chosen if one of the new options has it, and a choice they left with
// none chosen still has none. Otherwise, the first option that can be chosen
// is chosen, or none for a required choice.
func (c *Choice[T]) SetOptions(opts ...Option[T]) *Choice[T] {
	v, ok := c.Value()
	auto := c.auto
	c.opts = opts
	c.hovered, c.pinned = -1, -1
	c.Select(-1)
	if !auto && (!ok || c.SetValue(v)) {
		return c
	}
	c.chooseFirst()
	return c
}

// chooseFirst puts the choice in its default state: the first option that
// can be chosen is chosen, or none if the choice is required.
func (c *Choice[T]) chooseFirst() {
	c.endSlide()
	c.chosen, c.auto = -1, true
	if !c.required {
		c.chosen = c.step(-1, 1)
	}
}

// Required makes the choice start with no option chosen, rather than the
// first, so that the user has to choose one. Until they do, [Choice.Err]
// returns [ErrRequired]. Use it for a form that needs an answer, for
// example. An option already chosen, by the user or with [Choice.SetValue],
// stays chosen.
func (c *Choice[T]) Required(required bool) *Choice[T] {
	c.required = required
	if c.auto {
		c.chooseFirst()
	}
	return c
}

// IsRequired reports whether the user has to choose an option.
func (c *Choice[T]) IsRequired() bool { return c.required }

// Err returns [ErrRequired] while the choice is required and no option is
// chosen, whether or not the error shows yet. Otherwise it returns nil.
func (c *Choice[T]) Err() error {
	if c.required && c.chosen < 0 {
		return ErrRequired
	}
	return nil
}

// Check returns the choice's error, if it has one. From then on, the choice
// shows its error under the options whenever it has one. Call it when a form
// is submitted, for example.
func (c *Choice[T]) Check() error {
	c.shown = true
	return c.Err()
}

// ShowsErr reports whether the choice shows its error now.
func (c *Choice[T]) ShowsErr() bool { return c.shown && c.Err() != nil }

// HideErr hides the choice's error until the next Check. Use it to start over, for
// example when a form is reset. Err still returns the error.
func (c *Choice[T]) HideErr() { c.shown = false }

// Options returns the options.
func (c *Choice[T]) Options() []Option[T] { return c.opts }

// Across sets whether the options are laid out side by side, rather than one
// under another. [Segments] and [Cycle] are always laid out across.
func (c *Choice[T]) Across(across bool) *Choice[T] { c.across = across; return c }

// Look sets how the options are laid out. The default is [Radios].
func (c *Choice[T]) Look(l ChoiceLook) *Choice[T] { c.look = l; return c.restyle() }

// Tone sets the tone of the chosen option. The default is [style.Primary].
func (c *Choice[T]) Tone(t style.Tone) *Choice[T] { c.tone = t; return c.restyle() }

func (c *Choice[T]) restyle() *Choice[T] { c.styles.Reset(); return c }

// Styles sets how the choice looks, whatever the theme. It replaces the
// styles of its [Choice.Look] and [Choice.Tone].
func (c *Choice[T]) Styles(s ChoiceStyles) *Choice[T] { c.styles.Set(s); return c }

// StylesFunc sets fn to return the choice's styles, in place of those of its
// [Choice.Look] and [Choice.Tone]. The scope passed to fn is for the theme
// and the layer the choice is drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the choice is drawn. If the styles are slow to make,
// keep them until what they're made from changes.
func (c *Choice[T]) StylesFunc(fn func(sc style.Scope) ChoiceStyles) *Choice[T] {
	c.styles.Func(fn)
	return c
}

func (c *Choice[T]) st() ChoiceStyles { return c.styles.Get() }

// KeyMap sets the keys the choice handles while it has focus.
func (c *Choice[T]) KeyMap(km ChoiceKeyMap) *Choice[T] { c.keys.Set(km); return c }

// Rebind makes the choice look up the keys of its [ChoiceKeyMap] by ID in
// lk, for example in the user's keymap.
func (c *Choice[T]) Rebind(lk key.Lookup) *Choice[T] { c.keys.Use(lk); return c }

func (c *Choice[T]) km() *ChoiceKeyMap { return c.keys.Get() }

// Disabled stops the choice from being changed or taking focus, and dims it.
// To disable one option, use [Option.Disabled].
func (c *Choice[T]) Disabled(disabled bool) *Choice[T] {
	c.disabled = disabled
	if disabled {
		c.hovered = -1
		c.Blur()
	}
	return c
}

// IsDisabled reports whether the choice is disabled.
func (c *Choice[T]) IsDisabled() bool { return c.disabled }

// OnChange sets fn to run when the user chooses another option. Without
// it, the choice sends a [ChoiceMsg].
func (c *Choice[T]) OnChange(fn func(ChoiceMsg[T]) tea.Cmd) *Choice[T] {
	c.onChange = fn
	return c
}

// FocusFrom makes the choice take its focus from f, the model's focus. The
// choice is then focused while f has its ID, and with [bloom.WithFocus], tab
// and a click can focus it.
//
// Without FocusFrom, the choice keeps its own focus, which only
// [Choice.Focus] and [Choice.Blur] change. If a node around the choice can
// take the model's focus, the choice is then drawn focused only while the
// nearest such node has that focus (see [bloom.Context.Focus]).
func (c *Choice[T]) FocusFrom(f *bloom.Focus) *Choice[T] { c.focus = f; return c }

// Focus focuses the choice, unless it's disabled.
func (c *Choice[T]) Focus() tea.Cmd {
	if c.disabled {
		return nil
	}
	if c.focus != nil {
		c.focus.Set(c.id)
	}
	c.focused = true
	return nil
}

// Blur takes the focus from the choice.
func (c *Choice[T]) Blur() {
	if c.focus != nil && c.focus.Is(c.id) {
		c.focus.Clear()
	}
	c.focused = false
}

// Focused reports whether the choice has focus.
func (c *Choice[T]) Focused() bool {
	if c.disabled {
		return false
	}
	if c.focus != nil {
		return c.focus.Is(c.id)
	}
	return c.focused
}

// Index returns the index of the chosen option, or -1 if none is chosen.
func (c *Choice[T]) Index() int { return c.chosen }

// Value returns the value of the chosen option, and whether one is chosen.
func (c *Choice[T]) Value() (T, bool) {
	if c.chosen < 0 {
		var zero T
		return zero, false
	}
	return c.opts[c.chosen].Value, true
}

// SetValue chooses the first option with value v, even one the user can't
// choose. It reports whether there is such an option. It doesn't run
// [Choice.OnChange] or slide the thumb of segments.
func (c *Choice[T]) SetValue(v T) bool {
	for i, o := range c.opts {
		if o.Value == v {
			c.Select(i)
			return true
		}
	}
	return false
}

// Select chooses option i as [Choice.SetValue] does, or no option if i is
// -1. It does nothing if i is out of range.
func (c *Choice[T]) Select(i int) *Choice[T] {
	if i < -1 || i >= len(c.opts) {
		return c
	}
	c.chosen, c.auto = i, false
	c.endSlide()
	return c
}

// Clear leaves no option chosen until the user chooses one, for example for
// a question that must be answered.
func (c *Choice[T]) Clear() *Choice[T] { return c.Select(-1) }

// step returns the first option that can be chosen after from, moving by
// dir, or -1 if there is none.
func (c *Choice[T]) step(from, dir int) int {
	for i := from + dir; i >= 0 && i < len(c.opts); i += dir {
		if !c.opts[i].Disabled {
			return i
		}
	}
	return -1
}

// choose chooses option i for the user. It slides the thumb to the option
// and sends the change. If the option can't be chosen, it shows why instead.
func (c *Choice[T]) choose(i int) tea.Cmd {
	if c.disabled || i < 0 || i >= len(c.opts) {
		return nil
	}
	if c.opts[i].Disabled {
		return c.pin(i)
	}
	// The user chose an option that can be chosen, so stop showing why
	// another one can't be.
	c.pinned = -1
	if i == c.chosen {
		return nil
	}
	slide := c.startSlide(i)
	c.chosen, c.auto = i, false
	msg := ChoiceMsg[T]{ID: c.id, Index: i, Value: c.opts[i].Value}
	if c.onChange != nil {
		return tea.Batch(slide, c.onChange(msg))
	}
	return tea.Batch(slide, func() tea.Msg { return msg })
}

// move chooses the next option that can be chosen, moving by dir. If there
// is none, it leaves the key to the nodes around the choice. [Cycle] wraps
// around from the last option to the first.
func (c *Choice[T]) move(dir int) tea.Cmd {
	i := c.after(c.chosen, dir)
	if i < 0 {
		return on.Pass
	}
	return c.choose(i)
}

// after is [Choice.step] for the user: from no option it comes from the end, and [Cycle] wraps
// around.
func (c *Choice[T]) after(from, dir int) int {
	if from < 0 {
		from = c.endOf(dir)
	}
	i := c.step(from, dir)
	if i < 0 && c.st().Look == Cycle {
		i = c.step(c.endOf(dir), dir)
	}
	return i
}

// StepBy chooses the option n after the chosen one as the user does, or before it if n is
// negative, and sends the change. It passes over the options that can't be chosen, and stops
// at the last one. [Cycle] goes on from the first. With none chosen, it counts from the end
// that it comes from.
func (c *Choice[T]) StepBy(n int) tea.Cmd {
	dir := 1
	if n < 0 {
		n, dir = -n, -1
	}
	usable := 0
	for _, o := range c.opts {
		if !o.Disabled {
			usable++
		}
	}
	if n == 0 || usable == 0 {
		return nil
	}
	if c.st().Look == Cycle {
		n = (n-1)%usable + 1 // once around is where it was
	}
	to := c.chosen
	for range n {
		i := c.after(to, dir)
		if i < 0 {
			break
		}
		to = i
	}
	return c.choose(to)
}

// endOf returns the index to step from by dir to reach every option: before
// the first for 1, or past the last for -1.
func (c *Choice[T]) endOf(dir int) int {
	if dir < 0 {
		return len(c.opts)
	}
	return -1
}

// end chooses the first option that can be chosen, counting from the start
// for dir 1, or from the end for dir -1.
func (c *Choice[T]) end(dir int) tea.Cmd {
	return c.choose(c.step(c.endOf(dir), dir))
}

// pin shows why option i can't be chosen, for a while. It shows nothing if
// the option has no Why.
func (c *Choice[T]) pin(i int) tea.Cmd {
	c.pinned = -1
	if c.opts[i].Why == "" {
		return nil
	}
	c.pinned, c.pinTo = i, c.now().Add(redraw.TipFor)
	return redraw.After(redraw.TipFor)
}

// pinnedAt reports whether the reason option i can't be chosen shows now.
func (c *Choice[T]) pinnedAt(i int) bool { return c.pinned == i && c.now().Before(c.pinTo) }

// HandleKey handles the keys of the choice's [ChoiceKeyMap] and of its
// options while it has focus, as [key.Run] does. It reports whether it used
// k, so that the owner can handle the keys it didn't use, for example an
// arrow past the last option. It's for a program that routes keys itself
// rather than with [bloom.Root.Update].
func (c *Choice[T]) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !c.Focused() {
		return nil, false
	}
	st := c.st()
	return key.Run(k, c.handlers(&st)...)
}

// Update handles the frames of the thumb of segments as it slides, and
// reports whether it used msg. Pass it every message.
//
// Update ignores key presses. They reach the choice's node with
// [bloom.Root.Update], or through [Choice.HandleKey].
func (c *Choice[T]) Update(msg tea.Msg) (tea.Cmd, bool) {
	if !c.frames.Animating() {
		return nil, false
	}
	cmd := c.frames.Update(msg)
	if c.slid() >= 1 {
		c.endSlide()
		return nil, cmd != nil
	}
	return cmd, cmd != nil
}

// handlers returns the choice's key handlers, for while it has focus: those
// of its KeyMap, then those of its options' keys.
func (c *Choice[T]) handlers(st *ChoiceStyles) []key.Handler {
	km := c.km()
	// An option's key, for example "l" for "Logs", chooses that option, as
	// the underlined letter in its label tells the user. It's therefore
	// removed from the keys that move. Keys are compared as key.Conflicts
	// compares them, with single spaces.
	norm := func(k string) string { return strings.Join(strings.Fields(k), " ") }
	taken := make(map[string]bool, len(c.opts))
	for _, o := range c.opts {
		if o.Key != "" {
			taken[norm(o.Key)] = true
		}
	}
	free := func(b key.Binding) key.Binding {
		b.Keys = slices.DeleteFunc(slices.Clone(b.Keys), func(k string) bool { return taken[norm(k)] })
		return b
	}
	up, down, left, right := free(km.Up), free(km.Down), free(km.Left), free(km.Right)
	// Help shows only the arrows that match the layout. The other arrows
	// still work, except in [Cycle], which leaves them to the nodes
	// around it.
	if c.isAcross(st) {
		up.Hidden, down.Hidden = true, true
	} else {
		left.Hidden, right.Hidden = true, true
	}
	prev := func() tea.Cmd { return c.move(-1) }
	next := func() tea.Cmd { return c.move(1) }
	hs := make([]key.Handler, 0, 6+len(c.opts))
	if st.Look != Cycle {
		hs = append(hs, key.Do(up, prev), key.Do(down, next))
	}
	hs = append(hs,
		key.Do(left, prev),
		key.Do(right, next),
		key.Do(free(km.First), func() tea.Cmd { return c.end(1) }),
		key.Do(free(km.Last), func() tea.Cmd { return c.end(-1) }),
	)
	for i, o := range c.opts {
		if o.Key == "" {
			continue
		}
		// The option shows the key, so short help doesn't repeat it. The
		// binding's ID is the option's, so that help can run it by ID.
		b := key.New(string(c.id.Sub(i)), o.Label, o.Key).WithSecondary()
		hs = append(hs, key.Do(b, func() tea.Cmd { return c.choose(i) }))
	}
	return hs
}

// isAcross reports whether the options are laid out across.
func (c *Choice[T]) isAcross(st *ChoiceStyles) bool {
	return c.across || st.Look == Segments || st.Look == Cycle
}

// startSlide starts the thumb of segments sliding from where it is now to
// option to. If the styles say the thumb moves at once, it doesn't slide. It
// returns the command for the slide's frames.
func (c *Choice[T]) startSlide(to int) tea.Cmd {
	st := c.st()
	if st.Look != Segments || !st.Slide.Enabled() || c.chosen < 0 || to == c.chosen {
		c.endSlide()
		return nil
	}
	c.fromX, c.fromW, _ = c.thumb(&st)
	c.slideAt, c.slideFor = c.now(), st.Slide
	cmd := c.frames.Start()
	if !c.frames.Animating() {
		// Motion was turned off after the styles were made, so no frames
		// will come.
		c.endSlide()
	}
	return cmd
}

// endSlide puts the thumb at the end of its slide.
func (c *Choice[T]) endSlide() {
	c.slideFor = style.Transition{}
	c.frames.Stop()
}

// slid returns how far the thumb has slid, eased, from 0 to 1. It's 1 while
// the thumb is at rest.
func (c *Choice[T]) slid() float64 {
	d := c.slideFor.Duration
	if d <= 0 {
		return 1
	}
	t := float64(c.now().Sub(c.slideAt)) / float64(d)
	if t >= 1 {
		return 1
	}
	if t < 0 {
		t = 0
	}
	if c.slideFor.Ease != nil {
		return c.slideFor.Ease(t)
	}
	return t
}

// segments returns the first cell of each segment, counted from the start of
// the bar, and the width of each. The first segment starts after the bar's
// Open end.
func (c *Choice[T]) segments(st *ChoiceStyles) (xs, ws []int) {
	xs, ws = make([]int, len(c.opts)), make([]int, len(c.opts))
	x := c.method.StringWidth(st.Open)
	pad := st.Idle.Box.GetPaddingLeft() + st.Idle.Box.GetPaddingRight()
	for i, o := range c.opts {
		if i > 0 {
			x += st.Gap
		}
		xs[i], ws[i] = x, pad+c.method.StringWidth(o.Label)
		x += ws[i]
	}
	return xs, ws
}

// thumb returns the first cell of the thumb of segments now, counted from
// the start of the bar, and its width. The thumb is on the chosen option or
// on its way there. ok is false if no option is chosen, because the thumb
// then doesn't show.
func (c *Choice[T]) thumb(st *ChoiceStyles) (x, w float64, ok bool) {
	if c.chosen < 0 {
		return 0, 0, false
	}
	xs, ws := c.segments(st)
	x, w = float64(xs[c.chosen]), float64(ws[c.chosen])
	if p := c.slid(); p < 1 {
		x = c.fromX + (x-c.fromX)*p
		w = c.fromW + (w-c.fromW)*p
	}
	return x, w, true
}
