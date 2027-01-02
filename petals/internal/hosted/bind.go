// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hosted

import (
	"errors"
	"fmt"
	"math"
	"reflect"

	tea "charm.land/bubbletea/v2"
)

// ErrRange is the error of a number that doesn't fit the variable it's bound
// to, for example 70000 in a uint16.
var ErrRange = errors.New("out of range")

// Accessor reads and writes the value of a petal, through a pair of its
// methods such as Value and SetValue.
type Accessor struct {
	typ   reflect.Type
	get   func() (v reflect.Value, ok bool) // ok is false while nothing is picked
	set   func(v reflect.Value) bool        // reports whether the petal took v
	clear func()                            // leaves nothing picked, or nil
}

// Value is a value read from a petal. It's the type's zero value if nothing is
// picked, and OK is false then.
type Value struct {
	V  any
	OK bool
}

// Equal reports whether v and o are the same.
func (v Value) Equal(o Value) bool { return v.OK == o.OK && reflect.DeepEqual(v.V, o.V) }

// IsZero reports whether nothing is picked, or v is its type's zero value.
func (v Value) IsZero() bool { return !v.OK || v.V == nil || reflect.ValueOf(v.V).IsZero() }

// accessors returns the ways to read and write the value of petal c. The first
// holds all of the value, and is the one that's watched for changes.
//
// The methods are found by reflection, because each kind of petal has a type of
// its own for its value, and its setter returns its own type for chaining. The
// names are constants, so that the linker can still drop methods that nothing
// uses.
func accessors(c any) []Accessor {
	var out []Accessor
	if t, ok := c.(interface {
		IsStrict() bool
		Text() string
	}); ok && !t.IsStrict() {
		// The value of a combo that takes free text is the text.
		if a, found := newAccessor(reflect.ValueOf(t.Text), reflect.ValueOf(c).MethodByName("SetText")); found {
			return []Accessor{a}
		}
	}
	if s, ok := c.(interface {
		Range() (from, to float64)
		Value() float64
	}); ok {
		// A slider has one value or two. As two, they cover both.
		out = append(out, sliderRange(c, s.Range))
	}
	rv := reflect.ValueOf(c)
	var clearFn func()
	if m := rv.MethodByName("Clear"); m.IsValid() && m.Type().NumIn() == 0 {
		clearFn = func() { m.Call(nil) }
	}
	for _, pair := range [][2]reflect.Value{
		{rv.MethodByName("Range"), rv.MethodByName("SetRange")},
		{rv.MethodByName("Value"), rv.MethodByName("SetValue")},
		{rv.MethodByName("Checked"), rv.MethodByName("SetChecked")},
		{rv.MethodByName("Date"), rv.MethodByName("SetDate")},
		{rv.MethodByName("Value"), rv.MethodByName("SetTime")},
		{rv.MethodByName("Value"), rv.MethodByName("SetDuration")},
	} {
		if a, ok := newAccessor(pair[0], pair[1]); ok {
			a.clear = clearFn
			out = append(out, a)
		}
	}
	return out
}

// onSubmit returns what sets the function that petal c runs once its value is
// submitted, or nil if c has none. The message given to that function has a type
// of its own for some petals, so it's dropped.
func onSubmit(c any) func(fn func() tea.Cmd) {
	set := reflect.ValueOf(c).MethodByName("OnSubmit")
	if !set.IsValid() || set.Type().NumIn() != 1 {
		return nil
	}
	ft := set.Type().In(0)
	if ft.Kind() != reflect.Func || ft.NumOut() != 1 || ft.Out(0) != reflect.TypeFor[tea.Cmd]() {
		return nil
	}
	return func(fn func() tea.Cmd) {
		set.Call([]reflect.Value{reflect.MakeFunc(ft, func([]reflect.Value) []reflect.Value {
			return []reflect.Value{reflect.ValueOf(fn())}
		})})
	}
}

