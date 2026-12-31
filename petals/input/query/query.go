// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom/style"
)

// Op is how a [Filter] compares an item to its value.
type Op uint8

const (
	// Is takes items that have the value. It's written without an operator, as
	// in status:open.
	Is Op = iota
	// Not takes items that don't have the value: label:!bug.
	Not
	// Contains takes items with the value in one of theirs: author:~sam.
	Contains
	// NotContains takes items without the value in any of theirs: author:!~bot.
	NotContains
	// Less takes items with less than the value: age:<7d. This and those after
	// it are only for a [Field] that's Ordered.
	Less
	// AtMost takes items with the value or less: age:<=7d.
	AtMost
	// Greater takes items with more than the value: age:>7d.
	Greater
	// AtLeast takes items with the value or more: age:>=7d.
	AtLeast
)

var ops = [...]string{"", "!", "~", "!~", "<", "<=", ">", ">="}

// String returns the operator as it's typed, such as ">=". That's empty for
// [Is].
func (o Op) String() string {
	if int(o) < len(ops) {
		return ops[o]
	}
	return "op(" + strconv.Itoa(int(o)) + ")"
}

// Holds reports whether an item that compares to the filter's value as c does
// meets the operator. c is less than zero if the item has less, zero if it has
// the same, and more than zero if it has more, as [cmp.Compare] returns it:
//
//	f.Op.Holds(cmp.Compare(issue.Age, age))
func (o Op) Holds(c int) bool {
	switch o {
	case Is, Contains:
		return c == 0
	case Not, NotContains:
		return c != 0
	case Less:
		return c < 0
	case AtMost:
		return c <= 0
	case Greater:
		return c > 0
	case AtLeast:
		return c >= 0
	}
	return false
}

// Filter is one condition of a [Query], such as label:!bug.
type Filter struct {
	// Field is the [Field.Name] of what the filter is about.
	Field string
	Op    Op
	// Value is what items are compared to, without the quotes around it. If it's
	// one of the field's values, it's written as that is.
	Value string
}

// String returns the filter as it's typed. A value with a space in it is in
// quotes.
func (f Filter) String() string { return f.Field + ":" + f.Op.String() + quote(f.Value) }

// Matches reports whether an item with values meets the filter, for the
// operators that don't compare more and less. An item can have several values,
// such as the labels of an issue, or none. Case is ignored.
//
// It's false for the other operators. The program knows how to compare what's
// ordered, and [Op.Holds] is for that.
func (f Filter) Matches(values ...string) bool {
	switch f.Op {
	case Is, Not:
		has := slices.ContainsFunc(values, func(v string) bool { return strings.EqualFold(v, f.Value) })
		return has == (f.Op == Is)
	case Contains, NotContains:
		part := strings.ToLower(f.Value)
		has := slices.ContainsFunc(values, func(v string) bool { return strings.Contains(strings.ToLower(v), part) })
		return has == (f.Op == Contains)
	case Less, AtMost, Greater, AtLeast:
	}
	return false
}

// Query is what a text asks for: items that meet every filter, and that the text
// finds. Two filters about the same field both have to hold.
type Query struct {
	// Filters are the filters in the order they're in the text.
	Filters []Filter
	// Text is the rest of the text, with a space between its words.
	Text string
	// Err is what's wrong with the first filter that can't be used, for example
	// because the field has no such value. Such filters aren't in Filters.
	Err error
}

// IsZero reports whether the query asks for everything.
func (q Query) IsZero() bool { return len(q.Filters) == 0 && q.Text == "" }

// String returns the query as it's typed: the filters, and then the text.
func (q Query) String() string {
	parts := make([]string, 0, len(q.Filters)+1)
	for _, f := range q.Filters {
		parts = append(parts, f.String())
	}
	if q.Text != "" {
		parts = append(parts, q.Text)
	}
	return strings.Join(parts, " ")
}

func (q Query) equal(o Query) bool {
	return q.Text == o.Text && slices.Equal(q.Filters, o.Filters) && message(q.Err) == message(o.Err)
}

