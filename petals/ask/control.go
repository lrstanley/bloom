// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"cmp"
	"errors"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
)

// answerer is what a question is answered with.
type answerer[T any] interface {
	// start gives the control the focus.
	start(f *bloom.Focus) tea.Cmd
	update(msg tea.Msg, f *bloom.Frame) tea.Cmd
	// layout returns the control, in h rows or less, with the lead of a list (see
	// question).
	layout(h int) (child bloom.Child, lead int)
	// keys returns keys that answer at once, with done.
	keys(done func(T) tea.Cmd) []key.Handler
	// value returns the answer, or an error if what's picked can't be one.
	value() (T, error)
	// state changes whenever the answer does.
	state() string
}

// field is the input of a line of text.
type field[C any] interface {
	bloom.Child

	FocusFrom(f *bloom.Focus) C
	Focus() tea.Cmd
	Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
	Value() string
}

// line is the control of a [Session.Text] or a [Session.Password].
type line[C field[C]] struct {
	in  C
	def string // the answer if it's left empty
}

func newText(q *Question[string], _ *Styles) answerer[string] {
	km := input.DefaultTextKeyMap()
	km.Submit = km.Submit.WithDisabled(true) // the question's own is used
	in := input.NewText().Look(input.Inline).Placeholder(q.placeholder).KeyMap(km).Rebind(q.s.lookup)
	if q.def == nil || *q.def == "" {
		return line[*input.Text]{in: in}
	}
	return line[*input.Text]{in.Placeholder(*q.def), *q.def}
}

func newSecret(q *Question[string], _ *Styles) answerer[string] {
	km := input.DefaultSecretKeyMap()
	km.Submit = km.Submit.WithDisabled(true)
	l := line[*input.Secret]{
		in: input.NewSecret().Look(input.Inline).Placeholder(q.placeholder).KeyMap(km).Rebind(q.s.lookup),
	}
	if q.def != nil {
		l.def = *q.def
	}
	return l
}

func (l line[C]) start(f *bloom.Focus) tea.Cmd { return l.in.FocusFrom(f).Focus() }

func (l line[C]) update(msg tea.Msg, f *bloom.Frame) tea.Cmd {
	cmd, _ := l.in.Update(msg, f)
	return cmd
}
func (l line[C]) layout(int) (child bloom.Child, lead int) { return l.in, 0 }
func (line[C]) keys(func(string) tea.Cmd) []key.Handler    { return nil }
func (l line[C]) value() (string, error)                   { return cmp.Or(l.in.Value(), l.def), nil }
func (l line[C]) state() string                            { return l.in.Value() }

// confirm is the control of a [Session.Confirm].
type confirm struct {
	choice  *control.Choice[bool]
	yes, no key.Binding
}

func newConfirm(q *Question[bool], st *Styles) answerer[bool] {
	c := &confirm{
		choice: control.NewChoice(
			control.Option[bool]{Value: true, Label: st.Yes},
			control.Option[bool]{Value: false, Label: st.No},
		).Look(control.Segments).Rebind(q.s.lookup),
		yes: q.s.keys.Yes,
		no:  q.s.keys.No,
	}
	c.choice.SetValue(q.def != nil && *q.def)
	return c
}

func (c *confirm) start(f *bloom.Focus) tea.Cmd {
	return c.choice.FocusFrom(f).Focus()
}

func (c *confirm) update(msg tea.Msg, _ *bloom.Frame) tea.Cmd {
	cmd, _ := c.choice.Update(msg)
	return cmd
}
func (c *confirm) layout(int) (child bloom.Child, lead int) { return c.choice, 0 }

func (c *confirm) keys(done func(bool) tea.Cmd) []key.Handler {
	answer := func(v bool) func() tea.Cmd {
		return func() tea.Cmd { c.choice.SetValue(v); return done(v) }
	}
	return []key.Handler{key.Do(c.yes, answer(true)), key.Do(c.no, answer(false))}
}

func (c *confirm) value() (bool, error) { v, _ := c.choice.Value(); return v, nil }
func (c *confirm) state() string        { return strconv.Itoa(c.choice.Index()) }

// defaultRows is how many options a list shows at once by default.
const defaultRows = 8

