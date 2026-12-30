// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treetable

import (
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/table"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

// file is a row of the tests' tables. A directory has files, and a size of
// its own of 0.
type file struct {
	name  string
	size  int
	owner string
	files []*file
}

func disk() []*file {
	return []*file{
		{name: "README.md", size: 3, owner: "mara"},
		{name: "node_modules", owner: "joel", files: []*file{
			{name: "react", size: 100, owner: "joel"},
			{name: "typescript", owner: "joel", files: []*file{
				{name: "tsc.js", size: 700, owner: "joel"},
				{name: "tsserver.js", size: 200, owner: "joel"},
			}},
		}},
		{name: "src", owner: "mara", files: []*file{
			{name: "main.go", size: 27, owner: "mara"},
			{name: "empty.go", size: 0, owner: "mara"},
			{name: "store.go", size: 70, owner: "priya"},
		}},
	}
}

func files(f *file) []*file { return f.files }
func size(f *file) int      { return f.size }

func newTable() *table.Model[*file] {
	return New(files,
		table.NewColumn("NAME", func(f *file) string { return f.name }).Sortable().Pin(),
		Sum("SIZE", size, func(n int) string { return strconv.Itoa(n) + "K" }),
		Share("SHARE", size, nil),
		table.NewColumn("OWNER", func(f *file) string { return f.owner }).Collapse(1),
	).Key(func(f *file) string { return f.name }).SetRows(disk())
}

// lines draws m without its styles, and returns its lines with the spaces
// around them trimmed.
func lines(m *table.Model[*file], w, h int) []string {
	out := strings.Split(ansi.Strip(bloom.Render(w, h, m)), "\n")
	for i, line := range out {
		out[i] = strings.TrimSpace(strings.TrimPrefix(line, "▎"))
	}
	return out
}

// lineOf returns the line of m that has name in it.
func lineOf(t *testing.T, m *table.Model[*file], name string) string {
	t.Helper()
	all := lines(m, 70, 20)
	for _, line := range all {
		if strings.Contains(line, name) {
			return line
		}
	}
	t.Fatalf("no %s in:\n%s", name, strings.Join(all, "\n"))
	return ""
}

func TestSum(t *testing.T) {
	t.Parallel()

	m := newTable().FoldAll(false)
	for name, want := range map[string]string{
		"README.md": "3K", "node_modules": "1000K", "typescript": "900K", "tsc.js": "700K",
		"src": "97K", "empty.go": "0K", "rows": "1100K",
	} {
		if line := lineOf(t, m, name); !strings.Contains(line, " "+want) {
			t.Errorf("%s has no total of %s: %q", name, want, line)
		}
	}

	// A total follows its rows when they're read again.
	m.Rows()[2].files[0].size = 1027
	m.Refresh()
	if line := lineOf(t, m, "src"); !strings.Contains(line, " 1097K") {
		t.Errorf("the total didn't change: %q", line)
	}
	if line := lineOf(t, m, "rows"); !strings.Contains(line, " 2100K") {
		t.Errorf("the footer's total didn't change: %q", line)
	}
}

func TestSumSort(t *testing.T) {
	t.Parallel()

	m := newTable().FoldAll(false).SortBy(1, true)
	var got []string
	for _, line := range lines(m, 70, 14)[2:12] {
		name := strings.TrimLeft(line, "▾ ")
		got = append(got, name[:strings.IndexByte(name, ' ')])
	}
	want := "node_modules typescript tsc.js tsserver.js react src store.go main.go empty.go README.md"
	if s := strings.Join(got, " "); s != want {
		t.Fatalf("sorted as\n%s\nwant\n%s", s, want)
	}
}

// The footer adds up what the filter shows, and counts a file once even if its
// directory matches too.
func TestSumFiltered(t *testing.T) {
	t.Parallel()

	for query, want := range map[string]string{
		"store": "70K",   // one file
		"ts":    "900K",  // both of typescript's, or it and them
		"node":  "1000K", // a directory, whose files don't match
	} {
		m := newTable().Matcher(collection.Contains).Filter(query)
		if line := lineOf(t, m, "rows"); !strings.Contains(line, " "+want) {
			t.Errorf("%q adds up to %q, want %s", query, line, want)
		}
	}
}

// As the table narrows, the bars shrink before a number is cut.
func TestNarrow(t *testing.T) {
	t.Parallel()

	screen := strings.Join(lines(newTable(), 34, 8), "\n")
	for _, want := range []string{"SIZE", "1000K", "1100K", "SHARE"} {
		if !strings.Contains(screen, want) {
			t.Errorf("no %s in:\n%s", want, screen)
		}
	}
}

func TestShare(t *testing.T) {
	t.Parallel()

	s := &totals[*file, int]{own: size}
	rows := disk()
	s.add(rows, files)
	for _, c := range []struct {
		row  *file
		want string
	}{
		{rows[0], "<1%"},
		{rows[1], "91%"},          // of everything
		{rows[1].files[1], "90%"}, // of node_modules
		{rows[2].files[0], "28%"},
		{rows[2].files[1], "0%"},
		{&file{}, "0%"}, // not in the table
	} {
		if got := percent(s.share(c.row)); got != c.want {
			t.Errorf("%s is %s, want %s", c.row.name, got, c.want)
		}
	}

	// Without anything to share, there are no shares, rather than NaN.
	s.add([]*file{{name: "empty"}}, files)
	for row := range s.of {
		if got := s.share(row); got != 0 {
			t.Errorf("an empty row has a share of %v", got)
		}
	}
	// It works in a table without children, too.
	s.add(rows[:1], nil)
	if got := s.share(rows[0]); got != 1 {
		t.Errorf("the only row has a share of %v", got)
	}
}

func TestBar(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		share float64
		want  string
	}{{0, ""}, {0.001, "▏"}, {0.25, "█"}, {0.5, "██"}, {0.53, "██▏"}, {0.99, "████"}, {1, "████"}} {
		if got := bar(c.share, 4); got != c.want {
			t.Errorf("bar(%v) = %q, want %q", c.share, got, c.want)
		}
	}
	if got := bar(0.5, 0); got != "" {
		t.Errorf("a bar with no room is %q", got)
	}
}

