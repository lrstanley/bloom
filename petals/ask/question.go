// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"context"
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
)

// Option is one of the options of a select or a multi-select.
type Option[T comparable] struct {
	// Value is the answer if the option is picked.
	Value T
	// Label names the option. If it's empty, the value is printed. Detail says more
	// about it, beside the label.
	Label, Detail string
	// Disabled shows the option but keeps it from being picked. Why says why, in place
	// of the detail.
	Disabled bool
	Why      string
}

// Options returns an option for each of values, named by printing it.
func Options[T comparable](values ...T) []Option[T] {
	out := make([]Option[T], len(values))
	for i, v := range values {
		out[i].Value = v
	}
	return out
}

func (o Option[T]) name() string {
	if o.Label != "" {
		return o.Label
	}
	return fmt.Sprint(o.Value)
}

// Question is a question whose answer has type T. Make one with a method of a
// [Session], such as [Session.Text], and ask it with [Question.Ask].
type Question[T any] struct {
	s           *Session
	label, help string
	placeholder string
	required    bool
	rows        int
	def         *T
	check       []func(T) error         // how a kind of question checks an answer, then how the program does
	describe    func(*Styles, T) string // returns what stays on the screen for an answer
	blank       func(T) bool            // reports whether an answer is left empty, or nil if it can't be
	make        func(q *Question[T], st *Styles) answerer[T]
}

// Text returns a question that's answered by typing a line of text.
func (s *Session) Text(label string) *Question[string] {
	return &Question[string]{
		s: s, label: label,
		describe: func(_ *Styles, v string) string { return v },
		blank:    func(v string) bool { return v == "" },
		make:     newText,
	}
}

// Password returns a question that's answered with a line of text that doesn't show.
// What stays on the screen doesn't tell how long it is.
func (s *Session) Password(label string) *Question[string] {
	return &Question[string]{
		s: s, label: label,
		describe: func(st *Styles, v string) string {
			if v == "" {
				return ""
			}
			return st.Mask
		},
		blank: func(v string) bool { return v == "" },
		make:  newSecret,
	}
}

// Confirm returns a question that's answered with yes or no. It starts at the default,
// or at no. The y and n keys answer it at once, but not as part of pasted text.
func (s *Session) Confirm(label string) *Question[bool] {
	return &Question[bool]{
		s: s, label: label,
		describe: func(st *Styles, v bool) string {
			if v {
				return st.Yes
			}
			return st.No
		},
		make: newConfirm,
	}
}

// Select returns a question that's answered by picking one of the options. Typing /
// filters them if there are more than fit.
func (s *Session) Select[T comparable](label string, opts ...Option[T]) *Question[T] {
	return &Question[T]{
		s: s, label: label,
		check:    []func(T) error{func(v T) error { return offered(opts, v) }},
		describe: func(_ *Styles, v T) string { return named(opts, v) },
		make:     func(q *Question[T], _ *Styles) answerer[T] { return newSelect(q, opts) },
	}
}

// MultiSelect returns a question that's answered by marking any number of the options.
// The answer is in the order of the options.
func (s *Session) MultiSelect[T comparable](label string, opts ...Option[T]) *Question[[]T] {
	return &Question[[]T]{
		s: s, label: label,
		check: []func([]T) error{func(vs []T) error {
			for _, v := range vs {
				if err := offered(opts, v); err != nil {
					return err
				}
			}
			return nil
		}},
		describe: func(st *Styles, vs []T) string {
			if len(vs) == 0 {
				return st.None
			}
			names := make([]string, len(vs))
			for i, v := range vs {
				names[i] = named(opts, v)
			}
			return strings.Join(names, ", ")
		},
		blank: func(vs []T) bool { return len(vs) == 0 },
		make:  func(q *Question[[]T], _ *Styles) answerer[[]T] { return newMultiSelect(q, opts) },
	}
}

// named returns the name of the option with value v.
func named[T comparable](opts []Option[T], v T) string {
	for _, o := range opts {
		if o.Value == v {
			return o.name()
		}
	}
	return fmt.Sprint(v)
}

// offered returns an error if none of opts with value v can be picked.
func offered[T comparable](opts []Option[T], v T) error {
	var off *Option[T]
	for i, o := range opts {
		if o.Value == v {
			if !o.Disabled {
				return nil
			}
			off = &opts[i]
		}
	}
	switch {
	case off == nil:
		return fmt.Errorf("%v isn't one of the options", v)
	case off.Why != "":
		return fmt.Errorf("%s isn't available: %s", off.name(), off.Why)
	}
	return fmt.Errorf("%s isn't available", off.name())
}

// Help sets a text that shows under the question while it's asked.
func (q *Question[T]) Help(text string) *Question[T] { q.help = text; return q }

// Default sets the answer that the question starts with. It's also the answer if
// there's no one to ask. A text that's left empty is answered with its default, which
// shows in place of the placeholder. A password's default doesn't show.
func (q *Question[T]) Default(v T) *Question[T] { q.def = &v; return q }

