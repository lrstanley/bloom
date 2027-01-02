// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/hosted"
	tea "charm.land/bubbletea/v2"
)

// Control is a petal that a [Setting] can hold: one that takes input. The input
// petals are controls, as are the toggle, choice, slider, rating and button of the
// control petals, the select, multi-select, combo and tags of dropdown, and the date
// and time fields. A component of the program's own is one too if it has these
// methods.
//
// An inspector uses these other methods of a control, if it has them:
//
//   - Value and SetValue, or Checked and SetChecked, for its value
//   - Flip, StepBy, Press or Open, for what the keys of a row do
//   - Options and Index, so that enter goes to the next option, with StepBy
//   - Length, as a slider has, which says that it takes all the width there is
//   - Update and HandleKey, with the [bloom.Frame] or without
//   - Blur, which settles what's typed in it
//   - OnSubmit, which the inspector sets, so that enter ends an edit
//   - Check, Err and ShowsErr, for its own validation
//   - Disabled and IsDisabled, Look with an [input.Look], and Rebind with
//     a [key.Lookup]
//
// [input.Look]: https://pkg.go.dev/bloomfx.dev/petals/input#Look
// [key.Lookup]: https://pkg.go.dev/bloomfx.dev/bloom/key#Lookup
type Control interface {
	bloom.Child
	ID() bloom.ID
	Focus() tea.Cmd
	Focused() bool
}

// Item is a part of an inspector. It's what [Setting] and [Category] return.
type Item interface{ item() }

// Section is a titled part of an inspector, made by [Category].
type Section struct {
	title, icon, help string
	items             []Item
	when              func() bool
	closed            bool

	up   *Section // the one around it, or nil for a category
	rows []*Row   // all that's in it
	key  string   // of its row in the list
}

func (*Section) item() {}

// Category groups items under a title. In the [Sections] arrangement it folds, and
// in [Split] and [Tabbed] it's a page of its own. A category inside another one is
// a group of its settings under a heading, which doesn't fold.
//
// The title identifies the category, so no two at the same level can have the same
// one.
func Category(title string, items ...Item) *Section { return &Section{title: title, items: items} }

// Icon sets a glyph that goes before the title.
func (s *Section) Icon(glyph string) *Section { s.icon = glyph; return s }

// Help sets what shows about the category while the cursor is on it.
func (s *Section) Help(text string) *Section { s.help = text; return s }

// Folded sets whether the category starts folded, in the [Sections] arrangement. See
// [Model.Fold].
func (s *Section) Folded(folded bool) *Section { s.closed = folded; return s }

// When shows the category only while fn reports true, as [Row.When] does.
func (s *Section) When(fn func() bool) *Section { s.when = fn; return s }

// visible reports whether the section and what it's in are shown.
func (s *Section) visible() bool {
	for ; s != nil; s = s.up {
		if s.when != nil && !s.when() {
			return false
		}
	}
	return true
}

// root returns the category that s is in, or s if it's one.
func (s *Section) root() *Section {
	for s != nil && s.up != nil {
		s = s.up
	}
	return s
}

// set returns how many of its settings are set.
func (s *Section) set() int { return countSet(s.rows) }

func countSet(rows []*Row) int {
	n := 0
	for _, r := range rows {
		if r.set && r.shown() {
			n++
		}
	}
	return n
}

// Row is a setting with its control, made by [Setting].
type Row struct {
	key, label, help string
	terms, tag       string
	when             func() bool
	width            int
	below            bool

	c     *hosted.Control
	bound *hosted.Binding
	maybe reflect.Value // the variable, if it's a pointer that's nil while the setting isn't set

	def  hosted.Value
	last hosted.Value // as of the last pull
	set  bool         // it's in the file, whatever its value

	why    string // it can't be changed
	source string // what overrides it in this run
	err    error  // what the program found wrong with the value
	failed bool   // it couldn't be saved
	was    bool   // it was shown as of the last sync

	sec *Section // what it's in, or nil
}

func (*Row) item() {}

// Setting returns a row that hosts control c. The key identifies the setting, such as
// "editor.tab-size". It's what [Change] gives the program, and it shows beside the
// label where there's room. The label is what people read. Leave the control's own
// label empty.
//
//	props.Setting("editor.tab-size", "Tab size", input.NewNumber().Min(1).Max(8)).
//		Bind(&cfg.Editor.TabSize).Default(4).Help("How many columns a tab takes.")
//
// The value that c has now is the setting's default, unless [Row.Default] gives
// another.
//
// The inspector gives the control its focus, its keys and its messages, and sets its
// OnSubmit if it has one. Don't set those yourself. A button has no value, so its row
// only runs what the button does.
func Setting[C Control](key, label string, c C) *Row {
	r := &Row{key: key, label: label, c: hosted.New(c)}
	if r.c.Blur != nil {
		r.c.Blur() // most start focused
	}
	r.def = r.c.Value()
	r.last = r.def
	return r
}

func (r *Row) who() string { return fmt.Sprintf("props: setting %q", r.key) }

