// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package alert

import (
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// ActionMsg is sent when an action that was added without a function is
// pressed (see [Alert.Action]).
type ActionMsg struct {
	// ID is the ID of the [Alert].
	ID bloom.ID
	// Action is the label of the action.
	Action string
}

// DismissMsg is sent when the user dismisses an alert that has no
// [Alert.OnDismiss].
type DismissMsg struct {
	// ID is the ID of the [Alert].
	ID bloom.ID
}

// Alert is a message that sits in the page. Make one with [New].
type Alert struct {
	id      bloom.ID
	title   string
	text    string
	glyph   string // "" for the styles' own
	tone    style.Tone
	look    Look
	density Density
	styles  styled.Styles[Styles]
	drawn   *Styles // the styles of the last layout, which its buttons are drawn with
	keys    key.Keys[KeyMap]
	lookup  key.Lookup // from Rebind, for the actions added later

	actions     []*control.Button
	closer      *control.Button
	dismissible bool
	onDismiss   func() tea.Cmd

	focus *bloom.Focus
	frame func() *bloom.Frame // the frame on screen, as of the last layout

	// presence is how far the alert has unfolded, as of when it was last shown
	// or hidden. The layout moves a copy of it on.
	presence anim.Presence
	now      func() time.Time
}

// New returns an alert with the given title, in the [style.Info] tone and the
// [Soft] look.
func New(title string) *Alert {
	a := &Alert{
		title:  title,
		tone:   style.Info,
		keys:   key.NewKeys(DefaultKeyMap()),
		closer: control.NewButton("").Tooltip("Dismiss"),
		now:    time.Now,
	}
	a.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, a.look, a.density, a.tone) })
	st := a.styles.Get()
	a.drawn = &st
	a.closer.
		StylesFunc(func(style.Scope) control.ButtonStyles { return a.drawn.Close }).
		When(a.Visible).
		OnPress(a.Dismiss)
	return a.Hidden(false).SetID(bloom.NewID("alert"))
}

// ID returns the alert's ID, which is the ID of its node in the frame.
func (a *Alert) ID() bloom.ID { return a.id }

// SetID replaces the ID that [New] made. The IDs of the alert's buttons are
// made from it.
func (a *Alert) SetID(id bloom.ID) *Alert {
	a.id = id
	a.closer.SetID(id.Sub("dismiss"))
	for i, b := range a.actions {
		b.SetID(id.Sub("action").Sub(i))
	}
	return a
}

// Title sets the alert's first line, which says what happened.
func (a *Alert) Title(s string) *Alert { a.title = s; return a }

// Text sets what the alert says under its title, such as what to do about it.
// A [Banner] and a [Line] have it after the title, on the same row.
func (a *Alert) Text(s string) *Alert { a.text = s; return a }

// Glyph sets what goes before the title, such as an icon. If it's "", the
// alert shows the glyph of its tone.
func (a *Alert) Glyph(s string) *Alert { a.glyph = s; return a }

// Tone sets the alert's tone, such as [style.Danger] for something that
// failed. The default is [style.Info].
func (a *Alert) Tone(t style.Tone) *Alert { a.tone = t; return a.restyle() }

// Look sets how the alert is laid out and drawn. The default is [Soft].
func (a *Alert) Look(l Look) *Alert { a.look = l; return a.restyle() }

// Density sets how much space the alert has around what it says. The default is
// [Compact].
func (a *Alert) Density(d Density) *Alert { a.density = d; return a.restyle() }

func (a *Alert) restyle() *Alert { a.styles.Reset(); return a }