// Placeholder sets what a text or a password shows while it's empty.
func (q *Question[T]) Placeholder(text string) *Question[T] { q.placeholder = text; return q }

// Required refuses an empty text or password, and a multi-select with nothing marked.
func (q *Question[T]) Required() *Question[T] { q.required = true; return q }

// Validate sets fn to check an answer. The error it returns shows under the question,
// which stays as it was for the user to change. fn also checks the default, and it must
// be quick, because nothing is drawn while it runs.
func (q *Question[T]) Validate(fn func(answer T) error) *Question[T] {
	q.check = append(q.check, fn)
	return q
}

// Describe sets fn to return what stays on the screen for an answer, in place of the
// text, the option's label, or yes or no.
func (q *Question[T]) Describe(fn func(answer T) string) *Question[T] {
	q.describe = func(_ *Styles, v T) string { return fn(v) }
	return q
}

// Rows sets the most options that a select or a multi-select shows at once. The others
// scroll. The default is 8.
func (q *Question[T]) Rows(n int) *Question[T] { q.rows = n; return q }

// Ask asks the question, and returns the answer. What's left of it is one row, with the
// answer.
//
// It returns [ErrCanceled] if the user leaves the question, and the cause of ctx being
// done if that comes first. Without a terminal, it returns the default, or an error that
// wraps [ErrNoAnswer].
func (q *Question[T]) Ask(ctx context.Context) (T, error) {
	var none T
	s := q.s
	if !s.mu.TryLock() {
		return none, ErrBusy
	}
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return none, context.Cause(ctx)
	}
	st := s.st()
	if !s.attended() {
		if q.def == nil {
			return none, fmt.Errorf("ask %q: %w", q.label, ErrNoAnswer)
		}
		if err := q.valid(*q.def); err != nil {
			return none, fmt.Errorf("ask %q: the default isn't valid: %w", q.label, err)
		}
		s.space(asked)
		s.print(s.render(s.room(), st.answered(q.label, q.describe(st, *q.def), false, s.room())))
		return *q.def, nil
	}

	s.space(asked)
	a := newAsking(q, st)
	flush(s.in) // what was typed before the question showed isn't an answer to it
	if err := s.run(ctx, a); err != nil {
		return none, err
	}
	return a.answer, nil
}

// valid checks an answer.
func (q *Question[T]) valid(v T) error {
	if q.required && q.blank != nil && q.blank(v) {
		return input.ErrRequired
	}
	for _, fn := range q.check {
		if err := fn(v); err != nil {
			return err
		}
	}
	return nil
}

// askID is the ID of what a session has on the screen.
const askID bloom.ID = "ask"

// asking is a question while it's asked.
type asking[T any] struct {
	q      *Question[T]
	st     *Styles
	ctl    answerer[T]
	bar    *help.Bar
	before string // the state of ctl when the error was found
	err    error  // what's wrong with the answer
	answer T
}

func newAsking[T any](q *Question[T], st *Styles) *asking[T] {
	return &asking[T]{q: q, st: st, ctl: q.make(q, st)}
}

// start implements [screen].
func (a *asking[T]) start(p *program) tea.Cmd {
	a.bar = help.NewBar(p.ui)
	return a.ctl.start(&p.focus)
}

// update implements [screen].
func (a *asking[T]) update(p *program, msg tea.Msg) tea.Cmd {
	cmd := a.ctl.update(msg, p.ui.Frame())
	if a.err != nil && a.ctl.state() != a.before {
		a.err = nil
	}
	return cmd
}

// layout implements [screen].
func (a *asking[T]) layout(p *program, w, h int) bloom.Child {
	keys := append(a.ctl.keys(func(v T) tea.Cmd { return a.submit(p, v, nil) }),
		key.Do(p.s.keys.Submit, func() tea.Cmd {
			v, err := a.ctl.value()
			return a.submit(p, v, err)
		}),
	)
	q := question{
		label: a.q.label,
		note:  a.st.noteOf(a.q.help, a.err),
		keys:  a.bar,
	}
	q.body, q.lead = a.ctl.layout(max(h-4, 1))
	return bloom.Column(bloom.Auto(a.st.asking(q, w))).Keys(append(keys, p.cancels()...)...)
}

// submit answers with v, unless it's not valid, or err says that it can't be.
func (a *asking[T]) submit(p *program, v T, err error) tea.Cmd {
	if err == nil {
		err = a.q.valid(v)
	}
	if err != nil {
		a.err, a.before = err, a.ctl.state()
		return nil
	}
	a.answer = v
	return p.end(nil, a.st.answered(a.q.label, a.q.describe(a.st, v), false, p.s.room()))
}

// cancel implements [screen].
func (a *asking[T]) cancel(p *program, err error) tea.Cmd {
	return p.end(err, a.st.answered(a.q.label, "", true, p.s.room()))
}
