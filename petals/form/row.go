// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"reflect"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
)

// Control is a petal that a [Field] can hold: one that takes the keyboard focus.
// C is the petal's own type, which FocusFrom returns for chaining.
//
// The input petals are controls, as are the toggle, choice, slider, rating and button
// of the control petals, the select, multi-select, combo and tags of dropdown, and the
// date picker.
// A component of the program's own is one too if it has these methods.
//
// A form uses these other methods of a control, if it has them:
//
//   - Update, with the message and the [bloom.Frame], or with only the message
//   - Check, Err and ShowsErr, for its own validation, and Required, IsRequired,
//     SetErr and HideErr
//   - Disabled and IsDisabled, and Look with an [input.Look]
//   - OnSubmit, which the form sets, so that enter moves to the next field, or
//     that of the text input that Input returns
//   - Blur, which the form calls before it uses the values, so that the control
//     settles what's typed in it. If it had the focus, it gets it back
//   - Rebind, with a [key.Lookup], which the form calls too, so call
//     [Form.Rebind] instead
//   - Value and SetValue, or Checked and SetChecked, for [Row.Bind] and for
//     telling whether the form has changes
type Control[C any] interface {
	bloom.Child
	ID() bloom.ID
	FocusFrom(f *bloom.Focus) C
	Focus() tea.Cmd
	Focused() bool
}

// Item is a part of a form. It's what [Field], [Section], [Note] and [Content]
// return.
type Item interface{ item() }

// block is an item that isn't a field: a note or a child of the program's own.
type block struct {
	child bloom.Child
	note  string
}

func (*block) item() {}

// Note is a paragraph of muted text between the fields. It wraps.
func Note(text string) Item { return &block{note: text} }

// Content is a part of the form that the program draws itself, for example
// a preview of what's filled in. It takes the width of the form and its natural
// height.
//
// The form doesn't know about nodes in it that can be focused. Tab reaches them,
// and that's all.
func Content(child bloom.Child) Item { return &block{child: child} }

// Group is a titled part of a form, made by [Section]. In a wizard, it's a page.
type Group struct {
	title, help string
	items       []Item
	when        func() bool
}

func (*Group) item() {}

// Section groups items under a heading with a rule. With [Form.Wizard], each
// section is a page, and its title is the page's step in the header.
//
// A section inside another one is always drawn as a section.
func Section(title string, items ...Item) *Group { return &Group{title: title, items: items} }

// Help sets the text under the section's heading, or at the top of its page.
func (g *Group) Help(s string) *Group { g.help = s; return g }

// When shows the section only while fn reports true. A page that isn't shown is
// skipped, and isn't among the steps. See [Row.When].
func (g *Group) When(fn func() bool) *Group { g.when = fn; return g }

