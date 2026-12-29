// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"errors"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// atError is an error of one field; see [At].
type atError struct {
	target any
	err    error
}

func (e *atError) Error() string { return e.err.Error() }
func (e *atError) Unwrap() error { return e.err }

// At returns err as an error of one field, for [Form.Validate], [Form.SubmitWith]
// and [Form.SetErr]. The target is the pointer that the field is bound to, the
// field's control, or its [Row]. It's for more than one field if several are
// joined with [errors.Join].
//
// At returns nil if err is nil.
func At(target any, err error) error {
	if err == nil {
		return nil
	}
	return &atError{target: target, err: err}
}

// submittedMsg is the end of the function given to SubmitWith.
type submittedMsg struct {
	form *Form
	err  error
}

// current returns the row with the focus, or nil.
func (m *Form) current() *Row {
	for _, r := range m.page.rows {
		if r.focused() {
			return r
		}
	}
	return nil
}

func (m *Form) focusRow(r *Row) tea.Cmd {
	m.follow = true
	return r.focus()
}

// advance checks the field with focus, and moves on to the next one. After the
// last it goes to the next page, or submits.
func (m *Form) advance() tea.Cmd {
	cmd := m.commit()
	r := m.current()
	if r == nil {
		return cmd
	}
	if r.check(m.focus) != nil {
		m.follow = true
		return cmd
	}
	rows := m.page.rows
	for _, next := range rows[slices.Index(rows, r)+1:] {
		if next.focusable() {
			return tea.Batch(cmd, m.focusRow(next))
		}
	}
	return tea.Batch(cmd, m.forward())
}

// forward goes to the next page, or submits from the last one.
func (m *Form) forward() tea.Cmd {
	if m.isLast() {
		return m.Submit()
	}
	return m.Next()
}

func (m *Form) isLast() bool {
	pages := m.shownPages()
	return m.page == pages[len(pages)-1]
}

// checkPage checks the fields of p, and shows their errors. It returns the first
// one that has one.
func (m *Form) checkPage(p *page) *Row {
	p.tried = true
	var first *Row
	for _, r := range p.rows {
		if r.visible() && !r.disabled() && r.check(m.focus) != nil && first == nil {
			first = r
		}
	}
	return first
}

// Next goes to the next page of a wizard, if this one is valid. Otherwise it shows
// what isn't, and focuses the first field that has an error.
func (m *Form) Next() tea.Cmd { return m.step(1) }

// Back goes to the page of a wizard before this one. Its fields don't have to be
// valid for that.
func (m *Form) Back() tea.Cmd { return m.step(-1) }

// step goes d pages on from the one shown.
func (m *Form) step(d int) tea.Cmd {
	if m.busy {
		return nil
	}
	cmd := m.commit() // first, because it can hide or show a page before this one
	return tea.Batch(cmd, m.goTo(m.Page()+d))
}

// goTo goes to page i, or to the first page before it that isn't valid.
func (m *Form) goTo(i int) tea.Cmd {
	if m.busy {
		return nil
	}
	cmd := m.commit() // first, because which pages are shown can depend on it
	pages, at := m.shownPages(), m.Page()
	if i < 0 || i >= len(pages) || i == at {
		return cmd
	}
	if i > at {
		for _, p := range pages[at:i] {
			if r := m.checkPage(p); r != nil {
				return tea.Batch(cmd, m.show(r))
			}
		}
	}
	return tea.Batch(cmd, m.turn(pages[i]), m.Focus())
}

// show turns to the page of r, and focuses it.
func (m *Form) show(r *Row) tea.Cmd {
	cmd := m.turn(r.page)
	return tea.Batch(cmd, m.focusRow(r))
}

// turn makes p the page that's shown. The caller moves the focus.
func (m *Form) turn(p *page) tea.Cmd {
	if p == m.page {
		return nil
	}
	pages := m.shownPages()
	m.from = bloom.Right
	if slices.Index(pages, p) < slices.Index(pages, m.page) {
		m.from = bloom.Left
	}
	st := m.styles.Get()
	steps := m.steps(&st) // on the page before
	m.page, m.top, m.turned = p, 0, m.now()
	return tea.Batch(steps.Go(m.Page()), redraw.Frames(st.Stepper.Fill.Duration, st.Page.Duration))
}

