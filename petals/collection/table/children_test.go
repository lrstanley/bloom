// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// kids returns the services inside each of the nested tests' services.
func kids() map[string][]*svc {
	return map[string][]*svc{
		"api-gateway": {
			{"router", "running", "mara", "eu-west", 40},
			{"limiter", "degraded", "joel", "eu-west", 22},
		},
		"router":       {{"cache", "running", "priya", "eu-west", 5}},
		"search-index": {{"shard", "running", "tomas", "ap-south", 48}},
	}
}

// nestedTable is [newTable] with some services inside others.
func nestedTable() *Model[*svc] {
	inside := kids()
	return newTable().Children(func(s *svc) []*svc { return inside[s.Name] })
}

// shownNames returns the names of the rows shown, each with a "-" before it
// for each row it's inside.
func shownNames(m *Model[*svc]) []string {
	var out []string
	for i := range m.rows.Len() {
		r := m.rows.Row(i)
		out = append(out, strings.Repeat("-", r.Depth)+r.Key)
	}
	return out
}

func requireShown(t *testing.T, m *Model[*svc], want ...string) {
	t.Helper()
	if got := shownNames(m); !slices.Equal(got, want) {
		t.Fatalf("shows %v, want %v", got, want)
	}
}

func requireCursor(t *testing.T, m *Model[*svc], want string) {
	t.Helper()
	if _, k, _ := m.CursorRow(); k != want {
		t.Fatalf("the cursor is on %q, want %q", k, want)
	}
}

func TestChildren(t *testing.T) {
	t.Parallel()

	m := nestedTable()
	if len(m.Rows()) != 6 {
		t.Fatalf("%d rows given, want 6", len(m.Rows()))
	}
	if _, all := m.Matched(); all != 10 {
		t.Fatalf("%d rows in all, want 10", all)
	}
	requireShown(t, m, "api-gateway", "auth-service", "billing-worker", "search-index", "notifier", "ledger-sync")

	m.SetExpanded("api-gateway", true).SetExpanded("router", true)
	if !m.Expanded("router") || m.Expanded("search-index") {
		t.Fatal("wrong rows are expanded")
	}
	requireShown(t, m, "api-gateway", "-router", "--cache", "-limiter",
		"auth-service", "billing-worker", "search-index", "notifier", "ledger-sync")

	// Rows are sorted among their siblings, and the order given comes back.
	m.SortBy(4, false)
	requireShown(t, m, "notifier", "ledger-sync", "auth-service", "search-index",
		"api-gateway", "-limiter", "-router", "--cache", "billing-worker")
	m.SortBy(-1, false)
	requireShown(t, m, "api-gateway", "-router", "--cache", "-limiter",
		"auth-service", "billing-worker", "search-index", "notifier", "ledger-sync")

	// The same rows read again stay expanded, and the cursor stays put.
	m.Reveal("cache")
	m.SetRows(svcs())
	requireCursor(t, m, "cache")
	at, _, _ := m.cursorEntry()
	if e := m.event(at); e.Row.Name != "cache" || e.Index != 2 {
		t.Fatalf("the event is for %q at %d", e.Row.Name, e.Index)
	}

	// Without children, the table is flat again.
	m.Children(nil)
	requireShown(t, m, "api-gateway", "auth-service", "billing-worker", "search-index", "notifier", "ledger-sync")
}

// Nesting must not write to the rows the program gave.
func TestChildrenKeepRowsGiven(t *testing.T) {
	t.Parallel()

	rows := svcs()
	m := nestedTable().SetRows(rows[:2]).SortBy(4, false)
	m.FoldAll(false)
	for i, s := range svcs() {
		if rows[i].Name != s.Name {
			t.Fatalf("row %d is now %s, want %s", i, rows[i].Name, s.Name)
		}
	}
}

