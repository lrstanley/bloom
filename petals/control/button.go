// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"time"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// PressMsg is sent when a button that has no [Button.OnPress] is pressed.
type PressMsg struct {
	// ID is the ID of the button that was pressed.
	ID bloom.ID
}

// These are how long a hold waits for the terminal to repeat the key, to
// learn that the key is still down. They are used only when the terminal
// doesn't report keys coming up. The first repeat comes after a delay set by
// the user's system, so it gets a longer wait than each repeat after it.
const (
	holdFirstRepeat = 700 * time.Millisecond
	holdRepeat      = 150 * time.Millisecond
)

// These are the button's own timers, handled by its Update.
type (
	holdDoneMsg struct {
		b   *Button
		seq int
	}
	holdCheckMsg struct {
		b   *Button
		seq int
	}
)

// Button is a clickable action that shows its key. Make one with
// [NewButton].
type Button struct {
	id       bloom.ID
	label    string
	glyph    string
	tip      string
	tipOpts  []bloom.TipOption
	tipOpen  bool
	styles   styled.Styles[ButtonStyles]
	tone     style.Tone
	variant  style.Variant
	boxed    bool
	keys     key.Keys[ButtonKeyMap]
	shortcut key.Keys[key.Binding]
	mnemonic bool
	bindKey  bool // the button binds its key, rather than only showing it

	disabled bool
	status   feedback.Status
	why      string

	focus   *bloom.Focus
	focused bool

	onPress func() tea.Cmd
	when    func() bool

	now func() time.Time

	hovered bool
	down    bool // the mouse button is down on it
	flashTo time.Time

	pinTo time.Time // the reason it can't run shows until then, after a press

	loading bool
	spin    anim.Ticker

	// holdFor is how long the button must be held. hold is the phase of the
	// current hold, which began at heldAt.
	holdFor  time.Duration
	hold     holdPhase
	heldAt   time.Time
	holdSeq  int
	checkSeq int
	frames   anim.Ticker
	releases bool // the terminal reports keys coming up
}

// holdPhase is the phase of a [Button.Hold].
type holdPhase int

const (
	holdNone     holdPhase = iota
	holdMouse              // the mouse holds it
	holdKey                // a key holds it, not repeated yet
	holdRepeated           // a key holds it, and the terminal has repeated it
	// holdDone is a key's hold that has lasted long enough, but is waiting
	// to learn that the key is still down.
	holdDone
	// holdSpent is a key's hold that has pressed the button while the key is
	// still down. It keeps the terminal's repeats of the key from starting
	// another hold.
	holdSpent
)

// NewButton returns a button with the given label, and the default styles
// and keys.
func NewButton(label string) *Button {
	b := &Button{
		id: bloom.NewID("button"), label: label,
		tone: style.Neutral, variant: style.Solid,
		keys:   key.NewKeys(DefaultButtonKeyMap()),
		now:    time.Now,
		spin:   anim.NewTicker(),
		frames: anim.NewTicker(anim.FPS(30)),
	}
	b.styles = styled.New(func(sc style.Scope) ButtonStyles {
		if b.boxed {
			return BoxedButtonStylesFor(sc, b.tone, b.variant)
		}
		return ButtonStylesFor(sc, b.tone, b.variant)
	})
	return b
}

// ID returns the button's ID. It's the ID of the button's node in the frame,
// which takes focus.
func (b *Button) ID() bloom.ID { return b.id }

// SetID sets the button's ID, in place of the one [NewButton] made. Use
// it to give the button an ID the program knows, for example to focus it
// with [bloom.Focus].
func (b *Button) SetID(id bloom.ID) *Button { b.id = id; return b }

// Label sets the button's label.
func (b *Button) Label(s string) *Button { b.label = s; return b }

// Glyph sets what goes before the label, such as "▶" or an icon.
func (b *Button) Glyph(s string) *Button { b.glyph = s; return b }