// Submit checks every field, and submits the form if they're all valid. Otherwise
// it shows what isn't, and focuses the first field that has an error.
func (m *Form) Submit() tea.Cmd {
	if m.busy {
		return nil
	}
	cmd := m.commit()
	m.err, m.asking, m.sent = nil, false, nil
	for _, r := range m.rows {
		r.recheck = true // what checked the values last time does so again
	}
	var first *Row
	for _, p := range m.shownPages() {
		if r := m.checkPage(p); r != nil && first == nil {
			first = r
		}
	}
	if first != nil {
		return tea.Batch(cmd, m.show(first))
	}
	if m.validate != nil {
		if err := m.validate(); err != nil {
			return tea.Batch(cmd, m.SetErr(err))
		}
	}
	if m.submit == nil {
		return tea.Batch(cmd, m.submitted())
	}
	m.busy = true
	m.back = m.focus.Current()
	m.lock(true)
	fn, msg := m.submit, submittedMsg{form: m}
	return tea.Batch(cmd, m.buttons.submit.SetLoading(true), func() tea.Msg {
		msg.err = fn()
		return msg
	})
}

// lock disables the fields while the form submits, and the buttons that leave the
// page. The focus stays on the submit button in the meantime.
func (m *Form) lock(on bool) {
	if on && m.Focused() {
		m.buttons.submit.Focus()
	}
	for _, r := range m.rows {
		r.lock(on)
	}
	m.buttons.cancel.Disabled(on)
	m.buttons.back.Disabled(on)
}

// submitted reports a form that was submitted. Its values are now those that it
// starts from.
func (m *Form) submitted() tea.Cmd {
	sent := make([]baseline, len(m.rows))
	for i, r := range m.rows {
		sent[i] = r.base
	}
	m.rebase()
	m.sent = sent
	if m.onSubmit != nil {
		return m.onSubmit()
	}
	msg := SubmitMsg{ID: m.id}
	return func() tea.Msg { return msg }
}

func (m *Form) rebase() {
	for _, r := range m.rows {
		r.rebase()
	}
	m.sent = nil
}

// done ends a submit that ran the function of SubmitWith.
func (m *Form) done(err error) tea.Cmd {
	m.busy = false
	cmd := m.buttons.submit.SetLoading(false)
	m.lock(false)
	if m.buttons.submit.Focused() && m.back != "" {
		m.focus.Set(m.back)
	}
	m.back = ""
	if err != nil {
		return tea.Batch(cmd, m.SetErr(err))
	}
	return tea.Batch(cmd, m.submitted())
}

// SetErr shows err in the form. An error from [At] shows at its field until its
// value changes, or until the form checks the field again after another change, and
// focuses it. Any other shows above the buttons until the form
// is submitted again, or until SetErr(nil).
//
// Use it if the program submits the form with its own messages. With
// [Form.SubmitWith], the form does this itself.
func (m *Form) SetErr(err error) tea.Cmd {
	if err != nil && m.sent != nil {
		// What was submitted wasn't taken, so it's still a change.
		for i, r := range m.rows {
			r.base = m.sent[i]
		}
		m.sent = nil
	}
	var first *Row
	var rest []error
	for _, e := range split(err) {
		var at *atError
		if !errors.As(e, &at) {
			rest = append(rest, e)
			continue
		}
		i := slices.IndexFunc(m.rows, func(r *Row) bool { return r.matches(at.target) })
		if i < 0 || !m.rows[i].visible() || !m.rows[i].page.visible() {
			rest = append(rest, e) // so that it isn't lost
			continue
		}
		m.rows[i].report(at.err, m.focus)
		m.rows[i].page.tried = true
		if first == nil || i < slices.Index(m.rows, first) {
			first = m.rows[i]
		}
	}
	m.err = errors.Join(rest...)
	if len(rest) == 1 {
		m.err = rest[0]
	}
	if first == nil {
		return nil
	}
	return m.show(first)
}

// split returns the errors that err joins.
func split(err error) []error {
	if err == nil {
		return nil
	}
	if j, ok := err.(interface{ Unwrap() []error }); ok { //nolint:errorlint // only the outermost, which is taken apart
		var out []error
		for _, e := range j.Unwrap() {
			out = append(out, split(e)...)
		}
		return out
	}
	return []error{err}
}

// Cancel leaves the form as the cancel button does. If it has changes, it asks
// whether to discard them first (see [Form.ConfirmDiscard]).
func (m *Form) Cancel() tea.Cmd {
	if m.busy {
		return nil
	}
	settled := m.commit()
	switch {
	case m.asking:
		return tea.Batch(settled, m.keep())
	case m.Dirty() && m.confirm:
		m.asking, m.back = true, m.focus.Current()
		if m.buttons.cancel.Focused() && m.last != nil && m.last.page == m.page {
			m.back = m.last.id() // a click on the button took the focus from there
		}
		cmd := m.buttons.keep.Focus()
		m.seen = m.focus.Session()
		return tea.Batch(settled, cmd)
	}
	return tea.Batch(settled, m.discard())
}

