// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package input holds the petals for entering text and numbers. [Text] is
// a one-line field, [Area] is a multi-line field that grows with what's typed,
// [PIN] is a row of cells for a code, [Secret] is a field for a password or
// a token that hides what's in it, [Number] is a number that can be typed or
// stepped, [Masked] is a field typed through a template, such as a date or an IP
// address, and [Editable] is text that turns into a field in place to be edited.
// They share one editing core, [bloomfx.dev/petals/input/textedit].
//
// A field for tags, with a menu that suggests them, is in
// [bloomfx.dev/petals/control/dropdown], and one for searches, which takes filters
// such as status:open, is in [bloomfx.dev/petals/input/query]. One for messages to an
// agent or in a chat is in [bloomfx.dev/petals/input/prompt].
//
//	port := input.NewText().Label("Port").Restrict(unicode.IsDigit).Limit(5).Counter(true).
//		Validate(checkPort).FocusFrom(&m.focus)
//	msg := input.NewArea().Label("Commit message").Rows(4, 10).Limit(500).Counter(true).
//		FocusFrom(&m.focus)
//	code := input.NewPIN(6).Group(3).OnSubmit(m.verify).FocusFrom(&m.focus)
//	pass := input.NewSecret().Label("Password").OnSubmit(m.login).FocusFrom(&m.focus)
//	timeout := input.NewNumber().Min(0).Max(5000).Step(50).Suffix("ms").FocusFrom(&m.focus)
//	start := input.NewMasked(input.DateMask()).Label("Start").FocusFrom(&m.focus)
//	name := input.NewEditable().SetValue(svc.Name).SaveWith(svc.Rename).FocusFrom(&m.focus)
//
// Most of what follows describes a Text. It holds for the others too, except
// where the Text areas, Codes, Secrets, Numbers, Masked inputs and Editables
// sections say otherwise.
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
// # Marks
//
// [Text.Marks] and [Area.Marks] draw parts of the text in styles of their own as
// it's typed, such as the mentions in a message, the parts of an expression, or a
// line that's too long:
//
//	m.msg = input.NewArea().Marks(func(sc style.Scope) func(int, string) []bloom.Mark {
//		return bloom.MarkMatches(mention, sc.ToneText(style.Primary))
//	})
//
// They only change how the text looks. For a part that the caret should step over as
// one character, put in a chip (see Text areas).
//
// # History
//
// [Text.History] and [Area.History] have up and down bring back the values
// submitted before, as in a shell. Down past the newest brings back the text
// that wasn't submitted yet. The [History] belongs to the program, which can
// save it, or give it to several inputs:
//
//	m.history = input.NewHistory(saved...).Limit(500)
//	m.search = input.NewText().History(m.history).FocusFrom(&m.focus)
//
//	case input.SubmitMsg:
//		m.search.SetValue("")
//		return m, save(m.history.Values())
//
// In an Area, up does so only from the first row, and down only from the last,
// so they still move the caret in a text of several rows.
//
// Only a Text and an Area have a history.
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
// With [Area.FoldPastes], a long paste becomes a chip, a label such as
// "Pasted text · 48 lines" that the caret steps over as if it were one
// character. The value has the text it stands for, and ctrl+o turns it back into
// text. [Area.InsertChip] puts in a chip of the program's own, for example for
// a mention or an attached file, with data attached:
//
//	m.msg = input.NewArea().FoldPastes(10, 1000).FocusFrom(&m.focus)
//
//	case attachedMsg:
//		cmd, _ := m.msg.InsertChip(textedit.Chip{Label: msg.File.Name, Data: msg.File}, m.ui.Frame())
//	case input.SubmitMsg:
//		for _, c := range m.msg.Editor().Chips() {
//			// c.Data is the file
//		}
//
// A Text has [Text.InsertChip] too. Only an Area folds pastes.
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
// # Masked inputs
//
// A [Masked] is made from a [Mask]: segments to fill in, such as the year,
// month and day of a date, and the literal text around them. Its value is
// always whole, or empty while part of it is missing.
//
// These make masks for common values:
//
//	DateMask      2026-11-28
//	TimeMask      14:30, 02:30 PM, 28 Nov 2026, or any other layout of the time package
//	DurationMask  1h30m00s
//	IPv4Mask      10.0.4.12
//	IPv4PortMask  10.0.4.12:8080
//	CIDRMask      10.0.0.0/24
//	MACMask       3c:22:fb:00:1a:2b
//	HexColorMask  #ff6f91
//
// [Template] makes one from a string, which is enough for a phone number, as
// "(999) 999-9999", or for a card number or a license key. The fields of
// a [Segment] set its placeholder, range and default, and how it steps.
//
// Keys go to one segment at a time, which is highlighted. The first character
// typed replaces its text. The caret skips the literal text: it moves on once
// a segment is full, or when a separator is typed. Up, down and the wheel step
// a number, within its range. A number out of range shows its error as soon
// as it's typed.
//
// A segment can also hold one of a list of Choices, such as AM or PM, or the
// name of a month. Up and down go through them. Typing the start of one is
// enough: "n" puts in Nov, and "ju" waits for an "n" or an "l".
//
// [Masked.Stepper] adds buttons to the field that step the segment too.
//
// Pasted text is rewritten to fit the mask, so 2026/11/28 and 20261128 are
// both put in a date as 2026-11-28. Text that doesn't fit is ignored.
//
// A Masked notices that the focus has left it in [Masked.Update], so pass it
// every message even while it isn't focused. It then finishes the segment
// that was being typed, for example 3 as 03.
//
// # Editables
//
// An [Editable] looks like plain text, for example a title or a value in a list
// of settings. A pencil shows after it under the pointer, or while it has the
// focus. Enter, f2, a double click or a click on the pencil starts an edit, and
// so does [Editable.Edit]. The text then turns into a field in the same place,
// with the keys that end the edit after it.
//
// [Editable.Cue] sets how the text shows that it can be edited:
//
//   - [PencilOnHover], the default, shows the pencil only when it's needed.
//   - [Pencil] shows it all the time.
//   - [Underlined] puts a dotted line under the text, and has no pencil.
//
// Enter ends the edit and sends a [SubmitMsg] if the value changed. Esc ends it
// and leaves the value as it was. If the new value isn't valid, the field stays
// open and the error shows beside it, or under it if there's no room.
// [Editable.Value] is the old value until the edit ends.
//
// If the focus leaves during an edit, the new value is taken as with enter. One
// that isn't valid stays in the open field, and the edit goes on once the focus
// is back. [Editable.CancelOnLeave] cancels the edit instead.
//
// [Editable.SaveWith] saves a new value in the background. A spinner shows
// while it does, then "saved" for a moment, and the [SubmitMsg] comes once it's
// saved. If saving fails, the field opens again with what was typed and the
// error, and enter tries again. A program that saves with its own messages
// calls [Editable.Saving] and [Editable.SaveDone] instead:
//
//	case input.SubmitMsg:
//		return m, tea.Batch(m.name.Saving(), m.rename(msg.Value))
//	case renamedMsg:
//		return m, m.name.SaveDone(msg.err)
//
// An Editable needs every message in [Editable.Update], after the Root has
// handled it. That's how it finds out that the focus has left, and it has
// a spinner to move. It sends no [ChangeMsg], and has no counter, clear button
// or suggestions.
//
// # Validation
//
// [Text.Validate] and [Text.Required] check the value as it changes. The
// error doesn't show at once, so nothing turns red while the first
// characters are typed. It first shows when the focus leaves after an edit,
// when the value is submitted, or when [Text.Check] is called. From then on,
// it's kept up to date as the value changes. [Text.HideErr] hides it again, to
// start over.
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
//	input.older   up     go back through the history, if the input has one
//	input.newer   down   go forward through it, and then to the text not submitted
//
// These are an area's bindings in [DefaultAreaKeyMap]. It also has the
// editing core's bindings, where enter starts a line (textedit.newline):
//
//	area.submit   alt+enter, ctrl+enter  check the value, and send it once it's valid
//	area.older    up                     go back through the history, on the first row
//	area.newer    down                   go forward through it, on the last row
//
// These are a masked input's bindings in [DefaultMaskedKeyMap]. It also has
// those of the editing core's bindings that make sense for segments (see
// [MaskedKeyMap]). Left and right move by a segment:
//
//	masked.up        up                  add 1 to the segment's number, or go to its next choice
//	masked.down      down                take 1 away, or go to the previous choice
//	masked.big-up    shift+up, pgup      add 10
//	masked.big-down  shift+down, pgdown  take 10 away
//	masked.submit    enter               check the value, and send it once it's valid
//	masked.clear     esc                 empty a clearable input, while a segment is filled in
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
// These are an editable's bindings in [DefaultEditableKeyMap]. During an edit,
// it also has the editing core's bindings:
//
//	editable.start   enter, f2  start an edit
//	editable.submit  enter      end the edit, and take the new value if it's valid
//	editable.cancel  esc        end the edit, and leave the value as it was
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
// [DefaultStyles], or with [StylesFor] for a [Look]. A Text, an Area and
// a Masked use the same type of styles, and each uses the fields that apply to
// it. A PIN frames each of its cells in the look, and has a [PINStyles] of its
// own, made with [PINStylesFor]. A Secret has a [SecretStyles], made with
// [SecretStylesFor]. A Number has a [NumberStyles], made with
// [NumberStylesFor] for a Look and a [Stepper]. An Editable is in the look only
// during an edit, and has an [EditableStyles], made with [EditableStylesFor] for
// a Look and a [Cue].
//
// [style.Scope]: https://pkg.go.dev/bloomfx.dev/bloom/style#Scope
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
// [bloom.WithWheelStep]: https://pkg.go.dev/bloomfx.dev/bloom#WithWheelStep
package input