// Row is a field of a form with its label, made by [Field].
type Row struct {
	label, help string
	when        func() bool
	validate    func() error
	required    bool

	// The control, and what it can do. A function is nil if the control doesn't
	// have it.
	child      bloom.Child
	id         func() bloom.ID
	focusFrom  func(f *bloom.Focus)
	focus      func() tea.Cmd
	focused    func() bool
	update     func(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
	disable    func(on bool)
	isDisabled func() bool
	require    func(on bool)
	isRequired func() bool
	look       func(l input.Look)
	rebind     func(lk key.Lookup)
	onEnter    func(fn func() tea.Cmd)
	checkOwn   func() error // validates the control's own way, and shows its error
	ownErr     func() error
	showsOwn   func() bool
	giveErr    func(err error)
	hideErr    func()
	commit     func() tea.Cmd // settles what's typed, as a combo does once the focus leaves it
	opens      bool           // it opens a layer below itself

	accs  []accessor
	bound *binding
	last  value // as of the last sync
	base  baseline

	groups []*Group // around it, outermost first
	page   *page
	boxed  bool // drawn with a line above its value
	locked bool // disabled by the form

	// err is what the form finds wrong with the value, besides what the control
	// finds itself. A control that can draw it is given it, as a fieldError.
	err error
	// reported is an error that the program set, which lasts until the value isn't
	// reportedFor anymore.
	reported    error
	reportedFor value
	recheck     bool // something in the form changed since, so the next check drops it
	overflow    bool // the value doesn't fit the variable

	// shown is set once the value was checked, and the error then shows whether
	// or not the field has focus. Before that it shows only once the focus has
	// left since the last edit, whose focus session is editing.
	shown, edited bool
	editing       bloom.FocusSession
}

func (*Row) item() {}

// baseline is what a row started from: the value of its control, and a copy of the
// variable it's bound to, if it has one.
type baseline struct {
	value    value
	variable reflect.Value
}

// fieldError is an error that the form gives a control to draw. As a pointer, it
// can be told apart from the control's own.
type fieldError struct{ err error }

func (e *fieldError) Error() string { return e.err.Error() }
func (e *fieldError) Unwrap() error { return e.err }

// Field returns a row with control c under the given label. Leave the control's
// own label empty, unless it's part of the control, as the text beside a
// checkbox is. With an empty label here, that text stands alone:
//
//	form.Field("Name", input.NewText().Placeholder("my-service")).Bind(&svc.Name)
//	form.Field("", control.NewCheckbox("I accept the terms")).Required()
//
// The form gives the control its focus, its keys and its messages, and sets its
// OnSubmit if it has one. Don't set that yourself. The rest of the control is the
// program's.
func Field[C Control[C]](label string, c C) *Row {
	r := &Row{
		label: label, child: c, id: c.ID, focus: c.Focus, focused: c.Focused,
		focusFrom: func(f *bloom.Focus) { c.FocusFrom(f) },
		accs:      accessors(c),
		onEnter:   onSubmit(c),
	}
	var a any = c
	switch u := a.(type) {
	case interface {
		Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
	}:
		r.update = u.Update
	case interface {
		Update(msg tea.Msg) (tea.Cmd, bool)
	}:
		r.update = func(msg tea.Msg, _ *bloom.Frame) (tea.Cmd, bool) { return u.Update(msg) }
	}
	if d, ok := a.(interface{ IsDisabled() bool }); ok {
		r.isDisabled = d.IsDisabled
	}
	if d, ok := a.(interface{ Disabled(on bool) C }); ok {
		r.disable = func(on bool) { d.Disabled(on) }
	}
	if q, ok := a.(interface{ IsRequired() bool }); ok {
		r.isRequired = q.IsRequired
	}
	if q, ok := a.(interface{ Required(on bool) C }); ok {
		r.require = func(on bool) { q.Required(on) }
	}
	if l, ok := a.(interface{ Look(l input.Look) C }); ok {
		r.look = func(k input.Look) { l.Look(k) }
	}
	if b, ok := a.(interface{ Rebind(lk key.Lookup) C }); ok {
		r.rebind = func(lk key.Lookup) { b.Rebind(lk) }
	}
	if v, ok := a.(interface {
		Check() error
		Err() error
		ShowsErr() bool
	}); ok {
		r.checkOwn, r.ownErr, r.showsOwn = v.Check, v.Err, v.ShowsErr
		if e, ok := a.(interface{ SetErr(err error) C }); ok { //nolint:govet // the usual ok
			r.giveErr = func(err error) { e.SetErr(err) }
		}
	}
	if h, ok := a.(interface{ HideErr() }); ok {
		r.hideErr = h.HideErr
	}
	if b, ok := a.(interface{ Blur() tea.Cmd }); ok {
		r.commit = func() tea.Cmd {
			had := c.Focused()
			cmd := b.Blur()
			if had {
				cmd = tea.Batch(cmd, c.Focus())
			}
			return cmd
		}
	}
	if in, ok := a.(interface{ Input() *input.Text }); ok && r.onEnter == nil {
		r.onEnter = onSubmit(in.Input())
	}
	_, r.opens = a.(interface{ IsOpen() bool })
	return r
}

// Bind keeps the variable that p points to equal to the field's value: a *string
// for a text input or a combo that takes free text, a *bool for a toggle, a *T for
// a choice or a select of T, a *[]T for a multi-select of T, a *[]string for tags,
// a *datetime.Date or a *datetime.Range for a date picker, a *datetime.Time or
// a *[time.Duration] for the fields that take those.
// A number input, a slider or a rating takes a pointer to any type of number, and
// a *[2]float64 takes both ends of a slider's range. A value that nothing is picked for is the zero value.
//
// The field starts with the variable's value. If that's the zero value, the
// field keeps the one it has, and the variable gets that. So a default can be set
// in either. A value that the control can't take, such as one that isn't among its
// options, stays in the variable until the user picks another.
//
// The variable changes as the user edits, and [Form.Reset] and discarding the
// changes put it back. When the program changes the variable, call [Form.Load].
//
// Bind panics if p isn't a pointer, or if its type doesn't suit the control.
func (r *Row) Bind(p any) *Row {
	r.bound = newBinding(r.label, r.child, r.accs, p)
	return r
}

// Help sets the text under the field. The field's error takes its place.
func (r *Row) Help(s string) *Row { r.help = s; return r }

// Required marks the field as required, and gives it an error while it has no
// value. For a control without a value of its own to miss, such as a checkbox,
// it must have one other than the zero value, so the checkbox must be checked.
//
// A control that was already made required needs no call to it.
func (r *Row) Required() *Row {
	r.required = true
	if r.require != nil {
		r.require(true)
	}
	return r
}

// Validate sets fn to check the field, after the control's own checks. It has no
// argument, and reads the variables the form is bound to instead, so it can
// compare fields:
//
//	form.Field("Again", input.NewSecret()).Bind(&again).
//		Validate(func() error {
//			if again != password {
//				return errors.New("the passwords differ")
//			}
//			return nil
//		})
//
// fn runs with every message that the form gets, so it has to be quick. For a check
// that takes time, see [Form.SubmitWith].
func (r *Row) Validate(fn func() error) *Row { r.validate = fn; return r }

// When shows the field only while fn reports true, for example while another
// field has some value. A field that isn't shown isn't checked, and keeps its
// value.
func (r *Row) When(fn func() bool) *Row { r.when = fn; return r }

// Err returns what's wrong with the field's value, whether or not it shows yet.
func (r *Row) Err() error {
	if r.ownErr != nil {
		if err := r.ownErr(); err != nil {
			if _, given := err.(*fieldError); !given { //nolint:errorlint // only the form's own, as it was given
				return err
			}
		}
	}
	return r.err
}

// visible reports whether the row is shown when its page is.
func (r *Row) visible() bool {
	for _, g := range r.groups {
		if !holds(g.when) {
			return false
		}
	}
	return holds(r.when)
}

// holds calls fn, and reports true if it's nil.
func holds(fn func() bool) bool { return fn == nil || fn() }

func (r *Row) disabled() bool  { return r.isDisabled != nil && r.isDisabled() }
func (r *Row) needsIt() bool   { return r.required || r.isRequired != nil && r.isRequired() }
func (r *Row) focusable() bool { return r.visible() && !r.disabled() }

// matches reports whether target, given to [At], means this row.
func (r *Row) matches(target any) bool {
	if t, ok := target.(*Row); ok {
		return t == r
	}
	return target == any(r.child) || r.bound != nil && r.bound.ptr.Interface() == target
}

// value returns the control's value, or the zero value if it has none.
func (r *Row) value() value {
	if len(r.accs) == 0 {
		return value{}
	}
	return r.accs[0].read()
}

// rebase takes the value the control has now as the one the form starts from.
func (r *Row) rebase() {
	r.last = r.value()
	r.base = baseline{value: r.last}
	if r.bound != nil {
		r.base.variable = r.bound.copy()
	}
}

func (r *Row) store() { r.overflow = r.bound != nil && !r.bound.store() }

// dirty reports whether the value differs from the one the form started from.
func (r *Row) dirty() bool { return !r.last.equal(r.base.value) }

// reset puts back the value the form started from. It does that even if the value
// is the same, because the control can have text in it that isn't a value yet.
func (r *Row) reset() {
	if len(r.accs) > 0 {
		r.accs[0].write(r.base.value)
	}
	r.last = r.base.value
	r.store()
	if r.bound != nil {
		r.bound.ptr.Elem().Set(r.base.variable)
	}
	r.shown, r.edited, r.reported = false, false, nil
	if r.hideErr != nil {
		r.hideErr()
	}
}

// pull stores a value that the user changed. It reports whether there was one.
func (r *Row) pull(f *bloom.Focus) bool {
	v := r.value()
	if v.equal(r.last) {
		return false
	}
	r.last = v
	r.store()
	// If the focus left and came back since the last edit, the error has already
	// shown. Keep showing it.
	r.shown = r.shown || r.edited && !f.Holds(r.editing)
	r.edited, r.editing = true, f.Session()
	return true
}

// flaw returns what the form finds wrong with the value.
func (r *Row) flaw() error {
	if r.reported != nil {
		if r.last.equal(r.reportedFor) {
			return r.reported
		}
		r.reported = nil
	}
	switch {
	case r.overflow:
		return errRange
	case r.required && r.require == nil && (!r.last.ok || reflectZero(r.last.v)):
		return input.ErrRequired
	case r.validate != nil:
		return r.validate()
	}
	return nil
}

// review finds the row's error again, and gives it to the control if it shows and
// the control can draw it.
func (r *Row) review(f *bloom.Focus) {
	r.err = r.flaw()
	if r.giveErr == nil {
		return
	}
	var want error
	if r.err != nil && (r.shown || r.edited && !f.Holds(r.editing)) {
		want = r.err
	}
	own := r.ownErr()
	given, mine := own.(*fieldError) //nolint:errorlint // only the form's own, as it was given
	switch {
	case want == nil && mine:
		r.giveErr(nil)
	case want != nil && mine && given.Error() == want.Error():
		given.err = want
	case want != nil && (own == nil || mine):
		r.giveErr(&fieldError{err: want})
	}
}

// check validates the value, and shows its error from now on.
func (r *Row) check(f *bloom.Focus) error {
	r.shown = true
	if r.recheck {
		r.reported = nil
	}
	r.review(f)
	if r.checkOwn != nil {
		_ = r.checkOwn() // for the control to show its error
	}
	return r.Err()
}

// report sets an error that the program found. It shows until the value changes, or
// until the row is checked after another one changed.
func (r *Row) report(err error, f *bloom.Focus) {
	r.reported, r.reportedFor, r.recheck, r.shown = err, r.last, false, true
	r.review(f)
}

// drawsErr returns the error for the form to draw under the control. It's nil
// while the control draws one itself.
func (r *Row) drawsErr(f *bloom.Focus) error {
	if r.showsOwn != nil && r.showsOwn() {
		return nil
	}
	if r.shown || r.edited && !f.Holds(r.editing) {
		return r.err
	}
	return nil
}

// invalid reports whether an error shows, in the control or under it.
func (r *Row) invalid(f *bloom.Focus) bool {
	return r.showsOwn != nil && r.showsOwn() || r.drawsErr(f) != nil
}

// lock disables the control while the form submits, unless the program has.
func (r *Row) lock(on bool) {
	if r.disable == nil || on == r.locked || on && r.disabled() {
		return
	}
	r.locked = on
	r.disable(on)
}