// Action adds a button labeled label. The first one added is the main action,
// and stands out more than the others.
//
// When the button is pressed, run runs. If run is nil, the alert sends an
// [ActionMsg] instead. The alert stays until something hides it. For an action
// that also puts it away, return [Alert.Hide] from run.
//
// The key of kb presses the button wherever the focus is, as with
// [control.Button.Key], and is shown on it. For a button without a key, kb is
// the zero Binding.
func (a *Alert) Action(label string, kb key.Binding, run func() tea.Cmd) *Alert {
	if run == nil {
		run = func() tea.Cmd {
			msg := ActionMsg{ID: a.id, Action: label}
			return func() tea.Msg { return msg }
		}
	}
	first := len(a.actions) == 0
	b := control.NewButton(label).
		StylesFunc(func(style.Scope) control.ButtonStyles {
			if first {
				return a.drawn.Action
			}
			return a.drawn.Other
		}).
		Key(kb).
		When(a.Visible).
		OnPress(run).
		FocusFrom(a.focus)
	if a.lookup != nil {
		b.Rebind(a.lookup)
	}
	a.actions = append(a.actions, b)
	return a.SetID(a.id)
}

// Buttons returns the buttons of the alert's actions, in the order they were
// added. Use it for what the alert has no option for, such as
// [control.Button.SetLoading] or [control.Button.Status].
func (a *Alert) Buttons() []*control.Button { return slices.Clone(a.actions) }

// Dismissible sets whether the alert has a × that dismisses it. It's a button,
// so the tab key reaches it (see [Alert.FocusFrom]). The default is false.
func (a *Alert) Dismissible(on bool) *Alert { a.dismissible = on; return a }

// OnDismiss sets fn to run when the user dismisses the alert, for example to
// remember not to show it again. Without it, the alert sends a [DismissMsg].
func (a *Alert) OnDismiss(fn func() tea.Cmd) *Alert { a.onDismiss = fn; return a }

// Dismiss hides the alert as a click on its × does, which runs
// [Alert.OnDismiss]. Use it for a key that dismisses the alert wherever the
// focus is. It does nothing if the alert is hidden.
func (a *Alert) Dismiss() tea.Cmd {
	if !a.Visible() {
		return nil
	}
	hide := a.Hide()
	if a.onDismiss != nil {
		return tea.Batch(hide, a.onDismiss())
	}
	msg := DismissMsg{ID: a.id}
	return tea.Batch(hide, func() tea.Msg { return msg })
}

// Hidden sets whether the alert is hidden, at once. Use it to make an alert
// that shows later. To show or hide one that's on screen, use [Alert.Show] and
// [Alert.Hide], which unfold and fold it.
func (a *Alert) Hidden(hidden bool) *Alert {
	a.presence = resting(!hidden, style.Transition{}, a.now())
	return a
}

// Visible reports whether the alert shows. It doesn't while it folds.
func (a *Alert) Visible() bool { return a.presence.Shown() }

// Show shows the alert. It does nothing if it already shows.
func (a *Alert) Show() tea.Cmd { return a.set(true) }

// Hide hides the alert, without telling the program that it was dismissed. If
// it had the focus, the focus goes to the next node that takes it.
//
// A hidden alert takes no room, but a column with a gap still has the gap
// around it. To leave that out too, place its [Alert.Slot].
func (a *Alert) Hide() tea.Cmd {
	if a.Visible() && a.Focused() {
		a.leave()
	}
	return a.set(false)
}

func (a *Alert) set(shown bool) tea.Cmd {
	if a.Visible() == shown {
		return nil
	}
	tr, now := a.styles.Get().Motion, a.now()
	a.presence.Advance(now)
	if !tr.Enabled() {
		a.presence = resting(shown, tr, now)
		return nil
	}
	if !a.presence.Animating() {
		a.presence = resting(!shown, tr, now)
	}
	if shown {
		a.presence.ShowAt(now)
	} else {
		a.presence.HideAt(now)
	}
	return redraw.Frames(0, tr.Duration)
}

// resting returns a presence that moves as tr does, and has been shown or
// hidden for a long time.
func resting(shown bool, tr style.Transition, now time.Time) anim.Presence {
	p := anim.NewPresence(tr.Options()...)
	if shown {
		p.ShowAt(now.Add(-time.Hour))
		p.Advance(now)
	}
	return p
}

// leave moves the focus from the alert to the next node that takes it, or
// clears it if there is none.
func (a *Alert) leave() {
	if a.focus != nil && a.frame != nil {
		for range a.buttons() {
			if a.Focused() {
				a.focus.Next(a.frame())
			}
		}
	}
	a.Blur()
}

