// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package form holds the petal for filling in several values at once. A [Form] is
// a list of labeled fields with buttons under them. Its fields hold the other
// petals, such as text inputs, selects and switches, and keep the program's
// variables equal to what's in them:
//
//	m.form = form.New(
//		form.Field("Name", input.NewText()).Bind(&m.svc.Name).Required(),
//		form.Field("Region", dropdown.New(regions...)).Bind(&m.svc.Region),
//		form.Field("Public", control.NewSwitch("")).Bind(&m.svc.Public),
//	).Title("New service").SubmitLabel("Create").FocusFrom(&m.focus)
//
// Place it in a layout like any other child, and pass it every message after the
// Root has handled it:
//
//	cmd := m.ui.Update(msg)
//	next, _ := m.form.Update(msg, m.ui.Frame())
//
// The form then sends a [SubmitMsg] once every field is valid and the user
// submits, or a [CancelMsg] if the user leaves. [Form.OnSubmit] and
// [Form.OnCancel] replace those messages with functions.
//
// A command that only asks a few questions needs no model at all. [Form.Run]
// shows the form in the terminal, and returns when it's done.
//
// # Fields
//
// [Field] puts a label on a control. The control is made and set up by its own
// package, and the form gives it its focus, its keys and its messages. A component
// of the program's own can be a field too (see [Control]).
//
// [Row.Bind] ties the field to a variable, whose type has to suit the control.
// The variable changes as the user edits, so other fields can depend on it:
//
//	form.Field("Domain", input.NewText()).Bind(&m.svc.Domain).
//		When(func() bool { return m.svc.Public })
//
// If the program changes the variables, for example to edit something else in the
// same form, call [Form.Load].
//
// [Section] groups fields under a heading. [Note] and [Content] put text, or
// anything else, between them.
//
// # Errors
//
// A field is checked by its control, then by [Row.Required], and then by the
// function given to [Row.Validate]. Its error takes the place of its help text. It
// shows only once the user has been at the field and left it, or has tried to go
// on, and it goes away as soon as the value is right.
//
// Submitting shows the errors of every field, and focuses the first that has one.
// After that, [Form.Validate] checks the form as a whole, and [Form.SubmitWith]
// does the work, such as a request to a server, while the button shows a spinner.
// Both can put their error at a field with [At]:
//
//	form.At(&m.svc.Name, errors.New("already taken"))
//
// Other errors show above the buttons.
//
// # Leaving
//
// Once a value differs from the one the form started from, a mark shows after the
// title, and leaving asks whether to discard the changes first. The question takes
// the place of the buttons. [Form.ConfirmDiscard] turns it off.
//
// Leaving puts the values back, in the variables too.
//
// # Wizards
//
// [Form.Wizard] shows one top-level section at a time, with a header of steps:
//
//	✓ Basics ━━━━ ◉ Network ──── ○ Rollout
//
// A page has to be valid before the next one shows. Going back is always possible,
// with a key, the button, or a click on a step. A section with [Group.When] can be
// skipped. The same form works both ways, so a program can offer it as a wizard
// at first and as a single page later. The steps are a [nav.Stepper], whose styles
// are in [Styles].
//
// # Looks
//
// The labels are in a column beside the fields, and move above them where that
// would leave too little room. [Form.Labels] fixes them in one place. [Form.Look]
// sets the look of all the inputs, and [Form.Framed] draws a box around the form.
//
// A form takes the height it needs. In less, the fields scroll to keep the one
// with focus in view, and the title and the buttons stay where they are.
//
// # Keys
//
// Tab and shift+tab move through the fields and then the buttons, in the order
// they're in on the screen. The focused control gets a key first, so enter opens
// a closed select, and adds a line in a text area.
//
// These are the bindings in [DefaultKeyMap], by ID:
//
//	form.advance     enter    check the field, and go to the next one
//	form.submit      ctrl+s   submit, or go to the next page of a wizard
//	form.next-page   pgdown   the next page of a wizard
//	form.prev-page   pgup     the page before
//	form.cancel      esc      leave the form, or go back to editing
//	form.discard     d        discard the changes, when asked
package form