// Tooltip sets the button's tooltip, for example to say what an icon
// means. The options in opts place it, for example [bloom.TipSide].
// A [Button.Status] other than [feedback.Allowed] shows its own
// tooltip instead.
func (b *Button) Tooltip(s string, opts ...bloom.TipOption) *Button {
	b.tip, b.tipOpts = s, opts
	return b
}

// TooltipOpen keeps the button's tooltip open, wherever the pointer is, for
// example on a button that a petal around it draws as focused.
func (b *Button) TooltipOpen(open bool) *Button { b.tipOpen = open; return b }

// Tone sets the button's tone. Use [style.Primary] for the main action of a
// dialog, for example, or [style.Danger] for an action that can't be undone.
// The default is [style.Neutral].
func (b *Button) Tone(t style.Tone) *Button { b.tone = t; return b.restyle() }

// Variant sets how much the button stands out. The default is [style.Solid].
func (b *Button) Variant(v style.Variant) *Button { b.variant = v; return b.restyle() }

// Boxed sets whether a line is drawn around the button, which makes it three
// rows tall, as [BoxedButtonStylesFor] draws it.
func (b *Button) Boxed(enabled bool) *Button { b.boxed = enabled; return b.restyle() }

func (b *Button) restyle() *Button { b.styles.Reset(); return b }

// Styles sets how the button looks, whatever the theme. It replaces the
// styles of its [Button.Tone], [Button.Variant] and [Button.Boxed].
func (b *Button) Styles(s ButtonStyles) *Button { b.styles.Set(s); return b }

// StylesFunc sets fn to return the button's styles, in place of those of
// its [Button.Tone], [Button.Variant] and [Button.Boxed]. The scope
// passed to fn is for the theme and the layer the button is drawn on
// (see [bloom.Context.Theme]).
//
// fn runs each time the button is drawn. If the styles are slow to make,
// keep them until what they're made from changes.
func (b *Button) StylesFunc(fn func(sc style.Scope) ButtonStyles) *Button {
	b.styles.Func(fn)
	return b
}

func (b *Button) st() ButtonStyles { return b.styles.Get() }

// KeyMap sets the keys the button handles while it has focus.
func (b *Button) KeyMap(km ButtonKeyMap) *Button { b.keys.Set(km); return b }

// Rebind makes the button look up its keys by ID in lk, for example in the
// user's keymap. This covers the keys of its [ButtonKeyMap] and the key
// shown on the button.
func (b *Button) Rebind(lk key.Lookup) *Button {
	b.keys.Use(lk)
	b.shortcut.Use(lk)
	return b
}

// Key sets a key that presses the button from anywhere, not only while it
// has focus. Examples are ctrl+s for a save button, or "d" for a button in a
// dialog. For a key bound elsewhere, for example on the dialog the button is
// in, use [Button.ShowKey].
//
// The key works wherever the focus is, unless the button is inside a node
// that can take focus. It then works only while that node, or a node inside
// it, has the focus.
//
// The key is drawn as part of the button, after the label, or as a letter of
// the label with [Button.Mnemonic].
//
// Help lists the key under the label of kb, with the nearest node around the
// button that has an ID (see [bloom.Root.Bindings]). It's listed as
// [key.Binding.Secondary], so short help, for example a footer, leaves it
// out, because the button already shows it.
func (b *Button) Key(kb key.Binding) *Button {
	b.shortcut.Set(kb)
	b.bindKey = true
	return b
}

// ShowKey shows kb on the button, as [Button.Key] does, but doesn't bind it.
// Use it for a key bound elsewhere to [Button.Press], for example on the
// dialog the button is in:
//
//	layer.Keys(key.Do(keys.Delete, del.Press))
func (b *Button) ShowKey(kb key.Binding) *Button {
	b.shortcut.Set(kb)
	b.bindKey = false
	return b
}

// Mnemonic shows the button's key by underlining its letter in the label,
// rather than after the label. It applies only if the key is a letter of the
// label, with or without modifiers. For example, "s" or "alt+s" underlines
// the S of "Save".
func (b *Button) Mnemonic(on bool) *Button { b.mnemonic = on; return b }

