// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"errors"
	"fmt"
	"math"
	"reflect"

	tea "charm.land/bubbletea/v2"
)

// errRange is the error of a number that doesn't fit the variable it's bound
// to, for example 70000 in a uint16.
var errRange = errors.New("out of range")

// accessor reads and writes the value of a petal, through a pair of its
// methods such as Value and SetValue.
type accessor struct {
	typ   reflect.Type
	get   func() (v reflect.Value, ok bool) // ok is false while nothing is picked
	set   func(v reflect.Value) bool        // reports whether the petal took v
	clear func()                            // leaves nothing picked, or nil
}

// value is a value read from a petal. It's the type's zero value if nothing is
// picked.
type value struct {
	v  any
	ok bool
}

func (v value) equal(o value) bool { return v.ok == o.ok && reflect.DeepEqual(v.v, o.v) }

// accessors returns the ways to read and write the value of petal c. The first
// holds all of the value, and is the one that's watched for changes.
//
// The methods are found by reflection, because each kind of petal has a type of
// its own for its value, and its setter returns its own type for chaining. The
// names are constants, so that the linker can still drop methods that nothing
// uses.
func accessors(c any) []accessor {
	var out []accessor
	if t, ok := c.(interface {
		IsStrict() bool
		Text() string
	}); ok && !t.IsStrict() {
		// The value of a combo that takes free text is the text.
		if a, found := newAccessor(reflect.ValueOf(t.Text), reflect.ValueOf(c).MethodByName("SetText")); found {
			return []accessor{a}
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

func newAccessor(get, set reflect.Value) (accessor, bool) {
	if !get.IsValid() || !set.IsValid() {
		return accessor{}, false
	}
	gt, st := get.Type(), set.Type()
	picks := gt.NumOut() == 2 && gt.Out(1).Kind() == reflect.Bool
	if gt.NumIn() != 0 || gt.NumOut() != 1 && !picks || st.NumIn() != 1 || st.In(0) != gt.Out(0) {
		return accessor{}, false
	}
	return accessor{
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

func sliderRange(c any, get func() (from, to float64)) accessor {
	set := reflect.ValueOf(c).MethodByName("SetRange")
	return accessor{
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

// read returns the petal's value.
func (a *accessor) read() value {
	v, ok := a.get()
	if !ok {
		v = reflect.Zero(a.typ)
	}
	return value{v: v.Interface(), ok: ok}
}

// write sets the petal's value to v. It reports false if v can't be picked, and
// nothing is picked then.
func (a *accessor) write(v value) bool {
	took := v.ok && a.set(reflect.ValueOf(v.v))
	if !took && a.clear != nil {
		a.clear()
	}
	return took
}

// binding ties a petal's value to a variable.
type binding struct {
	acc accessor
	ptr reflect.Value // the pointer, as the program gave it
}

// newBinding ties one of accs to the variable that p points to. It panics if p
// isn't a pointer to a type that the petal's value converts to, because that's
// a mistake in the program, which its first run then shows.
func newBinding(label string, c any, accs []accessor, p any) *binding {
	ptr := reflect.ValueOf(p)
	if ptr.Kind() != reflect.Pointer || ptr.IsNil() {
		panic(fmt.Sprintf("form: field %q: Bind needs a pointer to a variable, not %T", label, p))
	}
	to := ptr.Type().Elem()
	for _, exact := range []bool{true, false} {
		for _, a := range accs {
			if a.typ == to || !exact && converts(a.typ, to) {
				return &binding{acc: a, ptr: ptr}
			}
		}
	}
	if len(accs) == 0 {
		panic(fmt.Sprintf("form: field %q: %T has no value to bind", label, c))
	}
	panic(fmt.Sprintf("form: field %q: Bind needs a *%v for a %T, not %T", label, accs[len(accs)-1].typ, c, p))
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

// store writes the petal's value to the variable. It reports false, and leaves
// the variable alone, if the value is a number that doesn't fit it.
func (b *binding) store() bool {
	v, ok := b.acc.get()
	dst := b.ptr.Elem()
	if !ok {
		dst.SetZero()
		return true
	}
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

// load gives the petal the variable's value. It reports whether the petal took it.
func (b *binding) load() bool {
	return b.acc.write(value{v: b.ptr.Elem().Convert(b.acc.typ).Interface(), ok: true})
}

// copy returns a copy of the variable.
func (b *binding) copy() reflect.Value {
	c := reflect.New(b.ptr.Type().Elem()).Elem()
	c.Set(b.ptr.Elem())
	return c
}

// isZero reports whether the variable has its type's zero value.
func (b *binding) isZero() bool { return b.ptr.Elem().IsZero() }

func reflectZero(v any) bool { return v == nil || reflect.ValueOf(v).IsZero() }
