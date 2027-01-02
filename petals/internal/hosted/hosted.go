// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package hosted finds out what a petal that takes input can do, so that
// another petal can hold it among others of any kind, as a form holds its fields.
// It also ties the value of such a petal to a variable.
package hosted

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/textedit"
	tea "charm.land/bubbletea/v2"
)

// Petal is what every petal that takes input has.
type Petal interface {
	bloom.Child
	ID() bloom.ID
	Focus() tea.Cmd
	Focused() bool
}

// Control is a petal that takes input, and what it can do. A function is nil if the
// petal doesn't have it. Make one with [New].
type Control struct {
	Child   bloom.Child
	ID      func() bloom.ID
	Focus   func() tea.Cmd
	Focused func() bool

	Update    func(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
	HandleKey func(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool)

	Disable    func(on bool)
	IsDisabled func() bool
	Require    func(on bool)
	IsRequired func() bool
	Look       func(l input.Look)
	Rebind     func(lk key.Lookup)

	Check   func() error // validates the petal's own way, and shows its error
	Err     func() error
	Shows   func() bool // whether it draws its error now
	SetErr  func(err error)
	HideErr func()

	Blur     func() tea.Cmd          // takes the focus, and settles what's typed if the petal does that
	Settles  bool                    // Blur has a command, because what's typed can become the value then
	OnSubmit func(fn func() tea.Cmd) // sets what runs as enter submits the value
	Flip     func() tea.Cmd          // flips a toggle
	StepBy   func(n int) tea.Cmd     // steps a number, or through options
	Press    func() tea.Cmd          // presses a button
	Open     func() tea.Cmd          // opens what it has below itself
	IsOpen   func() bool             // whether that's open
	Types    bool                    // its value is typed
	Fills    bool                    // it takes all the width there is
	Picks    func() int              // returns how many options it picks one of
	accs     []Accessor
}

// New returns what c can do. C is the petal's own type, which its setters return for
// chaining.
func New[C Petal](c C) *Control {
	h := &Control{
		Child: c, ID: c.ID, Focus: c.Focus, Focused: c.Focused,
		accs:     accessors(c),
		OnSubmit: onSubmit(c),
	}
	var a any = c
	h.input(a)
	h.acts(a)
	h.Picks = picks(a)
	_, long := a.(interface{ Length(cells int) C }) // as a slider has
	h.Fills = long || h.Types && h.StepBy == nil
	if d, ok := a.(interface{ IsDisabled() bool }); ok {
		h.IsDisabled = d.IsDisabled
	}
	if d, ok := a.(interface{ Disabled(on bool) C }); ok {
		h.Disable = func(on bool) { d.Disabled(on) }
	}
	if q, ok := a.(interface{ IsRequired() bool }); ok {
		h.IsRequired = q.IsRequired
	}
	if q, ok := a.(interface{ Required(on bool) C }); ok {
		h.Require = func(on bool) { q.Required(on) }
	}
	if l, ok := a.(interface{ Look(l input.Look) C }); ok {
		h.Look = func(k input.Look) { l.Look(k) }
	}
	if b, ok := a.(interface{ Rebind(lk key.Lookup) C }); ok {
		h.Rebind = func(lk key.Lookup) { b.Rebind(lk) }
	}
	if v, ok := a.(interface {
		Check() error
		Err() error
		ShowsErr() bool
	}); ok {
		h.Check, h.Err, h.Shows = v.Check, v.Err, v.ShowsErr
		if e, ok := a.(interface{ SetErr(err error) C }); ok { //nolint:govet // the usual ok
			h.SetErr = func(err error) { e.SetErr(err) }
		}
	}
	if e, ok := a.(interface{ HideErr() }); ok {
		h.HideErr = e.HideErr
	}
	return h
}

// input finds how c takes messages and keys, and how what's typed in it is settled.
func (h *Control) input(c any) {
	switch u := c.(type) {
	case interface {
		Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
	}:
		h.Update = u.Update
	case interface {
		Update(msg tea.Msg) (tea.Cmd, bool)
	}:
		h.Update = func(msg tea.Msg, _ *bloom.Frame) (tea.Cmd, bool) { return u.Update(msg) }
	}
	switch u := c.(type) {
	case interface {
		HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool)
	}:
		h.HandleKey = u.HandleKey
	case interface {
		HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool)
	}:
		h.HandleKey = func(k tea.KeyPressMsg, _ *bloom.Frame) (tea.Cmd, bool) { return u.HandleKey(k) }
	}
	switch b := c.(type) {
	case interface{ Blur() tea.Cmd }:
		h.Blur, h.Settles = b.Blur, true
	case interface{ Blur() }:
		h.Blur = func() tea.Cmd { b.Blur(); return nil }
	}
	in, ok := c.(interface{ Input() *input.Text })
	if ok && h.OnSubmit == nil {
		h.OnSubmit = onSubmit(in.Input())
	}
	_, edits := c.(interface{ Editor() *textedit.Model })
	h.Types = ok || edits
}

// acts finds what a key that isn't typed can do to c.
func (h *Control) acts(c any) {
	if t, ok := c.(interface{ Flip() tea.Cmd }); ok {
		h.Flip = t.Flip
	}
	if s, ok := c.(interface{ StepBy(n int) tea.Cmd }); ok {
		h.StepBy = s.StepBy
	}
	if b, ok := c.(interface{ Press() tea.Cmd }); ok {
		h.Press = b.Press
	}
	if o, ok := c.(interface{ IsOpen() bool }); ok {
		h.IsOpen = o.IsOpen
	}
	if o, ok := c.(interface{ Open() tea.Cmd }); ok {
		h.Open = o.Open
	}
}

// HasValue reports whether the petal has a value.
func (h *Control) HasValue() bool { return len(h.accs) > 0 }

// Value returns the petal's value, or the zero Value if it has none.
func (h *Control) Value() Value {
	if len(h.accs) == 0 {
		return Value{}
	}
	return h.accs[0].Read()
}

// SetValue sets the petal's value to v, which Value returned. It reports whether the
// petal took it.
func (h *Control) SetValue(v Value) bool { return len(h.accs) > 0 && h.accs[0].Write(v) }
