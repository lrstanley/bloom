// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// AnswerMsg reports how the user answered a [Dialog].
type AnswerMsg struct {
	// ID is the ID of the dialog, from [Dialog.ID].
	ID bloom.ID
	// Action is the label of the action that was pressed. It is "" if the
	// user backed out of the dialog, or closed one that has no action.
	Action string
	// Value is the text in the dialog's [Dialog.Input], if it has one. It is
	// "" if the user backed out.
	Value string
}

// Dialog asks a question over the rest of the screen, or tells the user
// something. It is modal: while it's open, only its own keys work, and the
// screen under it is dimmed. Make one with [NewDialog], and put it over the
// app's layout with [Dialog.Attach]:
//
//	m.discard = overlay.NewDialog(m.ui, "Discard changes?").
//		Text("Unsaved edits in 3 files.").
//		Detail("This can't be undone.").
//		Tone(style.Warning).
//		Action("Discard", key.New("discard.yes", "discard", "d"), m.discardAll).
//		Focus(&m.focus)
//	...
//	return m.discard.Attach(page) // m.discard.Open() shows it
//
// The button that backs out comes first and the main action last, in the
// dialog's tone. Esc and a click outside the dialog back out too.
//
// What a dialog is for depends on what it's given:
//
//   - With no action, it's an alert, with one button that closes it.
//   - With [Dialog.Action], it asks to confirm.
//   - With [Dialog.Input], it asks for text.
//   - With [Dialog.Require], a name has to be typed to confirm.
//
// Text that's too long for the screen scrolls, between the title and the
// buttons.
type Dialog struct {
	id   bloom.ID
	root *bloom.Root // used for its theme by Layer, or nil

	title, text, detail string
	body                bloom.Child
	tone                style.Tone
	maxW, maxH          int

	cancel      *control.Button
	cancelLabel string // "" for the default, which depends on whether there are actions
	actions     []*action

	input   *input.Text
	require string // what has to be typed into input, or ""

	focus *bloom.Focus
	seen  bloom.FocusSession // the focus that the body was last scrolled to

	open   bool
	keep   bool
	offset int // how far the body is scrolled
	extent scrollExtent
	texts  textHeight

	onCancel  func() tea.Cmd
	onDismiss func(Reason) bool
	decorate  func(bloom.LayerNode) bloom.LayerNode

	styles styled.Styles[DialogStyles]
	keys   key.Keys[DialogKeyMap]
	lookup key.Lookup // from Rebind, for the buttons and input added later
}

// action is a button of a dialog, other than the one that backs out.
type action struct {
	label  string
	key    key.Binding
	do     func(AnswerMsg) tea.Cmd
	button *control.Button
}

// NewDialog returns a closed dialog with the given title, in the
// [style.Primary] tone, with the [DefaultDialogKeyMap] and the
// [DialogStylesFor] its tone. [Dialog.Attach] uses the theme at the place it
// is attached. [Dialog.Layer] uses root's, or [style.Default] if root is nil.
func NewDialog(root *bloom.Root, title string) *Dialog {
	d := &Dialog{
		id:     bloom.NewID("overlay.dialog"),
		root:   root,
		title:  title,
		tone:   style.Primary,
		maxW:   60,
		cancel: control.NewButton(""),
		keys:   key.NewKeys(DefaultDialogKeyMap()),
	}
	d.styles = styled.New(func(sc style.Scope) DialogStyles { return DialogStylesFor(sc, d.tone) })
	d.cancel.OnPress(func() tea.Cmd { return d.dismiss(Closed) })
	return d.sync().restyle()
}

// sync passes the dialog's options on to its buttons and its input, except for
// what restyle does.
func (d *Dialog) sync() *Dialog {
	km := d.keys.Get()
	label := d.cancelLabel
	if label == "" {
		label = "Cancel"
		if len(d.actions) == 0 {
			label = "Close"
		}
	}
	d.cancel.Label(label).SetID(d.id.Sub("cancel")).ShowKey(km.Close).FocusFrom(d.focus)
	for i, a := range d.actions {
		b := a.button.SetID(d.id.Sub("action").Sub(i)).FocusFrom(d.focus)
		switch {
		case a.key.Enabled():
			b.Key(a.key)
		case d.input != nil && b == d.main():
			b.ShowKey(km.Submit)
		default:
			b.ShowKey(key.Binding{})
		}
	}
	if d.input != nil {
		d.input.SetID(d.id.Sub("input")).FocusFrom(d.focus)
	}
	return d.match()
}