// Bind keeps the variable that p points to equal to the setting's value. Its type is
// that of the control's value, or another that converts to it: a *bool for a toggle,
// a pointer to any type of number for a number input or a slider, a *string for a text
// input, and a *T for a choice or a select of T.
//
// A config struct often has pointers for what can be left out of its file. Give Bind
// a pointer to such a field, for example a **int. It's nil while the setting isn't set,
// and [Model.Reset] makes it nil again. With any other variable, a reset gives it the
// default, and [Change.Unset] says to take the key out of the file.
//
// When the program changes the variable, call [Model.Load]. Bind panics if p isn't
// a pointer, or if its type doesn't suit the control.
func (r *Row) Bind(p any) *Row {
	r.maybe = reflect.Value{}
	ptr := reflect.ValueOf(p)
	if ptr.Kind() == reflect.Pointer && !ptr.IsNil() && ptr.Type().Elem().Kind() == reflect.Pointer &&
		ptr.Type().Elem() != r.c.Type() {
		r.maybe = ptr.Elem()
		p = reflect.New(r.maybe.Type().Elem()).Interface()
	}
	r.bound = r.c.Bind(r.who(), p)
	return r
}

// Default sets the value that the setting has while it isn't set. It panics if v
// doesn't suit the control.
func (r *Row) Default(v any) *Row { r.def = r.c.As(r.who(), v); return r }

// Help sets the text that describes the setting. Where it shows depends on the
// [Look].
func (r *Row) Help(text string) *Row { r.help = text; return r }

// Terms sets other words that a search finds the setting by, such as "indent spaces".
func (r *Row) Terms(words string) *Row { r.terms = words; return r }

// Tag sets a short text after the label, such as "restart" for a setting that needs
// one.
func (r *Row) Tag(text string) *Row { r.tag = text; return r }

// When shows the setting only while fn reports true, for example while another
// setting has some value. fn runs with every message, so it has to be quick.
func (r *Row) When(fn func() bool) *Row { r.when = fn; return r }

// Width sets how many cells the control gets, if it takes as many as there are, such as
// a text input. The default is [Styles].ControlWidth.
func (r *Row) Width(cells int) *Row { r.width = max(cells, 0); return r }

// Below puts the control on lines of its own under the label, over the whole width, for
// example for a text area. In the [Grid] look, it stays beside the label.
func (r *Row) Below(below bool) *Row { r.below = below; return r }

// Locked keeps the setting from being changed, and says why, such as "managed by your
// organization". An empty why unlocks it.
func (r *Row) Locked(why string) *Row {
	r.why = why
	if r.c.Disable != nil {
		r.c.Disable(why != "")
	}
	return r
}

// Overridden marks a setting whose value comes from somewhere else in this run, such as
// "$ACME_THEME" or "--theme". It can still be changed, for the next one. An empty source
// removes the mark.
func (r *Row) Overridden(source string) *Row { r.source = source; return r }

func (r *Row) shown() bool { return (r.when == nil || r.when()) && r.sec.visible() }

func (r *Row) disabled() bool {
	return r.why != "" || r.c.IsDisabled != nil && r.c.IsDisabled()
}

// differs reports whether the value isn't the default.
func (r *Row) differs() bool { return !r.last.Equal(r.def) }

// load gives the control the value of the variable, and finds out if it's set. isSet is
// the program's answer, or nil.
func (r *Row) load(isSet func(key string) bool) {
	switch {
	case !r.c.HasValue():
		return
	case r.maybe.IsValid():
		r.set = !r.maybe.IsNil()
		if r.set {
			r.bound.Set(r.maybe.Elem())
			r.bound.Load()
		} else {
			r.c.SetValue(r.def)
			r.bound.Store()
		}
		r.last = r.c.Value()
	default:
		if r.bound != nil {
			r.bound.Load()
		}
		r.last = r.c.Value()
		r.set = r.differs()
	}
	if isSet != nil {
		r.set = isSet(r.key)
	}
	r.err, r.failed = nil, false
}

// store gives the variable the control's value. It reports false if that doesn't fit.
func (r *Row) store() bool {
	if r.bound == nil {
		return true
	}
	if !r.bound.Store() {
		return false
	}
	switch {
	case !r.maybe.IsValid():
	case r.set:
		v := reflect.New(r.maybe.Type().Elem())
		v.Elem().Set(r.bound.Copy())
		r.maybe.Set(v)
	default:
		r.maybe.SetZero()
	}
	return true
}

// put gives the control and the variable value v.
func (r *Row) put(v hosted.Value, set bool) {
	r.c.SetValue(v)
	r.last, r.set = v, set
	r.store()
	if r.c.HideErr != nil {
		r.c.HideErr()
	}
	r.err = nil
}

// value returns the value for the program, in the type of its variable if it has one.
func (r *Row) value() any {
	if r.bound != nil {
		return r.bound.Value()
	}
	return r.last.V
}

// text returns v as the control shows it.
func (r *Row) text(v hosted.Value) string {
	if !v.OK {
		return noValue
	}
	if s, ok := r.c.Label(v); ok {
		return s
	}
	if r.bound != nil {
		return plain(r.bound.Convert(v))
	}
	return plain(v.V)
}

// noValue is what shows for a value that has nothing in it.
const noValue = "none"

func plain(v any) string {
	if z, ok := v.(interface{ IsZero() bool }); ok && z.IsZero() {
		return noValue // such as a date
	}
	if s, ok := v.(fmt.Stringer); ok {
		return s.String()
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() { //nolint:exhaustive // the others print as they are
	case reflect.Bool:
		if rv.Bool() {
			return "on"
		}
		return "off"
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(rv.Float(), 'f', -1, 64)
	case reflect.String:
		if rv.Len() == 0 {
			return "empty"
		}
		return strings.Join(strings.Fields(rv.String()), " ")
	case reflect.Slice, reflect.Array:
		if rv.Len() == 0 {
			return noValue
		}
		out := make([]string, rv.Len())
		for i := range out {
			out[i] = plain(rv.Index(i).Interface())
		}
		return strings.Join(out, ", ")
	}
	return fmt.Sprint(v)
}
