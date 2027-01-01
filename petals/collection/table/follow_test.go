// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection"
	"github.com/charmbracelet/x/ansi"
)

// live is a table that rows come and go in, drawn with room for 5 of them.
type live struct {
	t    *testing.T
	m    *Model[*svc]
	ui   *bloom.Root
	rows []*svc
	n    int
}

func newLive(t *testing.T, m *Model[*svc], n int) *live {
	t.Helper()
	l := &live{t: t, ui: bloom.New(), m: m}
	l.m.Key(func(s *svc) string { return s.Name }).Follow(FollowEnd)
	l.add(n, 0)
	return l
}

// add adds n rows at the end, and drops the oldest gone.
func (l *live) add(n, gone int) {
	for range n {
		l.rows = append(l.rows, &svc{Name: "s" + strconv.Itoa(l.n), Region: strconv.Itoa(l.n / 10), CPU: l.n * 7 % 100})
		l.n++
	}
	l.rows = l.rows[gone:]
	l.m.SetRows(l.rows)
}

var nameOf = regexp.MustCompile(`s\d+`)

// want fails the test unless the table shows rows from, to and those between.
func (l *live) want(what string, from, to int) {
	l.t.Helper()
	var want []string
	for i := from; i <= to; i++ {
		want = append(want, "s"+strconv.Itoa(i))
	}
	got := nameOf.FindAllString(ansi.Strip(l.ui.Render(60, 7, l.m)), -1)
	if !slices.Equal(got, want) {
		l.t.Errorf("%s: shows %v, want %v", what, got, want)
	}
}

func TestFollow(t *testing.T) {
	t.Parallel()

	l := newLive(t, New(columns()[0], columns()[3]), 50)
	l.want("starts at the newest", 45, 49)
	l.add(10, 5)
	l.want("rows come and go", 55, 59)

	l.m.Collection().Step(-20)
	l.want("scrolled up", 39, 43)
	l.add(7, 30)
	l.want("and it stays", 39, 43)
	if l.m.Following() || l.m.Added() != 7 {
		t.Errorf("following %v with %d added, want 7", l.m.Following(), l.m.Added())
	}
	l.m.Newest()
	l.want("back at the newest", 62, 66)
	if !l.m.Following() || l.m.Added() != 0 {
		t.Errorf("following %v with %d added, want it to follow", l.m.Following(), l.m.Added())
	}
}

func TestFollowSorted(t *testing.T) {
	t.Parallel()

	l := newLive(t, New(columns()[0], columns()[3]), 50)
	l.want("starts at the newest", 45, 49)
	l.m.ToggleSort(1)
	if l.m.Following() {
		t.Error("follows while it's sorted")
	}
	l.ui.Render(60, 7, l.m)
	l.add(20, 3)
	l.ui.Render(60, 7, l.m)
	if _, k, _ := l.m.CursorRow(); k != "s49" {
		t.Errorf("sorted: the cursor is on %s, want it to stay on s49", k)
	}
	l.m.ToggleSort(1)
	l.ui.Render(60, 7, l.m)
	l.m.ToggleSort(1)
	l.want("in order again", 65, 69)
	if !l.m.Following() {
		t.Error("doesn't follow again")
	}
}

func TestFollowFiltered(t *testing.T) {
	t.Parallel()

	l := newLive(t, New(columns()[0]), 50)
	l.m.Filter("1").Matcher(func(q string) collection.MatchFunc {
		return func(s string, pos []int) (int, []int, bool) { return 0, pos, strings.HasPrefix(s, "s"+q) }
	})
	l.want("the newest matches", 16, 19)
	l.add(54, 0)
	if _, k, _ := l.m.CursorRow(); k != "s103" {
		t.Errorf("a match arrived: the cursor is on %s, want s103", k)
	}
	l.m.ClearFilter()
	l.want("cleared", 99, 103)
}

// New groups, and rows in the last one, are followed.
func TestFollowGroups(t *testing.T) {
	t.Parallel()

	l := newLive(t, New(columns()[0]).GroupBy(func(s *svc) string { return s.Region }), 18)
	l.want("starts at the newest", 13, 17)
	l.add(1, 0)
	l.want("a row in the last group", 14, 18)
	for range 4 {
		l.add(1, 0)
	}
	l.want("a new group", 19, 22) // and its heading
	if _, k, _ := l.m.CursorRow(); k != "s22" {
		t.Errorf("the cursor is on %s, want s22", k)
	}
	l.m.Collection().Step(-15)
	l.ui.Render(60, 7, l.m)
	l.add(12, 0)
	if got := l.m.Added(); got != 13 {
		t.Errorf("%d added, want 12 and the heading of a new group", got)
	}
}

// With the newest group first, the newest row is the first in it, not its heading.
func TestFollowGroupsStart(t *testing.T) {
	t.Parallel()

	m := New(columns()[0]).GroupBy(func(s *svc) string { return s.Region }).
		Key(func(s *svc) string { return s.Name }).Follow(FollowStart)
	ui := bloom.New()
	n := 0
	add := func(more int) {
		rows := slices.Clone(m.Rows())
		for range more {
			rows = slices.Insert(rows, 0, &svc{Name: "s" + strconv.Itoa(n), Region: strconv.Itoa(n / 10)})
			n++
		}
		m.SetRows(rows)
		ui.Render(60, 7, m)
	}
	check := func(what, cursor string, following bool, added int) {
		t.Helper()
		_, k, _ := m.CursorRow()
		if k != cursor || m.Following() != following || m.Added() != added {
			t.Errorf("%s: on %q, following %v with %d added, want %q, %v with %d",
				what, k, m.Following(), m.Added(), cursor, following, added)
		}
	}
	add(13)
	check("starts at the newest", "s12", true, 0)
	add(2)
	check("in the same group", "s14", true, 0)
	m.Collection().Step(8)
	ui.Render(60, 7, m)
	_, k, _ := m.CursorRow()
	add(3)
	check("scrolled down", k, false, 3)
	add(4)
	check("a new group and its heading", k, false, 8)
	m.Newest()
	check("back at the newest", "s21", true, 0)
}