// keep goes back to editing.
func (m *Form) keep() tea.Cmd {
	if m.asking {
		m.asking = false
		m.focus.Set(m.back)
	}
	return nil
}

// discard puts back the values and leaves the form.
func (m *Form) discard() tea.Cmd {
	m.keep()
	m.Reset()
	if m.onCancel != nil {
		return m.onCancel()
	}
	msg := CancelMsg{ID: m.id}
	return func() tea.Msg { return msg }
}

// Reset puts back the values that the form started from, in the fields and in the
// variables they're bound to, hides the fields' errors, and shows the first page.
func (m *Form) Reset() *Form {
	for _, r := range m.rows {
		r.reset()
	}
	for _, p := range m.pages {
		p.tried = false
	}
	m.err = nil
	had := m.Focused()
	if first := m.shownPages()[0]; m.page != first {
		m.page, m.top = first, 0
		if had {
			m.Focus()
		}
	}
	m.review()
	return m
}

// Load gives the fields the values of the variables they're bound to, after the
// program changed those. The values the fields have then are those that the form
// starts from, for [Form.Dirty] and [Form.Reset]. That goes for fields that aren't
// bound too, so call it after setting the value of a control.
func (m *Form) Load() *Form {
	for _, r := range m.rows {
		r.overflow = false
		if r.bound != nil && r.bound.load() {
			r.store() // the control can have changed it, for example to fit its bounds
		}
	}
	m.rebase()
	m.review()
	return m
}

// sync takes in what the user changed since it last ran: it stores the values in
// the variables they're bound to, and checks the fields again.
func (m *Form) sync() {
	pulled := false
	for _, r := range m.rows {
		pulled = r.pull(m.focus) || pulled
	}
	if pulled {
		m.sent = nil
		for _, r := range m.rows {
			r.recheck = true
		}
	}
	m.review()
}

// commit has the controls settle what's typed in them, and takes that in. It comes
// before anything that uses the values, because a combo otherwise settles only
// after the focus has left it.
func (m *Form) commit() tea.Cmd {
	var cmds []tea.Cmd
	for _, r := range m.rows {
		if r.commit != nil {
			cmds = append(cmds, r.commit())
		}
	}
	m.sync()
	return tea.Batch(cmds...)
}

func (m *Form) review() {
	for _, r := range m.rows {
		r.review(m.focus)
	}
}

// Update handles a message, and reports whether it used msg. f is the frame on
// screen. Pass it every message, after [bloom.Root.Update] has handled it, so that
// the form sees what changed and where the focus went:
//
//	cmd := m.ui.Update(msg)
//	next, _ := m.form.Update(msg, m.ui.Frame())
//	return m, tea.Batch(cmd, next)
//
// It passes the message to the form's controls. It ignores key presses, which
// reach the controls and the form through Root.Update.
func (m *Form) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	var cmds []tea.Cmd
	used := false
	if msg, ok := msg.(submittedMsg); ok && msg.form == m {
		cmds = append(cmds, m.done(msg.err))
		used = true
	}
	for _, r := range m.rows {
		if r.update == nil {
			continue
		}
		cmd, took := r.update(msg, f)
		cmds, used = append(cmds, cmd), used || took
	}
	for _, b := range m.allButtons() {
		cmd, took := b.Update(msg)
		cmds, used = append(cmds, cmd), used || took
	}
	if m.follow {
		m.settle(f)
	}
	m.sync()
	if _, ok := msg.(tea.KeyPressMsg); ok && m.current() != nil {
		m.follow = true
	}
	cmds = append(cmds, m.moved())
	return tea.Batch(cmds...), used
}

// moved handles a focus that moved since the last Update.
func (m *Form) moved() tea.Cmd {
	var cmd tea.Cmd
	if !m.focus.Holds(m.seen) {
		if r := m.current(); r != nil {
			m.follow, m.last = true, r
		}
		if m.asking && !m.buttons.keep.Focused() && !m.buttons.discard.Focused() {
			m.asking = false // the user went on editing
		}
	}
	// A field can be hidden by what another one was changed to, or its page by the
	// program. The focus then goes to the next field.
	for i, r := range m.page.rows {
		if !r.focused() || r.visible() {
			continue
		}
		next := slices.IndexFunc(m.page.rows[i:], (*Row).focusable)
		if next < 0 {
			cmd = m.Focus()
		} else {
			cmd = m.focusRow(m.page.rows[i+next])
		}
		break
	}
	if !slices.Contains(m.shownPages(), m.page) {
		had := m.Focused()
		m.page, m.top = m.shownPages()[0], 0
		if had {
			cmd = tea.Batch(cmd, m.Focus())
		}
	}
	m.seen = m.focus.Session()
	return cmd
}