func TestChildrenKeys(t *testing.T) {
	t.Parallel()

	t.Run("row", func(t *testing.T) {
		t.Parallel()
		m := nestedTable()
		u := newUI(t, m, 80, 14)
		u.keys("right")
		requireShown(t, m, "api-gateway", "-router", "-limiter",
			"auth-service", "billing-worker", "search-index", "notifier", "ledger-sync")
		requireCursor(t, m, "api-gateway")
		u.keys("right") // into it
		requireCursor(t, m, "router")
		u.keys("right", "right")
		requireCursor(t, m, "cache")
		u.keys("right") // nothing inside
		requireCursor(t, m, "cache")
		u.keys("left") // out to its parent
		requireCursor(t, m, "router")
		u.keys("left") // which collapses
		requireCursor(t, m, "router")
		if m.Expanded("router") {
			t.Fatal("left didn't collapse the router")
		}
		u.keys("left", "left")
		requireCursor(t, m, "api-gateway")
		requireShown(t, m, "api-gateway", "auth-service", "billing-worker", "search-index", "notifier", "ledger-sync")
	})
	t.Run("scrolled", func(t *testing.T) {
		t.Parallel()
		// Where the columns don't fit, right scrolls them once the branch is
		// expanded, and left scrolls back before it leaves the row.
		m := nestedTable()
		u := newUI(t, m, 26, 14)
		u.keys("right", "down", "down", "right")
		requireCursor(t, m, "limiter")
		if !m.laid.left {
			t.Fatal("right didn't scroll the columns")
		}
		u.keys("left")
		requireCursor(t, m, "limiter")
		if m.laid.left {
			t.Fatal("left didn't scroll the columns back")
		}
		u.keys("left")
		requireCursor(t, m, "api-gateway")
	})
	t.Run("cell", func(t *testing.T) {
		t.Parallel()
		m := nestedTable().Cursor(CursorCell)
		u := newUI(t, m, 80, 14)
		u.keys("right")
		if !m.Expanded("api-gateway") || m.CursorColumn() != 0 {
			t.Fatal("right in the first column didn't expand the row")
		}
		u.keys("right")
		if m.CursorColumn() != 1 {
			t.Fatalf("the cursor is in column %d, want 1", m.CursorColumn())
		}
		u.keys("left")
		if m.CursorColumn() != 0 || !m.Expanded("api-gateway") {
			t.Fatal("left from the second column should only move the cursor")
		}
		u.keys("left")
		if m.Expanded("api-gateway") {
			t.Fatal("left in the first column didn't collapse the row")
		}
	})
	t.Run("fold", func(t *testing.T) {
		t.Parallel()
		m := nestedTable()
		u := newUI(t, m, 80, 14)
		u.keys("z")
		if !m.Expanded("api-gateway") {
			t.Fatal("z didn't expand the row")
		}
		u.keys("down", "down", "z") // from a row inside it
		requireCursor(t, m, "api-gateway")
		if m.Expanded("api-gateway") {
			t.Fatal("z didn't collapse the parent")
		}
		u.keys("Z")
		if n := m.rows.Len(); n != 10 {
			t.Fatalf("Z shows %d rows, want 10", n)
		}
		u.keys("down", "down")
		requireCursor(t, m, "cache")
		u.keys("Z")
		requireCursor(t, m, "api-gateway")
		if n := m.rows.Len(); n != 6 {
			t.Fatalf("Z shows %d rows, want 6", n)
		}
	})
	t.Run("nothing to do", func(t *testing.T) {
		t.Parallel()
		// A key that would do nothing isn't used, so the program can have it.
		m := nestedTable()
		u := newUI(t, m, 80, 14)
		u.keys("down")
		for _, k := range []string{"left", "right", "z"} {
			if _, used := u.root.Key(press(k)); used {
				t.Errorf("%s was used on a row without children", k)
			}
		}
	})
}

func TestExpandMsg(t *testing.T) {
	t.Parallel()

	m := nestedTable()
	u := newUI(t, m, 80, 14)
	msg, ok := find[ExpandMsg[*svc]](u.keys("enter"))
	if !ok || !msg.Expanded || msg.Key != "api-gateway" || msg.Row.Name != "api-gateway" {
		t.Fatalf("enter sent %+v, %v", msg, ok)
	}
	if _, ok = find[ActivateMsg[*svc]](u.keys("down", "down", "down", "enter")); !ok {
		t.Fatal("enter didn't activate a row without children")
	}

	var got []string
	m.OnExpand(func(msg ExpandMsg[*svc]) tea.Cmd {
		got = append(got, fmt.Sprint(msg.Key, " ", msg.Expanded))
		return nil
	})
	m.SetExpanded("search-index", true)
	m.FoldAll(true)
	m.Reveal("cache")
	if len(got) != 0 {
		t.Fatalf("OnExpand ran for the program's own changes: %v", got)
	}
	u.keys("left", "left")
	if want := []string{"router false"}; !slices.Equal(got, want) {
		t.Fatalf("OnExpand got %v, want %v", got, want)
	}
}

func TestChildrenMouse(t *testing.T) {
	t.Parallel()

	m := nestedTable()
	u := newUI(t, m, 80, 14)
	x, y := at(u.draw(), "▸ search-index")
	if x < 0 {
		t.Fatalf("no arrow:\n%s", u.draw())
	}
	// Two quick clicks on the arrow are two clicks, not a double click.
	u.click(x, y)
	requireCursor(t, m, "search-index")
	if !m.Expanded("search-index") {
		t.Fatal("a click on the arrow didn't expand the row")
	}
	u.click(x, y)
	if m.Expanded("search-index") {
		t.Fatal("a second click on the arrow didn't collapse the row")
	}
	// With a cell cursor, a click elsewhere on the row only moves the cursor.
	m.Cursor(CursorCell)
	u.draw()
	u.click(x+4, y)
	if m.Expanded("search-index") {
		t.Fatal("a click on a cell expanded the row")
	}
	u.click(x, y)
	if !m.Expanded("search-index") {
		t.Fatal("a click on the arrow didn't expand the row, with a cell cursor")
	}
}