// match disables the main action until the text that [Dialog.Require] asks
// for, if any, has been typed.
func (d *Dialog) match() *Dialog {
	for _, a := range d.actions {
		a.button.Disabled(a.button == d.main() && !d.matches())
	}
	return d
}

// restyle gives the main button the dialog's tone, and makes the others
// neutral. The only button of an alert is its main one. It's apart from sync
// because it replaces the styles that a program has given the buttons.
func (d *Dialog) restyle() *Dialog {
	for _, b := range d.Buttons() {
		b.Tone(style.Neutral).Variant(style.Soft)
	}
	d.main().Tone(d.tone).Variant(style.Solid)
	return d
}

// km returns the dialog's bindings in effect. If they changed, it first
// updates the keys that the buttons show.
func (d *Dialog) km() *DialogKeyMap {
	if d.keys.Sync() {
		d.sync()
	}
	return d.keys.Get()
}

// ID returns the dialog's ID. Its layer has this ID, and so does each
// [AnswerMsg] it sends.
func (d *Dialog) ID() bloom.ID { return d.id }

// SetID replaces the ID that [NewDialog] made. The IDs of the dialog's parts
// are made from it. Set it before the dialog opens.
func (d *Dialog) SetID(id bloom.ID) *Dialog { d.id = id; return d.sync() }

// Title sets the dialog's title, which is on its top edge.
func (d *Dialog) Title(s string) *Dialog { d.title = s; return d }

// Text sets what the dialog says. It wraps to the dialog's width.
func (d *Dialog) Text(s string) *Dialog { d.text = s; return d }

// Detail sets the quieter text under [Dialog.Text], for example to say that
// an action can't be undone.
func (d *Dialog) Detail(s string) *Dialog { d.detail = s; return d }

// Body sets a node to show under the text, such as a list of what an action
// changes, or controls. It draws with the theme's [style.Raised] layer, and
// scrolls with the text.
//
// The dialog doesn't pass messages on to it. Update a petal in it yourself.
// To start with the focus on it, focus it after [Dialog.Open].
func (d *Dialog) Body(c bloom.Child) *Dialog { d.body = c; return d }

// Tone sets the tone of the title and of the main action. The default is
// [style.Primary].
//
// It also sets what has the focus when a dialog without an input opens. For
// [style.Warning] and [style.Danger], that's the button that backs out, so
// that pressing enter too early changes nothing. For any other tone it's the
// main action.
func (d *Dialog) Tone(t style.Tone) *Dialog {
	d.tone = t
	d.styles.Reset()
	return d.restyle()
}

// Action adds a button labeled label. The last one added is the main action,
// in the dialog's tone. Any before it are neutral, such as "Don't save" in a
// dialog that asks whether to save.
//
// kb presses the button from anywhere in the dialog, except where its key
// types a letter. It can be the zero Binding for a button without a key.
//
// When the button is pressed, the dialog closes and do runs. If do is nil,
// the dialog sends the [AnswerMsg] instead.
func (d *Dialog) Action(label string, kb key.Binding, do func(AnswerMsg) tea.Cmd) *Dialog {
	a := &action{label: label, key: kb, do: do, button: control.NewButton(label)}
	a.button.OnPress(func() tea.Cmd { return d.press(a) })
	if d.lookup != nil {
		a.button.Rebind(d.lookup)
	}
	d.actions = append(d.actions, a)
	return d.sync().restyle()
}

// Cancel sets the label of the button that backs out. The default is
// "Cancel", or "Close" for a dialog with no action.
func (d *Dialog) Cancel(label string) *Dialog { d.cancelLabel = label; return d.sync() }