func newAccessor(get, set reflect.Value) (Accessor, bool) {
	if !get.IsValid() || !set.IsValid() {
		return Accessor{}, false
	}
	gt, st := get.Type(), set.Type()
	picks := gt.NumOut() == 2 && gt.Out(1).Kind() == reflect.Bool
	if gt.NumIn() != 0 || gt.NumOut() != 1 && !picks || st.NumIn() != 1 || st.In(0) != gt.Out(0) {
		return Accessor{}, false
	}
	return Accessor{
		typ: gt.Out(0),
		get: func() (reflect.Value, bool) {
			out := get.Call(nil)
			return out[0], !picks || out[1].Bool()
		},
		set: func(v reflect.Value) bool {
			out := set.Call([]reflect.Value{v})
			return len(out) != 1 || out[0].Kind() != reflect.Bool || out[0].Bool()
		},
	}, true
}

func sliderRange(c any, get func() (from, to float64)) Accessor {
	set := reflect.ValueOf(c).MethodByName("SetRange")
	return Accessor{
		typ: reflect.TypeFor[[2]float64](),
		get: func() (reflect.Value, bool) {
			from, to := get()
			return reflect.ValueOf([2]float64{from, to}), true
		},
		set: func(v reflect.Value) bool {
			set.Call([]reflect.Value{v.Index(0), v.Index(1)})
			return true
		},
	}
}

// Read returns the petal's value.
func (a *Accessor) Read() Value {
	v, ok := a.get()
	if !ok {
		v = reflect.Zero(a.typ)
	}
	return Value{V: v.Interface(), OK: ok}
}

// Write sets the petal's value to v. It reports false if v can't be picked, and
// nothing is picked then.
func (a *Accessor) Write(v Value) bool {
	took := v.OK && a.set(reflect.ValueOf(v.V))
	if !took && a.clear != nil {
		a.clear()
	}
	return took
}

// Binding ties a petal's value to a variable.
type Binding struct {
	acc Accessor
	ptr reflect.Value // the pointer, as the program gave it
}

// Bind ties the control's value to the variable that p points to. It panics if p
// isn't a pointer to a type that the value converts to, because that's a mistake in
// the program, which its first run then shows. The message starts with who, such as
// "form: field \"Name\"".
func (c *Control) Bind(who string, p any) *Binding {
	ptr := reflect.ValueOf(p)
	if ptr.Kind() != reflect.Pointer || ptr.IsNil() {
		panic(fmt.Sprintf("%s: Bind needs a pointer to a variable, not %T", who, p))
	}
	to := ptr.Type().Elem()
	for _, exact := range []bool{true, false} {
		for _, a := range c.accs {
			if a.typ == to || !exact && converts(a.typ, to) {
				return &Binding{acc: a, ptr: ptr}
			}
		}
	}
	if len(c.accs) == 0 {
		panic(fmt.Sprintf("%s: %T has no value to bind", who, c.Child))
	}
	panic(fmt.Sprintf("%s: Bind needs a *%v for a %T, not %T", who, c.accs[len(c.accs)-1].typ, c.Child, p))
}

func numeric(k reflect.Kind) bool {
	return k >= reflect.Int && k <= reflect.Float64 && k != reflect.Uintptr
}

// converts reports whether values of a and b convert to each other with the same
// meaning: numbers to numbers, and types to others of the same kind, such as
// a named string.
func converts(a, b reflect.Type) bool {
	return numeric(a.Kind()) && numeric(b.Kind()) || a.Kind() == b.Kind() && a.ConvertibleTo(b)
}

// Store writes the petal's value to the variable. It reports false, and leaves
// the variable alone, if the value is a number that doesn't fit it.
func (b *Binding) Store() bool {
	v, ok := b.acc.get()
	dst := b.ptr.Elem()
	if !ok {
		dst.SetZero()
		return true
	}
	return convert(dst, v)
}

// convert sets dst to v. It reports false, and leaves dst alone, if v is a number that
// doesn't fit it.
func convert(dst, v reflect.Value) bool {
	if v.Kind() == reflect.Float64 && dst.Kind() != reflect.Float32 && dst.Kind() != reflect.Float64 && numeric(dst.Kind()) {
		f := math.Round(v.Float())
		if dst.CanInt() {
			if math.Abs(f) >= math.MaxInt64 || dst.OverflowInt(int64(f)) {
				return false
			}
			dst.SetInt(int64(f))
			return true
		}
		if f < 0 || f >= math.MaxUint64 || dst.OverflowUint(uint64(f)) {
			return false
		}
		dst.SetUint(uint64(f))
		return true
	}
	dst.Set(v.Convert(dst.Type()))
	return true
}

