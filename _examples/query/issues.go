// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"cmp"
	"errors"
	"math/rand/v2"
	"strconv"
	"strings"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input/query"
)

// issue is one of the made-up issues.
type issue struct {
	id, title, status, author string
	labels                    []string
	age                       int // in days
}

var (
	statuses = map[string]style.Tone{"open": style.Success, "closed": style.Neutral, "triage": style.Warning}
	labels   = map[string]style.Tone{
		"bug": style.Danger, "build": style.Warning, "docs": style.Info, "feature": style.Success,
		"first issue": style.Primary, "speed": style.Warning,
	}
	labelNames = []string{"bug", "feature", "docs", "build", "speed", "first issue"}
	authors    = []string{"sam", "ana", "kofi", "mei", "sana", "ci-bot"}
)

// makeIssues returns n issues, the same ones each time.
func makeIssues(n int) []issue {
	parts := []string{"login", "upload", "search", "export", "webhook", "invite", "billing", "sync"}
	kinds := []struct{ label, title string }{
		{"bug", "% timeout isn't retried"},
		{"bug", "% fails without a network"},
		{"bug", "crash when % is cancelled"},
		{"bug", "% shows the wrong time zone"},
		{"feature", "let % run in the background"},
		{"feature", "keyboard shortcut for %"},
		{"docs", "explain the % timeout"},
		{"docs", "example for % is out of date"},
		{"build", "% tests fail on arm64"},
		{"speed", "% is slow with many files"},
	}
	r := rand.New(rand.NewPCG(3, 18)) //nolint:gosec // The issues are the same each time.
	out := make([]issue, n)
	for i := range out {
		k := kinds[r.IntN(len(kinds))]
		is := issue{
			id: strconv.Itoa(1000 + n - i), title: strings.Replace(k.title, "%", parts[r.IntN(len(parts))], 1),
			status: "open", author: authors[min(r.IntN(len(authors)), r.IntN(len(authors)))],
			labels: []string{k.label}, age: i*i/700 + r.IntN(3),
		}
		switch p := r.IntN(100); {
		case p < 35:
			is.status = "closed"
		case p < 45:
			is.status = "triage"
		}
		switch r.IntN(9) {
		case 0:
			is.labels = append(is.labels, "first issue")
		case 1, 2:
			if k.label != "speed" {
				is.labels = append(is.labels, "speed")
			}
		case 3:
			if k.label != "build" {
				is.labels = append(is.labels, "build")
			}
		}
		out[i] = is
	}
	return out
}

func (i issue) mark() string {
	switch i.status {
	case "closed":
		return "✓"
	case "open":
		return "○"
	}
	return "?"
}

// matches reports whether q finds the issue.
func (i issue) matches(q query.Query) bool {
	for _, f := range q.Filters {
		var ok bool
		switch f.Field {
		case "status":
			ok = f.Matches(i.status)
		case "label":
			ok = f.Matches(i.labels...)
		case "author":
			ok = f.Matches(i.author)
		case "age":
			age, err := parseAge(f.Value)
			ok = err == nil && f.Op.Holds(cmp.Compare(i.age, age))
		}
		if !ok {
			return false
		}
	}
	for word := range strings.FieldsSeq(strings.ToLower(q.Text)) {
		if !strings.Contains(i.title, word) {
			return false
		}
	}
	return true
}

// parseAge returns the days in s, such as 7d or 2w.
func parseAge(s string) (int, error) {
	unit := 1
	n, ok := strings.CutSuffix(s, "d")
	if !ok {
		if n, ok = strings.CutSuffix(s, "w"); ok {
			unit = 7
		}
	}
	days, err := strconv.Atoi(n)
	if !ok || err != nil || days < 0 {
		return 0, errors.New("use days or weeks, such as 7d")
	}
	return days * unit, nil
}
