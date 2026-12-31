// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"cmp"
	"testing"

	"bloomfx.dev/bloom/style"
)

func TestParse(t *testing.T) {
	t.Parallel()

	for in, tt := range map[string]struct {
		want string // as Query.String writes it
		err  string
	}{
		"":                           {},
		"login timeout":              {want: "login timeout"},
		"status:open":                {want: "status:open"},
		"STATUS:Open":                {want: "status:open"},
		"  login   status:open  now": {want: "status:open login now"},
		"label:bug label:docs":       {want: "label:bug label:docs"},
		"label:!bug":                 {want: "label:!bug"},
		"label:~bu label:!~doc":      {want: "label:~bu label:!~doc"},
		"age:>7d age:<=30d":          {want: "age:>7d age:<=30d"},
		"age:>=7d age:<30d":          {want: "age:>=7d age:<30d"},
		"label:>7d":                  {want: `label:">7d"`}, // labels have no order
		`label:"good first issue" x`: {want: `label:"good first issue" x`},
		`label:!"good first issue"`:  {want: `label:!"good first issue"`},
		`label:"say \"hi\" \\"`:      {want: `label:"say \"hi\" \\"`},
		`label:"not closed`:          {want: `label:"not closed"`},
		`label:""`:                   {want: `label:""`},
		`label:"!odd"`:               {want: `label:"!odd"`},
		"label:":                     {}, // no value yet
		"label:! login":              {want: "login"},
		"https://example.com a:b":    {want: "https://example.com a:b"},
		`"label:bug" login`:          {want: `"label:bug" login`},
		`"see label:bug"`:            {want: `"see label:bug"`},
		"status:opne login":          {want: "login", err: `status: there's no "opne"`},
		"status:~op":                 {want: "status:~op"}, // a part of one
		"age:soon":                   {err: "age: not a duration"},
		"age:soon status:opne":       {err: "age: not a duration"},
	} {
		q := Parse(in, fields()...)
		if got := q.String(); got != tt.want {
			t.Errorf("%q asks for %q, want %q", in, got, tt.want)
		}
		if got := message(q.Err); got != tt.err {
			t.Errorf("%q has the error %q, want %q", in, got, tt.err)
		}
		// It can be read back.
		if again := Parse(q.String(), fields()...); again.String() != tt.want {
			t.Errorf("%q asks for %q once it's written out", in, again)
		}
	}
}

func TestMatches(t *testing.T) {
	t.Parallel()

	labels := []string{"bug", "UI: menus"}
	for in, want := range map[string]bool{
		"label:BUG": true, "label:docs": false, "label:!bug": false, "label:!docs": true,
		"label:~menu": true, "label:~bugs": false, "label:!~ui": false, "label:!~api": true,
		"age:>7d": false,
	} {
		if got := Parse(in, fields()...).Filters[0].Matches(labels...); got != want {
			t.Errorf("%s matches %v: got %v", in, labels, got)
		}
	}
	eq(t, "no labels, label:bug", Filter{Op: Is, Value: "bug"}.Matches(), false)
	eq(t, "no labels, label:!bug", Filter{Op: Not, Value: "bug"}.Matches(), true)
}

func TestHolds(t *testing.T) {
	t.Parallel()

	for op, want := range map[Op][3]bool{ // for less, the same and more
		Is: {false, true, false}, Not: {true, false, true},
		Contains: {false, true, false}, NotContains: {true, false, true},
		Less: {true, false, false}, AtMost: {true, true, false},
		Greater: {false, false, true}, AtLeast: {false, true, true},
	} {
		for i, age := range []int{6, 7, 8} {
			eq(t, "age:"+op.String()+"7", op.Holds(cmp.Compare(age, 7)), want[i])
		}
	}
	eq(t, "unknown", Op(99).String(), "op(99)")
}

// Suggest is asked for the values in place of Values, also to look one up.
func TestSuggested(t *testing.T) {
	t.Parallel()

	f := Field{Name: "team", Strict: true, Suggest: func(Query) []Value {
		return []Value{{Text: "Core", Tone: style.Info}}
	}}
	eq(t, "known", Parse("team:core", f).String(), "team:Core")
	eq(t, "unknown", message(Parse("team:web", f).Err), `team: there's no "web"`)
}