func TestChildrenFilter(t *testing.T) {
	t.Parallel()

	m := nestedTable().Footer(true)
	m.Filter("cache")
	requireShown(t, m, "api-gateway", "-router", "--cache")
	if n, all := m.Matched(); n != 1 || all != 10 {
		t.Fatalf("%d of %d match, want 1 of 10", n, all)
	}
	// The footer adds up the matches, not the rows they're inside.
	if screen := newUI(t, m, 80, 10).draw(); !strings.Contains(screen, "Σ 5%") {
		t.Fatalf("wrong footer:\n%s", screen)
	}
	m.Filter("")
	requireShown(t, m, "api-gateway", "auth-service", "billing-worker", "search-index", "notifier", "ledger-sync")
}

func TestChildrenSelection(t *testing.T) {
	t.Parallel()

	m := nestedTable().Selection(SelectMultiple)
	u := newUI(t, m, 80, 14)
	u.keys("space")
	got := m.Selected()
	slices.Sort(got)
	if want := []string{"api-gateway", "cache", "limiter", "router"}; !slices.Equal(got, want) {
		t.Fatalf("marked %v, want %v", got, want)
	}
}

func TestChildrenEdit(t *testing.T) {
	t.Parallel()

	m := nestedTable().Cursor(CursorCell).SetCursorColumn(2)
	var row string
	m.OnEdit(func(msg EditMsg[*svc]) tea.Cmd { row = msg.Row.Name + "=" + msg.Value; return nil })
	m.Reveal("cache")
	u := newUI(t, m, 80, 14)
	u.keys("e", "s", "enter")
	if row != "cache=priyas" {
		t.Fatalf("edited %q", row)
	}
}

// Rows in groups aren't inside other rows, for a program that draws them.
func TestGroupedPartsDontNest(t *testing.T) {
	t.Parallel()

	m := newTable().GroupBy(func(s *svc) string { return s.Region })
	bloom.New().Render(40, 12, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return m.Parts(ctx, Sizes{}).Rows(func(r Row[*svc]) bloom.Child {
			if g := r.Guides(collection.GuideLines); r.Depth != 0 || r.Branch || g != "" {
				t.Errorf("%q has depth %d and guides %q", r.Key, r.Depth, g)
			}
			return bloom.Text(r.Key)
		})
	}))
}

// GroupBy has no effect on rows that nest, and comes back without them.
func TestChildrenOverGroups(t *testing.T) {
	t.Parallel()

	m := nestedTable().GroupBy(func(s *svc) string { return s.Region })
	requireShown(t, m, "api-gateway", "auth-service", "billing-worker", "search-index", "notifier", "ledger-sync")
	m.Children(nil).SetRows(svcs()[:3]) // and in again, from groups
	m.Children(func(s *svc) []*svc { return kids()[s.Name] }).SetRows(svcs())
	m.Fold("eu-west", true).FoldAll(true)
	requireShown(t, m, "api-gateway", "auth-service", "billing-worker", "search-index", "notifier", "ledger-sync")
	m.Children(nil)
	if len(m.heads) != 3 {
		t.Fatalf("%d groups, want 3", len(m.heads))
	}
}

// The first column is as wide as its values with their indent, whichever
// rows are expanded, so expanding a row doesn't move the other columns.
func TestChildrenWidth(t *testing.T) {
	t.Parallel()

	name := strings.Repeat("x", 20)
	inside := map[string][]*svc{"api-gateway": {{Name: "a"}}, "a": {{Name: name}}}
	m := newTable().Children(func(s *svc) []*svc { return inside[s.Name] })
	u := newUI(t, m, 100, 14)
	before, _ := at(u.draw(), "STATUS")
	m.FoldAll(false)
	screen := u.draw()
	if after, _ := at(screen, "STATUS"); after != before {
		t.Fatalf("STATUS moved from %d to %d", before, after)
	}
	if !strings.Contains(screen, name) {
		t.Fatalf("the deepest name is cut:\n%s", screen)
	}
	// In a narrow table the indent gives way to the text.
	if screen = newUI(t, m, 18, 14).draw(); !strings.Contains(screen, "xxxxx") {
		t.Fatalf("the deepest name isn't readable:\n%s", screen)
	}
}

