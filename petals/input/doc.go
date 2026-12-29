// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package input holds the petals for entering text and numbers. [Text] is
// a one-line field, [Area] is a multi-line field that grows with what's typed,
// [PIN] is a row of cells for a code, [Secret] is a field for a password or
// a token that hides what's in it, and [Number] is a number that can be typed
// or stepped. They share one editing core,
// [bloomfx.dev/petals/input/textedit].
//
//	port := input.NewText().Label("Port").Restrict(unicode.IsDigit).Limit(5).Counter(true).
//		Validate(checkPort).FocusFrom(&m.focus)
//	msg := input.NewArea().Label("Commit message").Rows(4, 10).Limit(500).Counter(true).
//		FocusFrom(&m.focus)
//	code := input.NewPIN(6).Group(3).OnSubmit(m.verify).FocusFrom(&m.focus)
//	pass := input.NewSecret().Label("Password").OnSubmit(m.login).FocusFrom(&m.focus)
//	timeout := input.NewNumber().Min(0).Max(5000).Step(50).Suffix("ms").FocusFrom(&m.focus)
//
// Most of what follows describes a Text. It holds for the others too, except
// where the Text areas, Codes, Secrets and Numbers sections say otherwise.
//
// # Editing
//
// The editing core handles typing, the readline keys, selecting with shift,
// undo and redo, and cutting and pasting.
//
// The text is a [bloom.Viewport] with a caret, so bloom handles the mouse. A
// click places the caret, a drag or a shift+click selects, and a double
// click selects a word. Root.CopySelection copies the selected text, like
// any other selection. The terminal's own cursor is shown at the caret, and
// the text scrolls sideways to keep the caret in sight.
//
// What goes in is cleaned: escape sequences and control characters are
// dropped, a tab becomes a space, and pasted lines are joined with spaces.
// [Text.Restrict] lets in only some characters, for example digits.
// [Text.Pattern] allows only edits that leave a value it matches.
// [Text.Limit] caps the number of characters.
//
// # Around the text
//
// [Text.Placeholder] shows while the input is empty. [Text.Prefix] and
// [Text.Suffix] go on either side of the text, for example an icon or a
// unit. [Text.Clearable] adds a button that clears the value. [Text.Counter]
// shows how many characters the value has, and the limit if there is one.
// [Text.Label] goes before the field. In a look with a border, the label and
// the counter go on the field's top edge instead.
//
// [Text.Suggest] completes what's typed with ghost text. Tab accepts it, as
// do a click on it and the right key at the end of the value.
//
// # Text areas
//
// An [Area] is as tall as its text, which wraps at words, within the
// smallest and largest number of rows set by [Area.Rows]. Past the largest,
// it scrolls and keeps the caret in sight. Without a largest, it grows into
// the room it's given.
//
// Enter starts a new line. Up and down move by wrapped rows and keep to a
// column. Pgup and pgdown move by one row less than the field's height.
// [Area.Wrap] can turn wrapping off, and long lines then scroll sideways.
// Pasted text keeps its lines and tabs.
//
// The wheel scrolls the text by the number of rows set with
// [Area.WheelStep], or else by the Root's [bloom.WithWheelStep]. While the
// text doesn't all fit, a scrollbar shows on the field's right border, or in
// its last column if there's no border. [Area.HideScrollbar] leaves out the
// area's scrollbars, so the program can draw them elsewhere, for example on
// a box around the area. Such a scrollbar follows [Area.TextID].
//
// [Area.LineNumbers] numbers the lines. [Area.Prompt] and [Area.PromptFunc]
// put a prompt before each row. The area's label goes above the field and
// its counter below it, or both go on the field's top border if it has one.
// An Area has no prefix, suffix, suggestions or clear button.
//
// # Codes
//
// A [PIN] has a cell for each character of a code. Typing fills the current
// cell and moves to the next one, and backspace steps back. Typing in a cell
// that's already filled replaces its character. A click on a cell moves to
// it. The filled cells always come first, with no empty ones between them.
//
// A paste is spread across the cells, and a paste of a whole code replaces
// whatever was there. A PIN takes digits, or the characters set with
// [PIN.Restrict], such as [IsAlphanumeric]. The rest are dropped, so a code
// of digits can be pasted along with the words around it.
//
// Filling the last cell submits the code, as enter does, and sends
// a [SubmitMsg]. If the code turns out to be wrong, call [PIN.Reject]. The
// cells shake and clear, and the error shows until the next code is started:
//
//	case verifiedMsg:
//		if msg.err != nil {
//			return m, m.code.Reject(msg.err)
//		}
//
// A code that [PIN.Validate] turns away does the same by itself.
//
// [PIN.Mask] hides the characters, [PIN.Group] splits the cells into groups,
// and [PIN.Placeholder] marks the empty ones. In a narrow space, the gaps
// between the cells close up first. A PIN has no selection, prefix, suffix,
// counter or clear button.
//
// # Secrets
//
// A [Secret] shows a mask in place of its value, for example 12 dots. The mask
// is the same for every value, so it doesn't tell how long the value is.
// [Secret.Mask] sets it, for example to [SecretBullets] or [SecretLabel].
//
// While the user types, there's a dot for each character instead, so that each
// key shows. Once the focus leaves or the value is submitted, the mask is
// back. [Secret.FixedMask] keeps the mask the same during typing too. When an
// edit leaves the mask as it was, the mask changes color for a moment instead.
//
// Typing or pasting replaces a value from before the input got the focus, or
// one that was submitted. Backspace clears it. That's because nobody can edit
// what they can't see. To change a part of such a value, reveal it first. It
// can then be edited until the focus leaves or it's submitted, even after it's
// hidden again.
//
// While a value is typed hidden, the caret stays at its end. The key that
// deletes the word before the caret deletes everything, because nobody can see
// where the word starts. Nothing can be selected, and there's no undo.
//
// A click on "show" or ctrl+r reveals the value, and it can then be edited
// like that of a Text. It's hidden again after 5 seconds without an edit or a
// move of the caret (see [Secret.RevealFor]), when the focus leaves, and when
// it's submitted. [Secret.Revealable] can turn revealing off.
//
// [Secret.Copyable] adds a button and a key that copy the value without
// revealing it. [Secret.PasteOnly] is for a token that nobody should type: it
// refuses typing, and a paste replaces the value. [Secret.Strength] puts
// a strength meter under the field, for choosing a new password.
//
// The value isn't in the frame while it's hidden, and never in a tooltip. The
// [SecretChangeMsg] and [SecretSubmitMsg] that the input sends don't hold it,
// so read it with the Value method. But a program that logs every message it
// gets still logs the secret, because the keys and the pastes that put it in
// are messages too. So are the [bloom.SelectionMsg] and [bloom.CopyMsg] of
// text selected while it's revealed, which have the ID [Secret.TextID].
//
// A Secret has no suffix, counter, limit or suggestions. It can't let in only
// some characters either, because nobody would see that the others were
// dropped. Use [Secret.Validate] for that.
//
// # Numbers
//
// A [Number] always holds a number. [Number.Min] and [Number.Max] bound it,
// and it's rounded to [Number.Precision], or else to as many decimals as
// [Number.Step] has. [Number.Suffix] adds a unit, and [Number.Thousands] sets
// a separator that shows while the number isn't being edited.
// [Number.Width] makes the field wider, and [NumberStyles] says where the
// number and its unit go in it.
//
// Up and down step the number, and with shift they take a big step (see
// [Number.BigStep]). With the mouse, these step it:
//
//   - A press on a button. Holding it down keeps stepping. At a bound, the
//     button that would go past it is disabled.
//   - The wheel, while the input has focus. Otherwise the wheel is left to
//     what's around the input, so scrolling past it doesn't change it.
//   - A drag sideways across the number, by one step for each cell.
//   - A drag along the [Number.Track], or a click on it.
//
// Holding ctrl, alt or shift makes each of these a big step, apart from the
// wheel and the track. Many terminals keep shift for selecting text.
//
// Typing replaces the number, and a click on it edits it at that place. What's
// typed can be past the bounds or have too many decimals, while
// [Number.Value] is already fitted to them. The edit ends with enter, with
// a step, or when the focus leaves, and the fitted number then shows. Esc
// ends it too, and brings back the number from before. A paste takes the first
// number in the text, so "$1,250 per month" pastes as 1250.
//
// [Number.Stepper] sets which buttons there are:
//
//   - [Sides], the default, puts − and + on either side of the number.
//   - [Stacked] puts ▲ over ▼ after it.
//   - [Arrows] puts it between ‹ and ›. Left and right then step it, and up,
//     down and letters are left to the nodes around it, such as a list of
//     settings.
//   - [Bare] has no buttons.
//
// A Number needs every message in [Number.Update] even without pasting, as
// a timer message steps it while a button is held. It sends
// a [NumberChangeMsg] and a [NumberSubmitMsg] in place of those of a Text. It
// has no placeholder, prefix, suggestions, counter or clear button.
//
// # Validation
//
// [Text.Validate] and [Text.Required] check the value as it changes. The
// error doesn't show at once, so nothing turns red while the first
// characters are typed. It first shows when the focus leaves after an edit,
// when the value is submitted, or when [Text.Check] is called. From then on,
// it's kept up to date as the value changes.
//
// The error's text shows under the field. The field is drawn in its invalid
// style, with a mark at its end.
//
// # Routing
//
// The input's keys are on its field's node, and [bloom.Root.Update] routes
// keys to them while the input has focus. The node captures text, so typing
// "q" puts in a letter rather than quitting the program. Give the input the
// model's focus with [Text.FocusFrom], and tab or a click then moves the
// focus to it.
//
// Text that the terminal pastes isn't a key press, so pass the input every
// message, along with the frame on screen:
//
//	cmd, _ := m.name.Update(msg, m.ui.Frame())
//
// A program that routes keys itself, without the Root, passes them to
// [Text.HandleKey]. It handles them the way [key.Run] does, so key sequences
// don't work there.
//
// [Text.Keys] adds the program's own handlers to the field's node, after the
// input's, for example for a key that ends the editing.
//
// The input sends a [ChangeMsg] when the user changes the value, and a
// [SubmitMsg] when a valid value is submitted. [Text.OnChange] and
// [Text.OnSubmit] replace those messages with functions.
//
// # Keys
//
// These are the input's bindings in [DefaultTextKeyMap], by ID. It also has
// the editing core's bindings (see [textedit.DefaultKeyMap]):
//
//	input.accept  tab    take the ghost text (right and end do too, at the end)
//	input.submit  enter  check the value, and send it once it's valid
//	input.clear   esc    clear a clearable input, while it holds a value
//
// These are an area's bindings in [DefaultAreaKeyMap]. It also has the
// editing core's bindings, where enter starts a line (textedit.newline):
//
//	area.submit   alt+enter, ctrl+enter  check the value, and send it once it's valid
//
// For a message composer that sends on enter, bind area.submit to enter and
// textedit.newline to shift+enter. The area checks area.submit before the
// editing core's keys.
//
// These are a secret's bindings in [DefaultSecretKeyMap]. It also has the
// editing core's bindings, and input.submit and input.clear from above:
//
//	input.reveal  ctrl+r  show the value, or hide it again
//	input.copy    alt+c   copy the value of a copyable input
//
// This is a PIN's binding in [DefaultPINKeyMap]. It also has the editing
// core's bindings, apart from those that select, cut, or move by words:
//
//	pin.submit    enter  check the code, and send it once it's whole and valid
//
// These are a number's bindings in [DefaultNumberKeyMap]. It also has the
// editing core's bindings:
//
//	number.up         up                  add a step
//	number.down       down                take away a step
//	number.big-up     shift+up, pgup      add a big step
//	number.big-down   shift+down, pgdown  take away a big step
//	number.left       left                take away a step, with Arrows
//	number.right      right               add a step, with Arrows
//	number.big-left   shift+left          take away a big step, with Arrows
//	number.big-right  shift+right         add a big step, with Arrows
//	number.submit     enter               end the edit, and send the number if it's valid
//	number.cancel     esc                 end the edit, and take it back
//
// With Arrows, the first four do nothing.
//
// # Styles
//
// [Text.Look] sets how the field is set apart from what's around it:
//
//   - [Inset], the default, is a filled well.
//   - [Boxed] is a line around the field, with the label on it.
//   - [Underline] is a line under the field.
//   - [Inline] has no frame at all.
//
// For anything else, pass a [Styles] to [Text.Styles], or a function that
// returns one to [Text.StylesFunc]. Make it from a [style.Scope] with
// [DefaultStyles], or with [StylesFor] for a [Look]. A Text and an Area use
// the same type of styles, and each uses the fields that apply to it. A PIN
// frames each of its cells in the look, and has a [PINStyles] of its own, made
// with [PINStylesFor]. A Secret has a [SecretStyles], made with
// [SecretStylesFor]. A Number has a [NumberStyles], made with
// [NumberStylesFor] for a Look and a [Stepper].
//
// [style.Scope]: https://pkg.go.dev/bloomfx.dev/bloom/style#Scope
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
// [bloom.WithWheelStep]: https://pkg.go.dev/bloomfx.dev/bloom#WithWheelStep
package input