// Load gives the petal the variable's value. It reports whether the petal took it.
func (b *Binding) Load() bool {
	return b.acc.Write(Value{V: b.ptr.Elem().Convert(b.acc.typ).Interface(), OK: true})
}

// Copy returns a copy of the variable, for [Binding.Set].
func (b *Binding) Copy() reflect.Value {
	c := reflect.New(b.ptr.Type().Elem()).Elem()
	c.Set(b.ptr.Elem())
	return c
}

// IsZero reports whether the variable has its type's zero value.
func (b *Binding) IsZero() bool { return b.ptr.Elem().IsZero() }

// Set sets the variable to v, which [Binding.Copy] returned.
func (b *Binding) Set(v reflect.Value) { b.ptr.Elem().Set(v) }

// Pointer returns the pointer that the control was bound to.
func (b *Binding) Pointer() any { return b.ptr.Interface() }

// Convert returns v, which the petal had, in the type of the variable. A number that
// doesn't fit it is the zero value.
func (b *Binding) Convert(v Value) any {
	dst := reflect.New(b.ptr.Type().Elem()).Elem()
	if !v.OK || v.V == nil {
		return dst.Interface()
	}
	rv := reflect.ValueOf(v.V)
	if rv.Type() != b.acc.typ {
		rv = partOf(rv, b.acc.typ)
	}
	convert(dst, rv)
	return dst.Interface()
}

// partOf returns the part of a petal's whole value that a variable of type t has: the upper end
// of a slider's range, or the first date of a range. It's the zero value of t for any other.
func partOf(whole reflect.Value, t reflect.Type) reflect.Value {
	switch {
	case whole.Type() == reflect.TypeFor[[2]float64]() && t.Kind() == reflect.Float64:
		return whole.Index(1)
	case whole.Kind() == reflect.Struct:
		if from := whole.FieldByName("From"); from.IsValid() && from.Type() == t {
			return from
		}
	}
	return reflect.Zero(t)
}

// Value returns what the variable holds.
func (b *Binding) Value() any { return b.ptr.Elem().Interface() }

// Type returns the type of the petal's value, or nil if it has none.
func (c *Control) Type() reflect.Type {
	if len(c.accs) == 0 {
		return nil
	}
	return c.accs[0].typ
}

// As returns the value the petal has once it's given v, and leaves it with the one it
// has. Like [Control.Bind], it takes any type that the petal's value converts to, and
// panics for another.
func (c *Control) As(who string, v any) Value {
	rv := reflect.ValueOf(v)
	for _, exact := range []bool{true, false} {
		for i := range c.accs {
			a := &c.accs[i]
			if !rv.IsValid() || a.typ != rv.Type() && (exact || !converts(a.typ, rv.Type())) {
				continue
			}
			rv = rv.Convert(a.typ)
			was := c.Value()
			out := Value{V: rv.Interface(), OK: true}
			if a.set(rv) {
				out = c.Value()
			}
			c.SetValue(was)
			return out
		}
	}
	panic(fmt.Sprintf("%s: a %T can't have the value %#v", who, c.Child, v))
}

// Label returns the label of the option with value v, if the petal has options.
func (c *Control) Label(v Value) (string, bool) {
	get := reflect.ValueOf(c.Child).MethodByName("Options")
	if !get.IsValid() || get.Type().NumIn() != 0 || get.Type().NumOut() != 1 || get.Type().Out(0).Kind() != reflect.Slice {
		return "", false
	}
	opts := get.Call(nil)[0]
	for i := range opts.Len() {
		o := opts.Index(i)
		if o.Kind() != reflect.Struct {
			return "", false
		}
		val, label := o.FieldByName("Value"), o.FieldByName("Label")
		if !val.IsValid() || label.Kind() != reflect.String {
			return "", false
		}
		if reflect.DeepEqual(val.Interface(), v.V) {
			return label.String(), label.Len() > 0
		}
	}
	return "", false
}

// picks returns what counts the options of c, if it picks one of several.
func picks(c any) func() int {
	get := reflect.ValueOf(c).MethodByName("Options")
	if _, ok := c.(interface{ Index() int }); !ok || !get.IsValid() || get.Type().NumIn() != 0 ||
		get.Type().NumOut() != 1 || get.Type().Out(0).Kind() != reflect.Slice {
		return nil
	}
	return func() int { return get.Call(nil)[0].Len() }
}