func message(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Field is something that items can be filtered by, such as their status.
type Field struct {
	// Name is what's typed before the colon. It has no spaces, colons or quotes.
	// Case is ignored as it's typed.
	Name string
	// Detail describes the field in the menu.
	Detail string
	// Tone is the tone of the field's filters, unless their value has one.
	Tone style.Tone

	// Ordered sets whether values can be compared with < and >. Otherwise, these
	// are part of the value.
	Ordered bool
	// Strict sets whether the value has to be one of the field's values. It
	// doesn't matter to [Contains] and [NotContains], which take a part of one.
	Strict bool
	// Validate returns what's wrong with a value, or nil. The error is shown
	// after the field's name, as in "age: not a duration". Like Strict, it's only
	// for a whole value.
	Validate func(value string) error

	// Values are what the menu suggests, in this order until something is typed.
	Values []Value
	// Suggest returns the values in place of Values, if it's set. q is the rest
	// of the query, without the filter that's being typed, so that the values can
	// have the count of what they would find together. It's also called to look a
	// value up, with an empty query. It runs as the user types, so it shouldn't
	// take long.
	Suggest func(q Query) []Value
	// Hint is a line under the values in the menu, for example "a duration such
	// as 7d".
	Hint string
}

// Value is a value that the menu suggests for a [Field].
type Value struct {
	Text string
	// Detail describes the value.
	Detail string
	// Count is how many items have the value. Counts are left out if none of the
	// field's values has one.
	Count int
	// Tone is the tone of filters with this value. [style.Neutral] leaves it to
	// the field.
	Tone style.Tone
}

// values returns what the field suggests with the rest of the query q.
func (f *Field) values(q Query) []Value {
	if f.Suggest != nil {
		return f.Suggest(q)
	}
	return f.Values
}

// lookup returns the field's value that's written as s, ignoring case.
func (f *Field) lookup(s string) (Value, bool) {
	vs := f.values(Query{})
	if i := slices.IndexFunc(vs, func(v Value) bool { return strings.EqualFold(v.Text, s) }); i >= 0 {
		return vs[i], true
	}
	return Value{}, false
}

// Parse returns what s asks for. Words of the form name:value are filters if name
// is that of one of fields. The rest is text to search for, and so is anything in
// quotes:
//
//	status:open label:"good first issue" age:>7d login timeout
//
// A field without a value is left out.
func Parse(s string, fields ...Field) Query {
	var r reader
	tokens := scan(s, fields)
	at := 0
	for i := range tokens {
		t := &tokens[i]
		r.text(s[at:t.from])
		r.filter(t)
		at = t.to
	}
	r.text(s[at:])
	return r.query()
}

// reader puts a query together from the parts of a text.
type reader struct {
	q     Query
	words []string
}

func (r *reader) text(s string) { r.words = append(r.words, strings.Fields(s)...) }

func (r *reader) filter(t *token) {
	switch {
	case !t.whole():
	case t.err == nil:
		r.q.Filters = append(r.q.Filters, t.filter)
	case r.q.Err == nil:
		r.q.Err = t.err
	}
}

func (r *reader) query() Query {
	r.q.Text = strings.Join(r.words, " ")
	return r.q
}

// token is a filter found in a text.
type token struct {
	from, to int // the bytes it takes up
	// value is where the value starts, with its quote, and op where the operator
	// before it does.
	op, value int

	field  *Field
	filter Filter
	tone   style.Tone
	known  bool  // the value is one of the field's
	err    error // why the filter can't be used
}

// whole reports whether the token has a value.
func (t *token) whole() bool { return t.to > t.value }

// shift moves the token by n bytes.
func (t *token) shift(n int) { t.from, t.to, t.op, t.value = t.from+n, t.to+n, t.op+n, t.value+n }

// scan returns the filters in s, in order.
func scan(s string, fields []Field) []token {
	var out []token
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsSpace(r):
			i += size
		case r == '"':
			if _, n, closed := unquote(s[i:]); closed {
				i += n
			} else {
				i += size
			}
			// What's right after the quote is part of the same word.
			i += word(s[i:])
		default:
			t, ok := scanToken(s[i:], fields)
			if !ok {
				i += word(s[i:])
				continue
			}
			t.shift(i)
			out = append(out, t)
			i = t.to
		}
	}
	return out
}

// word returns how long s is up to its first space.
func word(s string) int {
	if n := strings.IndexFunc(s, unicode.IsSpace); n >= 0 {
		return n
	}
	return len(s)
}

// scanToken returns the filter that s starts with.
func scanToken(s string, fields []Field) (token, bool) {
	name, rest, ok := strings.Cut(s[:word(s)], ":")
	if !ok {
		return token{}, false
	}
	i := slices.IndexFunc(fields, func(f Field) bool { return strings.EqualFold(f.Name, name) })
	if i < 0 {
		return token{}, false
	}
	t := token{field: &fields[i], op: len(name) + 1, filter: Filter{Field: fields[i].Name}}
	op, n := scanOp(rest, t.field.Ordered)
	t.filter.Op = op
	t.value = t.op + n
	if strings.HasPrefix(rest[n:], `"`) {
		t.filter.Value, n, _ = unquote(s[t.value:])
		t.to = t.value + n
	} else {
		t.filter.Value = rest[n:]
		t.to = t.value + len(rest) - n
	}
	t.check()
	return t, true
}

// scanOp returns the operator that s starts with, and how long it is.
func scanOp(s string, ordered bool) (best Op, n int) {
	for o, text := range ops {
		if op := Op(o); (op < Less || ordered) && len(text) > n && strings.HasPrefix(s, text) { //nolint:gosec // there are 8
			best, n = op, len(text)
		}
	}
	return best, n
}

// check looks the value up among those of the field, and finds what's wrong with
// the filter.
func (t *token) check() {
	t.tone = t.field.Tone
	if !t.whole() {
		return
	}
	v, known := t.field.lookup(t.filter.Value)
	t.known = known
	if known {
		t.filter.Value = v.Text
		if v.Tone != style.Neutral {
			t.tone = v.Tone
		}
	}
	if t.filter.Op == Contains || t.filter.Op == NotContains {
		return
	}
	switch {
	case t.field.Strict && !known:
		t.err = fmt.Errorf("%s: there's no %q", t.field.Name, t.filter.Value)
	case t.field.Validate != nil:
		if err := t.field.Validate(t.filter.Value); err != nil {
			t.err = fmt.Errorf("%s: %w", t.field.Name, err)
		}
	}
}

// quote returns s in quotes if it couldn't be read back without them.
func quote(s string) string {
	if s != "" && !strings.ContainsAny(s[:1], `"!~<>=`) && !strings.ContainsFunc(s, unicode.IsSpace) {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// unquote returns what's in the quotes that s starts with, how much of s they take
// up, and whether there's a closing one. Without one, it's all of s.
func unquote(s string) (value string, n int, closed bool) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			return b.String(), i + 1, true
		case c == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\'):
			i++
			b.WriteByte(s[i])
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), len(s), false
}