// Disabled stops the button from being pressed or taking focus, and dims it.
// For a button that should say why it can't be used, use [Button.Status].
func (b *Button) Disabled(on bool) *Button {
	b.disabled = on
	if on {
		// The button's node gets no mouse events while it's disabled, so it
		// won't learn that the mouse button came up or the pointer left.
		b.down, b.hovered = false, false
		b.Blur()
		b.endHold()
	}
	return b
}

// IsDisabled reports whether the button is disabled.
func (b *Button) IsDisabled() bool { return b.disabled }

// Status sets whether the button's action can run, and why not. It's
// marked as [feedback] marks actions everywhere: with a mark before the
// label, dimmed if the action can't run, and with the reason in the
// button's tooltip.
//
// why is the app's own reason, for example "needs a green build". If it's
// "", the tooltip says what the status means.
//
// A button whose status doesn't run (see [feedback.Status.Runs]) still takes
// focus, so that keyboard users can reach its tooltip. Pressing it shows the
// reason and sends nothing.
func (b *Button) Status(s feedback.Status, why string) *Button {
	b.status, b.why = s, why
	if !s.Runs() {
		b.endHold()
	}
	return b
}

// When sets fn to report whether the button can be pressed now, for example
// only while no dialog is opening or closing. While fn returns false, the
// button's keys, clicks and [Button.Press] do nothing, and help lists its
// keys as inactive. The button still looks the same and takes focus.
// For a button that should also look unavailable, use [Button.Disabled]
// or [Button.Status].
//
// The default is nil, which means the button can always be pressed.
func (b *Button) When(fn func() bool) *Button { b.when = fn; return b }

// active reports whether the button can be pressed now, according to When.
func (b *Button) active() bool { return b.when == nil || b.when() }

// OnPress sets fn to run when the button is pressed. Without it, the button
// sends a [PressMsg].
func (b *Button) OnPress(fn func() tea.Cmd) *Button { b.onPress = fn; return b }

// Hold makes the button one that must be held for d to press it, for example
// for an action that can't be undone. A fill grows across the button while
// it's held, and letting go early presses nothing. The default is zero,
// which presses the button at once.
//
// The mouse holds the button while the mouse button is down on it. A key
// holds it while the terminal repeats the key, which starts after a short
// delay. In a terminal that reports key releases (see
// [tea.KeyboardEnhancements]), the key holds it until it comes up. For that,
// pass the button's Update the [tea.KeyboardEnhancementsMsg] and
// [tea.KeyReleaseMsg].
func (b *Button) Hold(d time.Duration) *Button { b.holdFor = d; return b }

// Holding reports how far through its hold the button is, from 0 to 1. It's
// 0 while the button isn't held.
func (b *Button) Holding() float64 {
	if !b.held() || b.holdFor <= 0 {
		return 0
	}
	return min(float64(b.now().Sub(b.heldAt))/float64(b.holdFor), 1)
}

// SetLoading turns the button's spinner on or off. The spinner takes the
// place of the glyph, or of the label if there is no glyph, and the button
// keeps its width. A loading button takes no presses. Return the command
// from your Update, because it runs the spinner.
func (b *Button) SetLoading(on bool) tea.Cmd {
	b.loading = on
	if !on {
		b.spin.Stop()
		return nil
	}
	b.endHold()
	every := b.st().Spinner.Every
	if every <= 0 {
		return nil
	}
	b.spin = anim.NewTicker(anim.FPS(max(int(time.Second/every), 1)))
	return b.spin.Start()
}

// IsLoading reports whether the button is loading.
func (b *Button) IsLoading() bool { return b.loading }

// FocusFrom makes the button take its focus from f, the model's focus. The
// button is then focused while f has its ID, and with [bloom.WithFocus], tab
// and a click can focus it.
//
// Without FocusFrom, the button keeps its own focus, which only
// [Button.Focus] and [Button.Blur] change. If a node around the button can
// take the model's focus, the button is then drawn focused only while the
// nearest such node has that focus (see [bloom.Context.Focus]).
func (b *Button) FocusFrom(f *bloom.Focus) *Button { b.focus = f; return b }