// Input adds a text input under the text, which has the focus when the
// dialog opens. Set its value before [Dialog.Open], for example to the name
// to change. The input keeps its own options, such as [input.Text.Validate].
//
// Enter in the input presses the main action. The main action checks the
// value first, and the dialog stays open while it isn't valid. Other actions
// don't check it. The [AnswerMsg] has the value.
//
// The dialog sets the input's ID, its focus and its OnSubmit, and passes
// messages on to it. For a field of another kind, use [Dialog.Body], and
// have the field's OnSubmit return [Dialog.Submit].
func (d *Dialog) Input(in *input.Text) *Dialog {
	d.input, d.require = in, ""
	if in != nil {
		in.OnSubmit(func(input.SubmitMsg) tea.Cmd { return d.Submit() })
		if d.lookup != nil {
			in.Rebind(d.lookup)
		}
	}
	return d.sync()
}

// Require has the user type text before the main action can be pressed, for
// example the name of what will be deleted. The case has to match too. It
// takes the place of [Dialog.Input]. An empty text removes it.
func (d *Dialog) Require(text string) *Dialog {
	if text == "" {
		if d.require == "" {
			return d // an input from Input stays
		}
		return d.Input(nil)
	}
	d.Input(input.NewText().OnChange(func(input.ChangeMsg) tea.Cmd { d.match(); return nil }))
	d.require = text
	return d.match()
}

// matches reports whether the text that [Dialog.Require] asks for, if any,
// has been typed.
func (d *Dialog) matches() bool { return d.require == "" || d.input.Value() == d.require }

// Max sets the largest size of the dialog, including its box. Text wraps at
// the width, and scrolls past the height. If w or h is zero, only the screen
// limits that axis. The default is Max(60, 0).
func (d *Dialog) Max(w, h int) *Dialog { d.maxW, d.maxH = w, h; return d }

// KeepOpen sets whether the dialog stays open when an action is pressed. It's
// for an action that takes time or can fail. Close the dialog with
// [Dialog.Close] once the action is done. The user can still back out before
// that, unless [Dialog.OnDismiss] says no and the button that backs out is
// disabled. Until then, the action's button can
// show a spinner (see [Dialog.Buttons]), and the input an error, with
// [input.Text.SetErr].
func (d *Dialog) KeepOpen(on bool) *Dialog { d.keep = on; return d }

// OnCancel sets fn to run when the user backs out of the dialog, or closes
// one that has no action. The dialog has closed by then. Without fn, the
// dialog sends an [AnswerMsg] with no Action.
func (d *Dialog) OnCancel(fn func() tea.Cmd) *Dialog { d.onCancel = fn; return d }

// OnDismiss sets fn to decide whether the dialog closes when the user
// presses its close key ([Escape]) or clicks outside it ([ClickOutside]). fn
// returns false to keep it open. For example, to ignore clicks outside:
//
//	d.OnDismiss(func(r overlay.Reason) bool { return r != overlay.ClickOutside })
//
// The button that backs out always closes the dialog.
func (d *Dialog) OnDismiss(fn func(Reason) bool) *Dialog { d.onDismiss = fn; return d }

// Decorate sets fn to change the dialog's layer each time it is built. Use
// it for what Dialog has no option for, such as its place or a shadow:
//
//	d.Decorate(func(l bloom.LayerNode) bloom.LayerNode { return l.Shadow(2, 1, fx.Dim{Amount: 0.6}) })
func (d *Dialog) Decorate(fn func(bloom.LayerNode) bloom.LayerNode) *Dialog {
	d.decorate = fn
	return d
}

// Focus sets the model's focus. While the dialog is open, it keeps the focus
// inside. When it closes, it gives the focus back to what had it before.
//
// Without Focus, nothing in the dialog can be reached with tab. Its keys and
// clicks still work, and so does typing in its input.
func (d *Dialog) Focus(f *bloom.Focus) *Dialog { d.focus = f; return d.sync() }

// Buttons returns the dialog's buttons: the one that backs out, and then the
// actions in the order they were added. Use it for what the dialog has no
// option for, such as [control.Button.Status] or [control.Button.SetLoading].
//
// The dialog sets a button's ID, label, key, focus and OnPress, and whether it's
// disabled. [Dialog.Tone] and [Dialog.Action] set their tones and variants, so
// style a button after those.
func (d *Dialog) Buttons() []*control.Button {
	out := make([]*control.Button, 0, len(d.actions)+1)
	out = append(out, d.cancel)
	for _, a := range d.actions {
		out = append(out, a.button)
	}
	return out
}

// Styles sets how the dialog looks, whatever the theme. It replaces the
// styles of its [Dialog.Tone].
func (d *Dialog) Styles(st DialogStyles) *Dialog {
	d.styles.Set(st)
	d.texts = textHeight{}
	return d
}