// options is the list of a select or a multi-select.
type options[T comparable] struct {
	list *list.Model
	opts []Option[T]
	rows int
}

// newOptions returns the list of opts.
func newOptions[T comparable](opts []Option[T], rows int, lk key.Lookup, multiple bool) options[T] {
	items := make(list.Items, len(opts))
	for i, o := range opts {
		items[i] = list.Item{
			Key: strconv.Itoa(i), Title: o.name(), Detail: o.Detail, Disabled: o.Disabled, Reason: o.Why,
		}
	}
	rows = cmp.Or(max(rows, 0), defaultRows)
	l := list.New(items).Look(list.Arrow).Rebind(lk).HideCount(true).Filterable(len(opts) > rows)
	km := collection.DefaultKeyMap()
	km.Activate = km.Activate.WithDisabled(true) // the question's own is used
	km.ClearSelection = km.ClearSelection.WithDisabled(true)
	l.RowKeyMap(km)
	if multiple {
		l.Selection(list.SelectMultiple)
	} else { // enter picks from what the filter leaves, without closing it first
		fkm := list.DefaultKeyMap()
		fkm.Apply = fkm.Apply.WithDisabled(true)
		l.KeyMap(fkm)
	}
	return options[T]{list: l, opts: opts, rows: rows}
}

// index returns the position of the first option with value v that can be picked, or
// else -1.
func (o *options[T]) index(v T) int {
	for i, opt := range o.opts {
		if opt.Value == v && !opt.Disabled {
			return i
		}
	}
	return -1
}

func (o *options[T]) start(f *bloom.Focus) tea.Cmd {
	return o.list.FocusFrom(f).Focus()
}

func (o *options[T]) update(msg tea.Msg, f *bloom.Frame) tea.Cmd {
	cmd, _ := o.list.Update(msg, f)
	return cmd
}

// listLead is how many cells of a list's rows the mark beside the cursor takes.
const listLead = 2

func (o *options[T]) layout(h int) (child bloom.Child, lead int) {
	rows := min(len(o.opts), o.rows)
	if o.list.Filtering() || o.list.Query() != "" {
		rows++ // for the filter
	}
	return bloom.Column(bloom.Fixed(max(min(rows, h), 1), o.list)), listLead
}

// one is the control of a [Session.Select].
type one[T comparable] struct{ options[T] }

func newSelect[T comparable](q *Question[T], opts []Option[T]) answerer[T] {
	c := &one[T]{newOptions(opts, q.rows, q.s.lookup, false)}
	start := -1
	if q.def != nil {
		start = c.index(*q.def)
	}
	for i := 0; start < 0 && i < len(opts); i++ {
		if !opts[i].Disabled {
			start = i
		}
	}
	c.list.SetCursor(strconv.Itoa(start))
	return c
}

func (*one[T]) keys(func(T) tea.Cmd) []key.Handler { return nil }

func (c *one[T]) value() (T, error) {
	if _, k, ok := c.list.Cursor(); ok {
		if i, err := strconv.Atoi(k); err == nil {
			return c.opts[i].Value, nil
		}
	}
	var none T
	return none, errNothing
}

func (c *one[T]) state() string { _, k, _ := c.list.Cursor(); return k }

// errNothing is why a select can't be answered while its filter leaves no options.
var errNothing = errors.New("nothing is selected")

// many is the control of a [Session.MultiSelect].
type many[T comparable] struct{ options[T] }

func newMultiSelect[T comparable](q *Question[[]T], opts []Option[T]) answerer[[]T] {
	c := &many[T]{newOptions(opts, q.rows, q.s.lookup, true)}
	if q.def != nil {
		var ks []string
		for _, v := range *q.def {
			if i := c.index(v); i >= 0 {
				ks = append(ks, strconv.Itoa(i))
			}
		}
		c.list.SetSelected(ks...)
	}
	return c
}

func (*many[T]) keys(func([]T) tea.Cmd) []key.Handler { return nil }

func (c *many[T]) value() ([]T, error) {
	var out []T
	for i, o := range c.opts {
		if c.list.IsSelected(strconv.Itoa(i)) {
			out = append(out, o.Value)
		}
	}
	return out, nil
}

func (c *many[T]) state() string { return strings.Join(c.list.Selected(), " ") }