// Focus focuses the button, unless it's disabled.
func (b *Button) Focus() tea.Cmd {
	if b.disabled {
		return nil
	}
	if b.focus != nil {
		b.focus.Set(b.id)
	}
	b.focused = true
	return nil
}

// Blur takes the focus from the button.
func (b *Button) Blur() {
	if b.focus != nil && b.focus.Is(b.id) {
		b.focus.Clear()
	}
	b.focused = false
}

// Focused reports whether the button has focus.
func (b *Button) Focused() bool {
	if b.disabled {
		return false
	}
	if b.focus != nil {
		return b.focus.Is(b.id)
	}
	return b.focused
}

// runs reports whether a press runs the button's action. It doesn't while
// the button is loading, or if its status keeps it from running.
func (b *Button) runs() bool { return !b.loading && b.status.Runs() }

// dimmed reports whether the button is drawn disabled.
func (b *Button) dimmed(st *ButtonStyles) bool {
	return b.disabled || st.Marks.Mark(b.status).Dim
}

// Press presses the button, as a click or its key does. It does nothing if
// the button is disabled or loading, or if [Button.When] reports false. If
// the button's status keeps it from running, Press shows why instead. A
// [Button.Hold] button runs at once, without being held.
func (b *Button) Press() tea.Cmd {
	if b.disabled || !b.active() {
		return nil
	}
	if !b.runs() {
		return b.blocked()
	}
	return b.run()
}

// run runs the button's action, and draws the button pressed for a moment.
func (b *Button) run() tea.Cmd {
	var cmd tea.Cmd
	if d := b.st().Flash; d > 0 {
		b.flashTo = b.now().Add(d)
		cmd = redraw.After(d)
	}
	if b.onPress != nil {
		return tea.Batch(cmd, b.onPress())
	}
	id := b.id
	return tea.Batch(cmd, func() tea.Msg { return PressMsg{ID: id} })
}

// pinned reports whether the reason the button can't run shows now, after a
// press.
func (b *Button) pinned() bool { return b.now().Before(b.pinTo) }

// blocked handles a press of a button that can't run, by showing why. A
// loading button shows nothing.
func (b *Button) blocked() tea.Cmd {
	if b.loading {
		return nil
	}
	b.pinTo = b.now().Add(redraw.TipFor)
	return redraw.After(redraw.TipFor)
}

// keyDown handles a press of the button's key, or a repeat of it while it's
// held down.
func (b *Button) keyDown() tea.Cmd {
	if b.holdFor <= 0 || !b.runs() {
		return b.Press()
	}
	switch b.hold {
	case holdNone:
		return b.startHold(holdKey)
	case holdMouse:
		return nil
	case holdDone:
		return b.confirm()
	case holdKey:
		b.hold = holdRepeated
	case holdRepeated, holdSpent:
		// The terminal is repeating the key, so it's still down.
	}
	return b.check(holdRepeat)
}

// held reports whether the button is being held, by the mouse or a key.
func (b *Button) held() bool { return b.hold != holdNone && b.hold != holdSpent }

// startHold starts a hold in phase p, which is holdMouse or holdKey.
func (b *Button) startHold(p holdPhase) tea.Cmd {
	b.hold, b.heldAt = p, b.now()
	b.holdSeq++
	done := holdDoneMsg{b: b, seq: b.holdSeq}
	cmds := []tea.Cmd{
		tea.Tick(b.holdFor, func(time.Time) tea.Msg { return done }),
		b.frames.Start(),
	}
	if p == holdKey {
		cmds = append(cmds, b.check(holdFirstRepeat))
	}
	return tea.Batch(cmds...)
}

