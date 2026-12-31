// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query_test

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input/query"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without its styles, and trims the spaces at the ends of its lines.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(strings.ReplaceAll(line, "\u00a0", " "), " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func fields() []query.Field {
	return []query.Field{
		{Name: "status", Strict: true, Values: []query.Value{
			{Text: "open", Count: 212, Tone: style.Success}, {Text: "closed", Count: 106},
		}},
		{Name: "label", Detail: "what it's about", Tone: style.Danger, Values: []query.Value{
			{Text: "bug", Count: 128}, {Text: "build", Count: 34}, {Text: "docs", Count: 96},
		}},
		{Name: "age", Detail: "days since it was opened", Ordered: true},
	}
}

func Example() {
	search := query.New(fields()...).Look(query.Boxed).Label("Issues").Count(42, 318)
	// A program that routes keys itself gives them to HandleKey.
	for _, r := range "status:open age:>7 time" {
		search.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
	q := search.Value()
	fmt.Printf("filters %v, text %q\n", q.Filters, q.Text)
	fmt.Println(show(search, 50, 3))
	// Output:
	// filters [status:open age:>7], text "time"
	// ╭─ Issues ─────────────────────────── 42 of 318 ─╮
	// │ ⌕  status:open   age:>7  time                × │
	// ╰────────────────────────────────────────────────╯
}

// A program finds the items of a query with the filters' methods.
func ExampleParse() {
	type issue struct {
		title, status string
		labels        []string
		age           int
	}
	issues := []issue{
		{"login times out", "open", []string{"bug"}, 12},
		{"timeout is ignored", "open", []string{"bug", "build"}, 2},
		{"explain the timeout", "open", []string{"docs"}, 40},
		{"crash on resize", "closed", []string{"bug"}, 30},
	}

	q := query.Parse("status:open label:!docs age:>7 login", fields()...)
	for _, i := range issues {
		ok := strings.Contains(i.title, q.Text)
		for _, f := range q.Filters {
			switch f.Field {
			case "status":
				ok = ok && f.Matches(i.status)
			case "label":
				ok = ok && f.Matches(i.labels...)
			case "age":
				age, _ := strconv.Atoi(f.Value)
				ok = ok && f.Op.Holds(cmp.Compare(i.age, age))
			}
		}
		if ok {
			fmt.Println(i.title)
		}
	}
	// Output:
	// login times out
}

func ExampleNewSaved() {
	search := query.New(fields()...).SetText("status:open label:bug")
	saved := query.NewSaved(search,
		query.Search{Name: "my open bugs", Query: "status:open label:bug", Count: 42},
		query.Search{Name: "stale", Query: "age:>30", Count: 63},
	)
	fmt.Println(show(saved, 30, 5))
	// Output:
	// ╭─ Saved ─────────── ctrl+s ─╮
	// │▎ • my open bugs       42   │
	// │    stale              63   │
	// │    + save this query       │
	// ╰────────────────────────────╯
}