// A table that could nest rows, but has none that do, is a flat one.
func TestChildrenNone(t *testing.T) {
	t.Parallel()

	m := newTable().Children(func(*svc) []*svc { return nil })
	if got, want := newUI(t, m, 80, 10).draw(), newUI(t, newTable(), 80, 10).draw(); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

// Expanding a row that the filter matched shows more rows, and the footer
// adds those up too.
func TestChildrenFooter(t *testing.T) {
	t.Parallel()

	m := nestedTable().Footer(true).Matcher(collection.Contains).Filter("search")
	u := newUI(t, m, 80, 10)
	if screen := u.draw(); !strings.Contains(screen, "Σ 48%") {
		t.Fatalf("wrong footer:\n%s", screen)
	}
	u.keys("enter")
	if screen := u.draw(); !strings.Contains(screen, "shard") || !strings.Contains(screen, "Σ 96%") {
		t.Fatalf("wrong footer after expanding:\n%s", screen)
	}
}

func TestPrepare(t *testing.T) {
	t.Parallel()

	n := 0
	inside := kids()
	col := NewColumn("OF", func(*svc) string { return strconv.Itoa(n) }).
		Prepare(func(rows []*svc, children func(*svc) []*svc) {
			n = len(rows)
			if children != nil {
				n += 100
			}
		})
	m := New(col).SetRows(svcs())
	if screen := newUI(t, m, 20, 5).draw(); !strings.Contains(screen, "6") {
		t.Fatalf("Prepare didn't run before the values were read:\n%s", screen)
	}
	m.Children(func(s *svc) []*svc { return inside[s.Name] })
	if n != 106 {
		t.Fatalf("Prepare counted %d, want 106", n)
	}
}

// A program that draws the table itself has what it needs to draw the tree.
func TestChildrenParts(t *testing.T) {
	t.Parallel()

	m := nestedTable()
	m.SetExpanded("api-gateway", true)
	view := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		p := m.Parts(ctx, Sizes{Indent: 2, Branch: 2})
		return p.Rows(func(r Row[*svc]) bloom.Child {
			mark := " "
			if r.Branch {
				mark = pick(r.Expanded, "-", "+")
			}
			return bloom.Row(
				bloom.Text(r.Guides(collection.GuideLines)),
				bloom.Text(mark).On(r.ExpandHandlers()...),
				bloom.Text(r.Row.Name),
			)
		})
	})
	root := bloom.New()
	frame := func() string { return root.Render(40, 10, view) }
	if screen := frame(); !strings.Contains(screen, "├─+router") || !strings.Contains(screen, "└─ limiter") {
		t.Fatalf("wrong tree:\n%s", screen)
	}
	x, y := at(frame(), "+router")
	for _, msg := range []tea.Msg{
		tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft},
	} {
		msgs(root.Update(msg))
	}
	if !m.Expanded("router") {
		t.Fatal("the program's own arrow didn't expand the row")
	}
}

func TestChildrenLooks(t *testing.T) {
	t.Parallel()

	open := func() *Model[*svc] {
		m := nestedTable().Footer(true).SetExpanded("api-gateway", true).SetExpanded("router", true)
		m.Reveal("router")
		return m
	}
	for _, v := range []struct {
		name string
		m    *Model[*svc]
	}{
		{"arrows", open()},
		{"lines", open().Guides(collection.GuideLines)},
		{"rounded-marks", open().Guides(collection.GuideRounded).Selection(SelectMultiple).SetSelected("cache", "auth-service")},
		{"comfortable", open().Guides(collection.GuideRounded).Density(Comfortable)},
		{"inverted", open().Guides(collection.GuideLines).Look(Inverted)},
		{"cell", open().Guides(collection.GuideLines).Cursor(CursorCell)},
		{"filter", open().Guides(collection.GuideLines).Filter("cache")},
		{"details", open().Guides(collection.GuideLines).Density(Comfortable).
			Detail(func(s *svc) bloom.Child { return bloom.Text("owned by " + s.Owner) }).Open("router", true)},
	} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, draw(v.m, 70, 24, -1))
			snapshot.RequireEqual(t, draw(v.m, 24, 14, -1), snapshot.WithSuffix("narrow"))
		})
	}
}

// The tree reads with shades, without them, and without any color.
func TestChildrenDepths(t *testing.T) {
	t.Parallel()

	for _, d := range []struct {
		name  string
		theme *style.Theme
	}{
		{"true-color", style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"),
		}, style.DepthTrue))},
		{"16-colors", style.New(style.Derive(style.Colors{}, style.Depth16))},
		{"no-color", style.New(style.Derive(style.Colors{}, style.DepthNone))},
	} {
		t.Run(d.name, func(t *testing.T) {
			t.Parallel()
			m := nestedTable().Guides(collection.GuideLines).SetExpanded("api-gateway", true)
			m.Reveal("router")
			snapshot.RequireEqual(t, drawOn(d.theme, m, 60, 12, -1))
			m.Cursor(CursorCell).Filter("cache")
			snapshot.RequireEqual(t, drawOn(d.theme, m, 60, 12, -1), snapshot.WithSuffix("filter"))
		})
	}
}