func TestLooks(t *testing.T) {
	t.Parallel()

	heat := func(share float64) style.Tone {
		if share >= 0.5 {
			return style.Warning
		}
		return style.Success
	}
	open := func(cols ...table.Column[*file]) *table.Model[*file] {
		cols = append([]table.Column[*file]{
			table.NewColumn("NAME", func(f *file) string { return f.name }).Sortable().Pin(),
			Sum("SIZE", size, nil),
		}, cols...)
		return New(files, cols...).Key(func(f *file) string { return f.name }).SetRows(disk()).
			SetExpanded("node_modules", true).SortBy(1, true)
	}
	depths := []struct {
		name  string
		theme *style.Theme
	}{
		{"true-color", style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"),
		}, style.DepthTrue))},
		{"16-colors", style.Default()},
		{"no-color", style.New(style.Derive(style.Colors{}, style.DepthNone))},
	}
	for _, v := range []struct {
		name string
		m    func() *table.Model[*file]
	}{
		{"bars", func() *table.Model[*file] { return open(Share("SHARE", size, nil)) }},
		{"heat", func() *table.Model[*file] { return open(Share("SHARE", size, heat)).Guides(collection.GuideRounded) }},
		{"plain", func() *table.Model[*file] { return open(Share("SHARE", size, nil).Render(nil).Align(lipgloss.Right)) }},
		{"inverted", func() *table.Model[*file] { return open(Share("SHARE", size, heat)).Look(table.Inverted) }},
	} {
		for _, d := range depths {
			t.Run(v.name+"-"+d.name, func(t *testing.T) {
				t.Parallel()
				r := bloom.New(bloom.WithTheme(d.theme))
				snapshot.RequireEqual(t, r.Render(50, 10, v.m()), snapshot.WithSpinners(true))
				snapshot.RequireEqual(t, r.Render(24, 8, v.m()), snapshot.WithSpinners(true), snapshot.WithSuffix("narrow"))
			})
		}
	}
}

// BenchmarkRefresh reads 100,000 rows again and adds them up.
func BenchmarkRefresh(b *testing.B) {
	var top []*file
	for i := range 100 {
		dir := &file{name: "dir" + strconv.Itoa(i)}
		for j := range 999 {
			dir.files = append(dir.files, &file{name: dir.name + "/" + strconv.Itoa(j), size: i * j})
		}
		top = append(top, dir)
	}
	m := newTable().SetRows(top).SortBy(1, true)
	b.ReportAllocs()
	for b.Loop() {
		m.Refresh()
	}
}

func TestSticky(t *testing.T) {
	t.Parallel()

	// The branches that the top row is in stay under the column titles, with
	// their cells.
	m := newTable().Sticky(true).
		SetExpanded("node_modules", true).SetExpanded("typescript", true).SetExpanded("src", true)
	m.Reveal("tsserver.js")
	got := lines(m, 70, 8)
	for i, want := range []string{"NAME", "──", "node_modules", "typescript"} {
		if !strings.Contains(got[i], want) {
			t.Fatalf("line %d isn't %s:\n%s", i, want, strings.Join(got, "\n"))
		}
	}
	if !strings.Contains(got[2], "1000K") || !strings.Contains(got[3], "900K") {
		t.Fatalf("the branches at the top lost their sizes:\n%s", strings.Join(got, "\n"))
	}
}
