// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"bloomfx.dev/petals/internal/decimal"
)

// Kind is what a [Value] is.
type Kind uint8

const (
	// Empty is the kind of a cell that holds nothing.
	Empty Kind = iota
	// Number is a number.
	Number
	// Text is any text.
	Text
	// Bool is TRUE or FALSE.
	Bool
	// Failed is the kind of a formula that has no result. [Value.Err] says why.
	Failed
)

// Value is what a cell comes to: what's written in it, or the result of its formula.
type Value struct {
	Kind Kind
	// Number is the number. For a [Bool], it's 1 or 0.
	Number float64
	// Text is the text.
	Text string
	// Err is why there's no result.
	Err *Error
}

// Error is why a formula has no result.
type Error struct {
	// Code is what the cell shows, such as "#DIV/0!".
	Code string
	// Reason says what's wrong, such as "divides by zero".
	Reason string
}

// Error implements the error interface.
func (e *Error) Error() string { return e.Code + " " + e.Reason }

// yes and no are how a [Bool] is written, and wrongValue the code of a value that can't be used.
const yes, no, wrongValue = "TRUE", "FALSE", "#VALUE!"

// What's wrong with formulas.
var (
	errDiv   = &Error{"#DIV/0!", "divides by zero"}
	errNum   = &Error{"#NUM!", "the result isn't a number, or is too large"}
	errRef   = &Error{"#REF!", "there's no such cell"}
	errCycle = &Error{"#CYCLE!", "the cell depends on itself"}
	errRange = &Error{wrongValue, "a range is where one value should be"}
	errLong  = &Error{wrongValue, "the text is too long"}
	errArgs  = &Error{wrongValue, "the function takes other arguments"}
)

// NumberOf returns the value of a number.
func NumberOf(n float64) Value {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return Value{Kind: Failed, Err: errNum}
	}
	return Value{Kind: Number, Number: n}
}

// TextOf returns the value of a text.
func TextOf(s string) Value { return Value{Kind: Text, Text: s} }

// BoolOf returns TRUE or FALSE.
func BoolOf(b bool) Value {
	if b {
		return Value{Kind: Bool, Number: 1}
	}
	return Value{Kind: Bool}
}

// Fail returns the value of a formula that has no result. The cell shows the code, which by
// custom is in capitals after a #, and the status line says the reason.
func Fail(code, reason string) Value { return failed(&Error{code, reason}) }

func failed(err *Error) Value { return Value{Kind: Failed, Err: err} }

// String returns the value as plain text, such as for a CSV file. It's "" for an empty cell.
func (v Value) String() string {
	switch v.Kind {
	case Number:
		return number(v.Number, 15)
	case Text:
		return v.Text
	case Bool:
		if v.Number != 0 {
			return yes
		}
		return no
	case Failed:
		return v.Err.Code
	case Empty:
	}
	return ""
}

// Float returns the value as a number, as a formula takes it. An empty cell is 0, and a text
// can be a number too. If it isn't, the result is the error for the formula to return.
func (v Value) Float() (float64, *Error) {
	switch v.Kind {
	case Failed:
		return 0, v.Err
	case Text:
		n, ok := readNumber(v.Text)
		if !ok {
			return 0, &Error{wrongValue, strconv.Quote(v.Text) + " isn't a number"}
		}
		return n, nil
	case Empty, Number, Bool:
	}
	return v.Number, nil
}

// truth returns whether the value is taken as true.
func (v Value) truth() (bool, *Error) {
	if v.Kind == Text {
		switch strings.ToUpper(v.Text) {
		case yes:
			return true, nil
		case no:
			return false, nil
		}
	}
	n, err := v.Float()
	return n != 0, err
}

// number writes n with at most a count of digits that matter, so that what's off by a tiny
// bit, as 0.1+0.2 is, isn't shown that way.
func number(n float64, digits int) string {
	if n == math.Trunc(n) && math.Abs(n) < 1e10 {
		return strconv.FormatInt(int64(n), 10) // most numbers
	}
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(n, 'g', digits, 64), 64)
	if size := math.Abs(rounded); size != 0 && (size < 1e-6 || size >= 1e15) {
		return strconv.FormatFloat(rounded, 'g', -1, 64)
	}
	return strconv.FormatFloat(rounded+0, 'f', -1, 64) // adding 0 turns -0 into 0
}

// Decimals returns a function for [View.Format] that writes numbers with a count of digits
// after the point, and sep between thousands, such as 12,400.50. With a negative count, each
// has as many as it needs.
func Decimals(places int, sep string) func(at Ref, n float64) string {
	return func(_ Ref, n float64) string {
		s := number(n, shownDigits)
		if places >= 0 {
			s = decimal.Text(decimal.Round(n, decimal.Limit(places)), decimal.Limit(places))
		}
		if strings.Contains(s, "e") {
			return s
		}
		return decimal.Group(s, sep)
	}
}

// shownDigits is how many digits of a number matter in a cell by default.
const shownDigits = 10

var (
	plainNumber   = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)
	groupedNumber = regexp.MustCompile(`^[+-]?\d{1,3}(,\d{3})+(\.\d*)?$`)
)

// readNumber reads a number as people write it, such as 12,400.
func readNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || s[0] > '9' { // most texts
		return 0, false
	}
	if groupedNumber.MatchString(s) {
		s = strings.ReplaceAll(s, ",", "")
	} else if !plainNumber.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseFloat(s, 64)
	return n, err == nil
}

// read returns what's written in a cell. If that's a formula, it's returned in place of the
// value.
func read(text string) (Value, *formula) {
	if len(text) > 1 && text[0] == '=' {
		return Value{}, parse(text)
	}
	if n, ok := readNumber(text); ok {
		return NumberOf(n), nil
	}
	switch {
	case text == "":
		return Value{}, nil
	case strings.EqualFold(text, yes):
		return BoolOf(true), nil
	case strings.EqualFold(text, no):
		return BoolOf(false), nil
	case text[0] == '\'':
		text = text[1:] // what comes after it is text, whatever it looks like
	}
	return TextOf(text), nil
}