// check starts a timer of d, to learn whether the key holding the button is
// still down. A terminal that reports keys coming up doesn't need it.
func (b *Button) check(d time.Duration) tea.Cmd {
	if b.releases {
		return nil
	}
	b.checkSeq++
	msg := holdCheckMsg{b: b, seq: b.checkSeq}
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

// confirm ends a hold that has lasted long enough, and presses the button.
// It presses nothing if When has turned false since the hold began.
func (b *Button) confirm() tea.Cmd {
	byKey := b.hold != holdMouse
	b.endHold()
	if !b.active() {
		return nil
	}
	if !byKey {
		return b.run()
	}
	b.hold = holdSpent
	return tea.Batch(b.run(), b.check(holdRepeat))
}

// endHold ends a hold, if there is one, without pressing the button. A spent
// hold stays spent until the key comes up.
func (b *Button) endHold() {
	if !b.held() {
		return
	}
	b.hold = holdNone
	b.holdSeq++
	b.checkSeq++
	b.frames.Stop()
}

// pressing reports whether the button is drawn pressed now, because the
// mouse button is down on it or it was just pressed.
func (b *Button) pressing() bool {
	return (b.down && !b.held()) || b.now().Before(b.flashTo)
}

// HandleKey handles the keys of the button's [ButtonKeyMap] while it has
// focus, and the key set with [Button.Key] always, as [key.Run] does. It
// reports whether it used k, so that the owner can handle the keys it didn't
// use. It's for a program that routes keys itself rather than with
// [bloom.Root.Update].
func (b *Button) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if b.disabled {
		return nil, false
	}
	return key.Run(k, b.handlers(b.Focused())...)
}

// Update handles the timers and frames of a [Button.Hold], the frames of
// the spinner, and keys coming up. It reports whether it used msg. Pass it
// every message.
//
// A button that neither holds nor loads doesn't need Update. The flash of a
// press, and the reason a press can't run, end on their own.
//
// Update ignores key presses. They reach the button's node with
// [bloom.Root.Update], or through [Button.HandleKey].
func (b *Button) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyboardEnhancementsMsg:
		b.releases = msg.SupportsEventTypes()
		return nil, false
	case tea.KeyReleaseMsg:
		k := tea.KeyPressMsg(msg)
		if b.hold == holdNone || b.hold == holdMouse ||
			!b.km().Press.Matches(k) && !b.shortcut.Get().Matches(k) {
			return nil, false
		}
		b.releases = true
		b.keyUp()
		return nil, true
	case holdDoneMsg:
		if msg.b != b || msg.seq != b.holdSeq || !b.held() {
			return nil, msg.b == b
		}
		// A hold by a key is still held if the terminal has repeated the
		// key, or if the terminal reports keys coming up and hasn't reported
		// this one.
		if b.hold == holdMouse || b.hold == holdRepeated || b.releases {
			return b.confirm(), true
		}
		b.hold = holdDone
		b.frames.Stop()
		return nil, true
	case holdCheckMsg:
		// No repeat of the key came in time, so the key came up.
		if msg.b != b || msg.seq != b.checkSeq {
			return nil, msg.b == b
		}
		if b.hold != holdMouse {
			b.keyUp()
		}
		return nil, true
	}
	cmd := tea.Batch(b.spin.Update(msg), b.frames.Update(msg))
	return cmd, cmd != nil
}

// keyUp handles the key that holds the button coming up. It ends the hold,
// even a spent one.
func (b *Button) keyUp() {
	b.endHold()
	b.hold = holdNone
}

func (b *Button) km() *ButtonKeyMap { return b.keys.Get() }

// pressKey returns the handler that presses the button while it has focus.
// It's active only while When allows a press.
func (b *Button) pressKey() key.Handler {
	return key.Do(b.km().Press, b.keyDown).When(b.active)
}

// ownKey returns the handler for sk, the key set with Key. It's active only
// while When allows a press.
func (b *Button) ownKey(sk key.Binding) key.Handler {
	// The button shows the key, so short help doesn't repeat it.
	sk.Secondary = true
	return key.Do(sk, b.keyDown).When(b.active)
}

// handlers returns the button's key handlers: those of its KeyMap, only if
// focused is set, and the one for its own key.
func (b *Button) handlers(focused bool) []key.Handler {
	var hs []key.Handler
	if focused {
		hs = append(hs, b.pressKey())
	}
	if sk := b.shortcut.Get(); b.bindKey && sk.Enabled() {
		hs = append(hs, b.ownKey(*sk))
	}
	return hs
}
