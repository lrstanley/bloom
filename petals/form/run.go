// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"slices"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// menuRoom is how many rows [Form.Run] keeps under a form with a control that
// opens a menu, for the menu to open in.
const menuRoom = 8

// Run shows the form in the terminal, below what's already there, until it's
// submitted or left. It's for a command that asks a few questions and goes on, and
// has no other interface:
//
//	name := "my-service"
//	err := form.New(
//		form.Field("Name", input.NewText()).Bind(&name).Required(),
//	).Run()
//	if errors.Is(err, form.ErrCanceled) {
//		os.Exit(1)
//	}
//
// It returns [ErrCanceled] if the user leaves the form, which ctrl+c does without
// asking, and the program's error if it can't run. The functions of
// [Form.OnSubmit] and [Form.OnCancel] still run first.
//
// The form is drawn in the terminal's own colors, and takes no mouse, because the
// terminal doesn't say where on the screen the form is. A program that wants more
// can place the form in a layout of its own.
func (m *Form) Run(opts ...tea.ProgramOption) error {
	r := newRunner(m)
	if _, err := tea.NewProgram(r, opts...).Run(); err != nil {
		return err
	}
	if !r.submitted {
		return ErrCanceled
	}
	return nil
}

// runner is the program of [Form.Run].
type runner struct {
	ui              *bloom.Root
	focus           bloom.Focus
	form            *Form
	w, h            int
	ctx             bloom.Context // of the last layout, to measure with
	over, submitted bool
}

func newRunner(m *Form) *runner {
	r := &runner{form: m}
	r.ui = bloom.New(bloom.WithFocus(&r.focus))
	onSubmit, onCancel := m.onSubmit, m.onCancel
	m.FocusFrom(&r.focus)
	m.OnSubmit(func() tea.Cmd { r.submitted = true; return r.end(onSubmit) })
	m.OnCancel(func() tea.Cmd { return r.end(onCancel) })
	return r
}

// end runs fn, and then quits.
func (r *runner) end(fn func() tea.Cmd) tea.Cmd {
	r.over = true
	if fn == nil {
		return tea.Quit
	}
	return tea.Sequence(fn(), tea.Quit)
}

func (r *runner) Init() tea.Cmd { return tea.Batch(r.ui.Init(), r.form.Focus()) }

func (r *runner) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		r.w, r.h = msg.Width, msg.Height
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			r.over = true
			return r, tea.Quit
		}
	}
	cmd := r.ui.Update(msg)
	next, _ := r.form.Update(msg, r.ui.Frame())
	return r, tea.Batch(cmd, next)
}

func (r *runner) View() tea.View {
	if r.over || r.w == 0 || r.h == 0 {
		return tea.NewView("") // leaves nothing behind
	}
	h := r.ctx.Measure(r.w, 0, r.form).H
	if slices.ContainsFunc(r.form.page.rows, func(row *Row) bool { return row.c.IsOpen != nil && row.visible() }) {
		h += menuRoom
	}

	v := r.ui.ViewSize(r.w, min(h, r.h), bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		r.ctx = ctx
		return bloom.Column(bloom.Auto(r.form))
	}))
	v.MouseMode = tea.MouseModeNone
	return v
}