// StylesFunc sets fn to return the styles for the theme the dialog is drawn
// with, in place of those of its [Dialog.Tone]. fn runs each time the dialog
// is drawn, so cache styles that are slow to make until what they're made
// from changes.
func (d *Dialog) StylesFunc(fn func(sc style.Scope) DialogStyles) *Dialog {
	d.styles.Func(fn)
	d.texts = textHeight{}
	return d
}

// KeyMap sets the dialog's bindings.
func (d *Dialog) KeyMap(km DialogKeyMap) *Dialog { d.keys.Set(km); return d.sync() }

// Rebind makes the dialog, its buttons and its input take their keys from
// lk, such as an app's [key.Map], by the IDs of their bindings.
func (d *Dialog) Rebind(lk key.Lookup) *Dialog {
	d.keys.Use(lk)
	d.lookup = lk
	for _, b := range d.Buttons() {
		b.Rebind(lk)
	}
	if d.input != nil {
		d.input.Rebind(lk)
	}
	return d.sync()
}

// IsOpen reports whether the dialog is open.
func (d *Dialog) IsOpen() bool { return d.open }

// Open opens the dialog, and moves the focus into it. It does nothing if the
// dialog is already open.
//
// The focus goes to the input if there is one, and otherwise to a button that
// depends on the [Dialog.Tone]. Text typed for [Dialog.Require] is cleared.
func (d *Dialog) Open() tea.Cmd {
	if d.open {
		return nil
	}
	d.open, d.offset = true, 0
	if d.focus != nil {
		d.focus.Push(d.id)
	}
	if d.input == nil {
		if d.focus == nil {
			return nil // the keys work without it
		}
		return d.first().Focus()
	}
	if d.require != "" {
		d.input.SetValue("")
		d.match()
	}
	d.input.HideErr()
	return d.input.Focus()
}

// main returns the main button: the last action's, or an alert's only one.
func (d *Dialog) main() *control.Button {
	if n := len(d.actions); n > 0 {
		return d.actions[n-1].button
	}
	return d.cancel
}

// first returns the button that has the focus when a dialog without an input
// opens. It's never one that does harm.
func (d *Dialog) first() *control.Button {
	if d.tone == style.Warning || d.tone == style.Danger {
		return d.cancel
	}
	return d.main()
}

// Close closes the dialog without an answer, so it sends nothing. It gives
// the focus back to what had it when the dialog opened. It does nothing if
// the dialog is already closed.
func (d *Dialog) Close() tea.Cmd {
	if !d.open {
		return nil
	}
	d.open = false
	if d.focus == nil {
		return nil
	}
	scopes := d.focus.Scopes()
	i := slices.IndexFunc(scopes, func(s bloom.FocusScope) bool { return s.ID == d.id })
	switch {
	case i < 0:
	case i == len(scopes)-1:
		d.focus.Pop()
	default:
		// Something opened over the dialog, and still has the focus. When it
		// closes, the focus goes back to what had it before this dialog.
		scopes[i+1].Return = scopes[i].Return
		d.focus.SetScopes(slices.Delete(scopes, i, i+1)...)
	}
	return nil
}

// Submit presses the main action, as enter does in the dialog's input. In a
// dialog with no action, it closes the dialog.
func (d *Dialog) Submit() tea.Cmd { return d.main().Press() }

// enter handles the submit key where nothing with the focus uses it. It
// presses what the focus starts on, or the main action of a dialog with an
// input.
func (d *Dialog) enter() tea.Cmd {
	if d.input != nil {
		return d.Submit()
	}
	return d.first().Press()
}

// press answers the dialog with a.
func (d *Dialog) press(a *action) tea.Cmd {
	if !d.open {
		return nil // a second press, before the closed dialog left the screen
	}
	msg := AnswerMsg{ID: d.id, Action: a.label}
	if d.input != nil {
		if a.button == d.main() && d.input.Check() != nil {
			return d.input.Focus()
		}
		msg.Value = d.input.Value()
	}
	if !d.keep {
		d.Close()
	}
	if a.do != nil {
		return a.do(msg)
	}
	return func() tea.Msg { return msg }
}

