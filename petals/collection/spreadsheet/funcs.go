// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"iter"
	"math"
	"slices"
	"strings"
)

// Func is a function for formulas. Its arguments never hold a value that [Failed]: the formula
// then fails before it's called. It runs each time something in the sheet changes, so it should be
// quick, and it must not read or change the sheet.
type Func func(args []Arg) Value

// Arg is an argument of a [Func]: a value, or the cells of a range.
type Arg struct {
	sheet *Sheet // set for a range
	cells Range
	one   Value
}

// All returns the value, or those of the cells in the range that aren't empty, row by row.
func (a Arg) All() iter.Seq[Value] {
	return func(yield func(Value) bool) {
		if a.sheet == nil {
			yield(a.one)
			return
		}
		for _, c := range a.sheet.within(a.cells) {
			if !yield(c.val) {
				return
			}
		}
	}
}

// Value returns the value. A range is one only if it has a single cell.
func (a Arg) Value() Value {
	switch {
	case a.sheet == nil:
		return a.one
	case a.cells.From == a.cells.To:
		return cellOf{a.cells.From}.eval(a.sheet)
	}
	return failed(errRange)
}

// each runs fn with all numbers of the arguments. In a range, what isn't a number is left out. The
// error is for the formula to return.
func each(args []Arg, fn func(n float64)) *Error {
	for _, a := range args {
		if a.sheet == nil {
			n, err := a.one.Float()
			if err != nil {
				return err
			}
			fn(n)
			continue
		}
		for v := range a.All() {
			if v.Kind == Number {
				fn(v.Number)
			}
		}
	}
	return nil
}

// totaled makes a function of the sum and the count of its numbers.
func totaled(fn func(sum float64, count int) Value) Func {
	return func(args []Arg) Value {
		sum, count := 0.0, 0
		if err := each(args, func(n float64) { sum += n; count++ }); err != nil {
			return failed(err)
		}
		return fn(sum, count)
	}
}

// numbers returns all numbers of the arguments.
func numbers(args []Arg) (ns []float64, err *Error) {
	err = each(args, func(n float64) { ns = append(ns, n) })
	return ns, err
}

// over makes a function of any count of numbers.
func over(fn func(ns []float64) Value) Func {
	return func(args []Arg) Value {
		ns, err := numbers(args)
		if err != nil {
			return failed(err)
		}
		return fn(ns)
	}
}

// of makes a function of a count of single numbers.
func of(least, most int, fn func(ns []float64) Value) Func {
	return func(args []Arg) Value {
		if len(args) < least || len(args) > most {
			return failed(errArgs)
		}
		ns := make([]float64, len(args))
		for i := range args {
			n, err := args[i].Value().Float()
			if err != nil {
				return failed(err)
			}
			ns[i] = n
		}
		return fn(ns)
	}
}

// average is the function of that name.
var average = totaled(func(sum float64, count int) Value {
	if count == 0 {
		return failed(errDiv)
	}
	return NumberOf(sum / float64(count))
})

// builtins are the functions that every sheet has. IF is one too (see [call.choose]).
var builtins = map[string]Func{
	"SUM":     totaled(func(sum float64, _ int) Value { return NumberOf(sum) }),
	"AVG":     average,
	"AVERAGE": average,
	"COUNT":   count,
	"MIN": over(func(ns []float64) Value {
		if len(ns) == 0 {
			return NumberOf(0)
		}
		return NumberOf(slices.Min(ns))
	}),
	"MAX": over(func(ns []float64) Value {
		if len(ns) == 0 {
			return NumberOf(0)
		}
		return NumberOf(slices.Max(ns))
	}),
	"MEDIAN": over(func(ns []float64) Value {
		if len(ns) == 0 {
			return failed(errNum)
		}
		slices.Sort(ns)
		half := len(ns) / 2
		if len(ns)%2 == 1 {
			return NumberOf(ns[half])
		}
		return NumberOf((ns[half-1] + ns[half]) / 2)
	}),
	"ABS": of(1, 1, func(ns []float64) Value { return NumberOf(math.Abs(ns[0])) }),
	"INT": of(1, 1, func(ns []float64) Value { return NumberOf(math.Floor(ns[0])) }),
	"SQRT": of(1, 1, func(ns []float64) Value {
		return NumberOf(math.Sqrt(ns[0]))
	}),
	"MOD": of(2, 2, func(ns []float64) Value {
		if ns[1] == 0 {
			return failed(errDiv)
		}
		return NumberOf(ns[0] - ns[1]*math.Floor(ns[0]/ns[1]))
	}),
	"ROUND": of(1, 2, func(ns []float64) Value {
		if len(ns) == 1 {
			return NumberOf(math.Round(ns[0]))
		}
		return NumberOf(roundTo(ns[0], ns[1]))
	}),
	"AND":   logic(func(all, _ bool) bool { return all }),
	"OR":    logic(func(_, some bool) bool { return some }),
	"NOT":   not,
	"SPARK": spark,
}

// roundTo rounds n to a count of digits after the point, or before it if that's negative. A half
// is rounded away from zero.
func roundTo(n, places float64) float64 {
	places = math.Trunc(places)
	if math.Abs(places) > 300 {
		if places > 0 {
			return n
		}
		return 0
	}
	scale := math.Pow(10, math.Abs(places))
	if places < 0 {
		return math.Round(n/scale) * scale
	}
	scaled := n * scale
	if math.IsInf(scaled, 0) {
		return n
	}
	// 1.005 is a bit less than it says, and so is what it's scaled to.
	return math.Round(math.Nextafter(scaled, math.Copysign(math.Inf(1), scaled))) / scale
}

// count returns how many numbers there are.
func count(args []Arg) Value {
	n := 0
	for _, a := range args {
		for v := range a.All() {
			if v.Kind == Number {
				n++
			}
		}
	}
	return NumberOf(float64(n))
}

// logic makes a function of whether all of its values are true, and whether some are.
func logic(fn func(all, some bool) bool) Func {
	return func(args []Arg) Value {
		all, some, n := true, false, 0
		for _, a := range args {
			for v := range a.All() {
				if a.sheet != nil && v.Kind == Text {
					continue // as in SUM
				}
				is, err := v.truth()
				if err != nil {
					return failed(err)
				}
				all, some = all && is, some || is
				n++
			}
		}
		if n == 0 {
			return failed(errArgs)
		}
		return BoolOf(fn(all, some))
	}
}

func not(args []Arg) Value {
	if len(args) != 1 {
		return failed(errArgs)
	}
	is, err := args[0].Value().truth()
	if err != nil {
		return failed(err)
	}
	return BoolOf(!is)
}

// maxSpark is how many numbers [spark] shows.
const maxSpark = 64

// spark draws the numbers as a small chart, which is text.
func spark(args []Arg) Value {
	ns, err := numbers(args)
	if err != nil {
		return failed(err)
	}
	if len(ns) == 0 {
		return TextOf("")
	}
	ns = ns[max(len(ns)-maxSpark, 0):]
	levels := []rune("▁▂▃▄▅▆▇█")
	low, high := slices.Min(ns), slices.Max(ns)
	var b strings.Builder
	for _, n := range ns {
		at := 0.5
		if high > low {
			at = n/(high-low) - low/(high-low) // neither difference can be infinite
		}
		b.WriteRune(levels[min(max(int(at*float64(len(levels)-1)+0.5), 0), len(levels)-1)])
	}
	return TextOf(b.String())
}