// closes reports whether the alert shows a ×.
func (a *Alert) closes() bool { return a.dismissible && a.drawn.CloseGlyph != "" }

// buttons returns every button the alert shows, with its × last.
func (a *Alert) buttons() []*control.Button {
	bs := a.Buttons()
	if a.closes() {
		bs = append(bs, a.closer)
	}
	return bs
}

// Styles sets how the alert looks, whatever the theme. It replaces the styles
// that [Alert.Look], [Alert.Density] and [Alert.Tone] give.
func (a *Alert) Styles(s Styles) *Alert { a.styles.Set(s); a.drawn = &s; return a }

// StylesFunc sets fn to return the styles for the theme and layer the alert is
// drawn on (see [bloom.Context.Theme]). It replaces the styles that
// [Alert.Look], [Alert.Density] and [Alert.Tone] give. fn runs several times each time the alert
// is drawn, so cache styles that are slow to make until what they're made from
// changes (see [style.Memo]).
func (a *Alert) StylesFunc(fn func(sc style.Scope) Styles) *Alert { a.styles.Func(fn); return a }

// KeyMap sets the keys the alert handles while one of its buttons has focus.
func (a *Alert) KeyMap(km KeyMap) *Alert { a.keys.Set(km); return a }

// Rebind makes the alert and its buttons take their keys from lk, such as the
// user's keymap, by the IDs of their bindings.
func (a *Alert) Rebind(lk key.Lookup) *Alert {
	a.keys.Use(lk)
	a.lookup = lk
	a.closer.Rebind(lk)
	for _, b := range a.actions {
		b.Rebind(lk)
	}
	return a
}

// FocusFrom makes the alert's buttons take focus from f, the model's focus.
// Each of them is a stop for the tab key. An alert without buttons takes no
// focus.
//
// Without FocusFrom, the alert keeps its own focus, which only [Alert.Focus]
// and [Alert.Blur] change.
func (a *Alert) FocusFrom(f *bloom.Focus) *Alert {
	a.focus = f
	a.closer.FocusFrom(f)
	for _, b := range a.actions {
		b.FocusFrom(f)
	}
	return a
}

// Focus focuses the first of the alert's buttons that isn't disabled, while the
// alert shows.
func (a *Alert) Focus() tea.Cmd {
	for _, b := range a.buttons() {
		if a.Visible() && !b.IsDisabled() {
			return b.Focus()
		}
	}
	return nil
}

// Blur removes the focus from the alert's buttons.
func (a *Alert) Blur() {
	for _, b := range a.buttons() {
		b.Blur()
	}
}

// Focused reports whether one of the alert's buttons has focus.
func (a *Alert) Focused() bool { return slices.ContainsFunc(a.buttons(), (*control.Button).Focused) }

// Update handles the timers of the alert's buttons, and reports whether it used
// msg. Only an alert with a button that loads or has to be held needs it. Pass
// it every message (see [control.Button.Update]).
func (a *Alert) Update(msg tea.Msg) (tea.Cmd, bool) {
	var cmds []tea.Cmd
	used := false
	for _, b := range a.actions {
		cmd, ok := b.Update(msg)
		cmds, used = append(cmds, cmd), used || ok
	}
	return tea.Batch(cmds...), used
}

// HandleKey handles the keys of the alert's actions, and of the button with the
// focus, and reports whether it used k. It's for a program that routes keys
// itself. With [bloom.Root.Update], the Root gives the alert its keys.
func (a *Alert) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !a.Visible() {
		return nil, false
	}
	for _, b := range a.buttons() {
		if cmd, used := b.HandleKey(k); used {
			return cmd, true
		}
	}
	return key.Run(k, a.handlers()...)
}

// handlers returns the bindings that work while one of the alert's buttons has
// focus.
func (a *Alert) handlers() []key.Handler {
	if !a.dismissible || !a.Focused() {
		return nil
	}
	return []key.Handler{key.Do(a.keys.Get().Dismiss, a.Dismiss)}
}