// dismiss closes the dialog because the user backed out of it. OnDismiss can
// keep it open, unless the reason is that its button was pressed.
func (d *Dialog) dismiss(reason Reason) tea.Cmd {
	if !d.open || reason != Closed && d.onDismiss != nil && !d.onDismiss(reason) {
		return nil
	}
	d.Close()
	if d.onCancel != nil {
		return d.onCancel()
	}
	msg := AnswerMsg{ID: d.id}
	return func() tea.Msg { return msg }
}

// focused returns the index in buttons of the one with the focus, or -1.
func focused(buttons []*control.Button) int {
	return slices.IndexFunc(buttons, (*control.Button).Focused)
}

// step moves the focus to the next button in direction by, past any that are
// disabled. It stays put at either end.
func (d *Dialog) step(by int) func() tea.Cmd {
	return func() tea.Cmd {
		bs := d.Buttons()
		for i := focused(bs) + by; i >= 0 && i < len(bs); i += by {
			if !bs[i].IsDisabled() {
				return bs[i].Focus()
			}
		}
		return nil
	}
}

// handlers returns the dialog's own bindings, without those of its buttons
// and its input.
func (d *Dialog) handlers() []key.Handler {
	km := d.km()
	onButton := func() bool { return focused(d.Buttons()) >= 0 }
	// The buttons show these keys, so short help doesn't repeat them.
	return []key.Handler{
		key.Do(km.Close.WithSecondary(), func() tea.Cmd { return d.dismiss(Escape) }),
		key.Do(km.Submit.WithSecondary(), d.enter),
		key.Do(km.Prev, d.step(-1)).When(onButton),
		key.Do(km.Next, d.step(1)).When(onButton),
		key.Do(km.Up, func() tea.Cmd { return d.scrollBy(-1) }).When(d.extent.scrolls),
		key.Do(km.Down, func() tea.Cmd { return d.scrollBy(1) }).When(d.extent.scrolls),
		key.Do(km.PageUp, func() tea.Cmd { return d.scrollBy(-d.extent.page()) }).When(d.extent.scrolls),
		key.Do(km.PageDown, func() tea.Cmd { return d.scrollBy(d.extent.page()) }).When(d.extent.scrolls),
	}
}

// HandleKey handles key press k while the dialog is open, and reports whether
// it used it. frame is the frame on screen. It's for a program that routes
// keys itself. With [bloom.Root.Update], the Root gives keys to the dialog's
// nodes.
//
// The dialog is modal, so while it's open, don't give keys that it doesn't
// use to what's under it.
func (d *Dialog) HandleKey(k tea.KeyPressMsg, frame *bloom.Frame) (tea.Cmd, bool) {
	if !d.open {
		return nil, false
	}
	if d.input != nil {
		if cmd, used := d.input.HandleKey(k, frame); used {
			return cmd, true
		}
	}
	for _, b := range d.Buttons() {
		if cmd, used := b.HandleKey(k); used {
			return cmd, true
		}
	}
	if d.focus != nil { // a node of the body goes before the dialog's keys
		if cmd, used := d.focus.HandleKey(k, frame); used {
			return cmd, true
		}
	}
	return key.Run(k, d.handlers()...)
}

// Update handles what isn't a key press or the mouse, such as text pasted
// into the input and the timers of the buttons. It also scrolls the body to
// what has the focus. frame is the frame on screen. It reports whether the
// dialog used msg.
//
// Pass it every message, after [bloom.Root.Update].
func (d *Dialog) Update(msg tea.Msg, frame *bloom.Frame) (tea.Cmd, bool) {
	var cmds []tea.Cmd
	used := false
	add := func(cmd tea.Cmd, ok bool) { cmds, used = append(cmds, cmd), used || ok }
	for _, b := range d.Buttons() {
		add(b.Update(msg))
	}
	if d.open && d.input != nil {
		add(d.input.Update(msg, frame))
	}
	if d.open && d.focus != nil && !d.focus.Holds(d.seen) {
		if at, ok := frame.Reveal(d.bodyID(), d.focus.Current()); ok {
			d.offset = at.Y
		}
		// Right after Open, the frame on screen doesn't have the dialog yet.
		if _, shown := frame.Rect(d.id); shown {
			d.seen = d.focus.Session()
		}
	}
	return tea.Batch(cmds...), used
}
