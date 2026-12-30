// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

func byRegion(s *svc) string { return s.Region }

func TestFold(t *testing.T) {
	t.Parallel()

	m := newTable().GroupBy(byRegion).Footer(true)
	u := newUI(t, m, 60, 14)
	// z on a row folds its group and moves the cursor to the group's heading.
	// The footer still counts the rows inside.
	u.keys("z")
	screen := u.draw()
	if g, ok := m.onHeading(); !ok || g != "eu-west" || !m.Folded("eu-west") {
		t.Fatalf("cursor on %q, folded %v; want eu-west's heading, folded", g, m.Folded("eu-west"))
	}
	if strings.Contains(screen, "billing-worker") || !strings.Contains(screen, "▸ eu-west · 3") ||
		!strings.Contains(screen, "6 rows") || !strings.Contains(screen, "Σ 247%") {
		t.Fatalf("eu-west isn't folded, or the footer lost its rows:\n%s", screen)
	}
	// On the heading, right shows the group's rows, left folds it again, and
	// enter toggles it.
	u.keys("right")
	if m.Folded("eu-west") || !strings.Contains(u.draw(), "billing-worker") {
		t.Fatalf("right didn't show eu-west's rows:\n%s", u.draw())
	}
	u.keys("left")
	if !m.Folded("eu-west") {
		t.Fatal("left didn't fold eu-west")
	}
	u.keys("enter")
	if m.Folded("eu-west") {
		t.Fatal("enter didn't show eu-west's rows")
	}
	// Z folds every group, and a second Z shows them all.
	u.keys("Z")
	if got := names(m); len(got) != 0 {
		t.Fatalf("Z left rows shown: %v", got)
	}
	u.keys("Z")
	if got := names(m); len(got) != 6 {
		t.Fatalf("Z again showed %v", got)
	}
	// A click on a heading folds it.
	x, y := at(u.draw(), "us-east · 2")
	u.click(x, y)
	if !m.Folded("us-east") || strings.Contains(u.draw(), "auth-service") {
		t.Fatalf("a click didn't fold us-east:\n%s", u.draw())
	}
	// A second click straight after shows its rows again. This also holds with
	// SelectMultiple, where two quick clicks count as a double click on a row.
	m.Selection(SelectMultiple)
	x, y = at(u.draw(), "us-east · 2")
	u.click(x, y)
	if m.Folded("us-east") {
		t.Fatalf("a second click didn't show us-east's rows:\n%s", u.draw())
	}
	u.click(x, y)
	if !m.Folded("us-east") {
		t.Fatalf("a third click didn't fold us-east:\n%s", u.draw())
	}
	// The filter shows the rows it matches in a folded group, under the group's
	// heading.
	m.Filter("notif")
	if got := names(m); !slices.Equal(got, []string{"notifier"}) {
		t.Fatalf("filter shows %v, want notifier", got)
	}
	m.ClearFilter()
	// The group stays folded when the rows are given again.
	m.SetRows(svcs())
	if !m.Folded("us-east") || slices.Contains(names(m), "auth-service") {
		t.Fatalf("us-east unfolded with new rows: %v", names(m))
	}
}

func TestFoldKeysOnly(t *testing.T) {
	t.Parallel()

	// On a heading, left and right are the table's own keys. The collection's
	// expand and collapse keys must be off, so help doesn't list them.
	m := newTable().GroupBy(byRegion)
	u := newUI(t, m, 60, 14)
	u.keys("up")
	for _, sc := range u.root.Bindings() {
		for _, b := range sc.Bindings {
			if (b.ID == "collection.expand" || b.ID == "collection.collapse") && b.Enabled() {
				t.Fatalf("%s is on", b.ID)
			}
		}
	}
}

func TestFoldBeforeGroups(t *testing.T) {
	t.Parallel()

	m := newTable().Fold("ap-south", true).GroupBy(byRegion)
	if got := names(m); slices.Contains(got, "search-index") || len(got) != 5 {
		t.Fatalf("ap-south isn't folded: %v", got)
	}
}

func TestMarkGroup(t *testing.T) {
	t.Parallel()

	var sel SelectMsg
	m := newTable().GroupBy(byRegion).Selection(SelectMultiple).
		OnSelect(func(msg SelectMsg) tea.Cmd { sel = msg; return nil })
	u := newUI(t, m, 60, 14)
	// Space on a heading marks its rows. Only the rows count as selected, not
	// the heading.
	u.keys("up")
	if g, ok := m.onHeading(); !ok || g != "eu-west" {
		r, _ := m.Collection().Cursor()
		t.Fatalf("cursor on %q, want eu-west's heading", r.Key)
	}
	u.keys("space")
	want := []string{"api-gateway", "billing-worker", "ledger-sync"}
	if got := m.Selected(); !slices.Equal(got, want) {
		t.Fatalf("selected %v, want %v", got, want)
	}
	if !slices.Equal(sel.Keys, want) {
		t.Fatalf("OnSelect had %v, want %v", sel.Keys, want)
	}
	if screen := u.draw(); !strings.Contains(screen, "3 selected") || !strings.Contains(screen, "■ ▾ eu-west") {
		t.Fatalf("not 3 selected, with the heading marked:\n%s", screen)
	}
	// Unmarking one of the rows leaves the heading partly marked.
	u.keys("down", "space")
	if screen := u.draw(); !strings.Contains(screen, "▪ ▾ eu-west") || !strings.Contains(screen, "2 selected") {
		t.Fatalf("heading not partly marked:\n%s", screen)
	}
}

func TestMeasure(t *testing.T) {
	t.Parallel()

	rows := big(10)
	rows[9].Name = strings.Repeat("x", 40) // past the first 5 rows, which are measured
	m := New(columns()...).Key(func(s *svc) string { return s.Name }).Measure(5).SetRows(rows)
	if w := m.natural[0]; w >= 40 {
		t.Fatalf("measured %d from 5 rows, want the 10th left out", w)
	}
	m.Measure(0)
	if w := m.natural[0]; w != 40 {
		t.Fatalf("measured %d from every row, want 40", w)
	}
}

func TestJoined(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope
	m := newTable().Styles(DefaultStyles(sc)).Ruled(true).Boxed(true).Joined(true).Footer(true)
	lines := strings.Split(newUI(t, m, 60, 14).draw(), "\n")
	top, head, foot := lines[0], lines[2], lines[len(lines)-3]
	if !strings.Contains(top, "┬") || !strings.HasPrefix(head, "├") || !strings.HasSuffix(head, "┤") ||
		!strings.HasPrefix(foot, "├") || !strings.Contains(foot, "┴") {
		t.Fatalf("lines not joined to the box:\n%s", strings.Join(lines, "\n"))
	}
	// The lines between columns continue under the last row, down to the
	// footer.
	if under := lines[len(lines)-4]; strings.Count(under, "│") < 4 {
		t.Fatalf("lines stop under the rows: %q", under)
	}

	// Without Joined, the lines don't connect to the box.
	m.Joined(false)
	if screen := newUI(t, m, 60, 14).draw(); strings.ContainsAny(screen, "├┤┬") {
		t.Fatalf("joined without Joined:\n%s", screen)
	}
}

// clock is a clock that a test moves forward by hand.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func TestShimmer(t *testing.T) {
	t.Parallel()

	if !anim.Animates() {
		t.Skip("motion is off")
	}
	c := &clock{now: time.Unix(0, 0)}
	m := New(columns()...).Footer(true).Styles(DefaultStyles(style.Default().Scope)).Shimmer(true)
	m.shimmer = anim.NewTicker(anim.FPS(20), anim.Clock(c.Now))
	u := newUI(t, m, 50, 8)
	cmd := m.Loading(true)
	if cmd == nil {
		t.Fatal("no command to shimmer")
	}
	if strings.Contains(u.draw(), "▒") {
		t.Fatal("shining before a frame")
	}
	// After one frame, the band has come in from the left.
	c.add(400 * time.Millisecond)
	next, used := m.Update(cmd(), nil)
	if !used || next == nil {
		t.Fatal("the frame wasn't taken, or asked for no next")
	}
	if screen := u.draw(); !strings.Contains(screen, "▒") {
		t.Fatalf("no shine:\n%s", screen)
	}
	// Once there are rows, the shimmer stops.
	m.SetRows(svcs())
	c.add(50 * time.Millisecond)
	if last, _ := m.Update(next(), nil); last != nil {
		t.Fatal("still shimmering with rows")
	}
}

func TestContext(t *testing.T) {
	t.Parallel()

	var got []ContextMsg[*svc]
	m := newTable().GroupBy(byRegion).Footer(true).OnContext(func(msg ContextMsg[*svc]) tea.Cmd {
		got = append(got, msg)
		return nil
	})
	u := newUI(t, m, 60, 16)
	last := func(target Target) ContextMsg[*svc] {
		t.Helper()
		if len(got) == 0 || got[len(got)-1].Target != target {
			t.Fatalf("got %+v, want target %d", got, target)
		}
		return got[len(got)-1]
	}

	screen := u.draw()
	x, y := at(screen, "STATUS")
	u.rightClick(x, y)
	if e := last(TargetHeader); e.Column != 1 || e.Key != "" || e.X != x || e.Y != y {
		t.Fatalf("header: %+v", e)
	}
	x, y = at(screen, "ledger-sync")
	u.rightClick(x, y)
	if e := last(TargetRow); e.Key != "ledger-sync" || e.Group != "eu-west" || cursorKey(m) != "ledger-sync" {
		t.Fatalf("row: %+v, cursor on %q", e, cursorKey(m))
	}
	x, y = at(screen, "us-east · 2")
	u.rightClick(x, y)
	if e := last(TargetGroup); e.Group != "us-east" || e.Key != "" {
		t.Fatalf("group: %+v", e)
	}
	x, y = at(screen, "Σ 247%")
	u.rightClick(x, y)
	if e := last(TargetFooter); e.Column != 4 {
		t.Fatalf("footer: %+v", e)
	}
	x, y = at(screen, "6 rows")
	u.rightClick(x, y-3) // the empty room under the rows
	last(TargetEmpty)

	// With a cell cursor, a right click on a cell moves the cursor to it, and
	// OnMove gets both its row and its column.
	m.Cursor(CursorCell)
	var moved Event[*svc]
	m.OnMove(func(e Event[*svc]) tea.Cmd { moved = e; return nil })
	x, y = at(u.draw(), "joel")
	u.rightClick(x, y)
	if moved.Key != "auth-service" || moved.Column != 2 {
		t.Fatalf("moved: %+v", moved)
	}
	cx, cy := at(u.draw(), "auth-service")
	u.rightClick(cx, cy) // another cell of the same row
	if moved.Key != "auth-service" || moved.Column != 0 {
		t.Fatalf("moved in the row: %+v", moved)
	}
	u.rightClick(x, y)
	if e := last(TargetCell); e.Key != "auth-service" || e.Column != 2 || m.CursorColumn() != 2 {
		t.Fatalf("cell: %+v, column %d", e, m.CursorColumn())
	}
	// The menu key opens the menu of the cell under the cursor. The menu goes
	// on the line below, at the start of the cell, which is its padding rather
	// than its text.
	u.keys("shift+f10")
	if e := last(TargetCell); e.Key != "auth-service" || e.Column != 2 || e.X != x-1 || e.Y != y+1 {
		t.Fatalf("key: %+v, want under %d,%d", e, x-1, y)
	}

	// Without OnContext, the menu key does nothing, and a right click only
	// moves the cursor.
	m.OnContext(nil)
	n := len(got)
	u.keys("shift+f10")
	x, y = at(u.draw(), "ledger-sync")
	u.rightClick(x, y)
	if len(got) != n {
		t.Fatalf("context without OnContext: %+v", got[n:])
	}
	if cursorKey(m) != "ledger-sync" || m.CursorColumn() != 0 {
		t.Fatalf("cursor on %q, column %d", cursorKey(m), m.CursorColumn())
	}
}

func TestScrollbar(t *testing.T) {
	t.Parallel()

	m := New(columns()...).Key(func(s *svc) string { return s.Name }).SetRows(big(8)).Footer(true).
		Ruled(true).Boxed(true).Joined(true)
	u := newUI(t, m, 50, 10)
	// right returns the last character of each line, where the border and its
	// scrollbar are.
	right := func() []string {
		lines := strings.Split(u.draw(), "\n")
		out := make([]string, len(lines))
		for i, line := range lines {
			r := []rune(line)
			out[i] = string(r[len(r)-1])
		}
		return out
	}
	// The scrollbar is on the border only beside the rows, lines 3 to 6, and
	// not beside the header or the footer.
	want := []string{"╮", "│", "┤", "┃", "┃", "│", "│", "┤", "│", "╯"}
	if got := right(); !slices.Equal(got, want) {
		t.Fatalf("right border %q, want %q:\n%s", got, want, u.draw())
	}

	// The program can read where the rows are scrolled to, and set it.
	v, ok := m.Scrolled(u.root.Frame())
	if !ok || v.First != 0 || v.Visible != 4 || v.Count != 8 {
		t.Fatalf("scrolled %+v, %v; want the first 4 of 8", v, ok)
	}
	m.ScrollTo(4, u.root.Frame())
	want = []string{"╮", "│", "┤", "│", "│", "┃", "┃", "┤", "│", "╯"}
	if got := right(); !slices.Equal(got, want) {
		t.Fatalf("scrolled to the end, right border %q, want %q:\n%s", got, want, u.draw())
	}
	if end, _ := m.Scrolled(u.root.Frame()); end.First != 4 || cursorKey(m) != "service-4" {
		t.Fatalf("scrolled %+v, cursor on %q; want from 4, the cursor along", end, cursorKey(m))
	}

	// When hidden, the scrollbar is left out, for the program to place.
	m.HideScrollbar(true)
	if strings.Contains(u.draw(), "┃") {
		t.Fatalf("a scrollbar while hidden:\n%s", u.draw())
	}
}

func TestFooterOptional(t *testing.T) {
	t.Parallel()

	// The CPU column has a footer, so the line shows until it's turned off.
	m := newTable()
	if !strings.Contains(newUI(t, m, 60, 12).draw(), "Σ 247%") {
		t.Fatal("no footer for CPU's")
	}
	if screen := newUI(t, m.Footer(false), 60, 12).draw(); strings.Contains(screen, "Σ") || strings.Contains(screen, "6 rows") {
		t.Fatalf("a footer, turned off:\n%s", screen)
	}
	// If no column has a footer, the line shows only when it's turned on.
	plain := New(columns()[:2]...).Key(func(s *svc) string { return s.Name }).SetRows(svcs())
	if strings.Contains(newUI(t, plain, 60, 12).draw(), "6 rows") {
		t.Fatal("a footer not asked for")
	}
	if !strings.Contains(newUI(t, plain.Footer(true), 60, 12).draw(), "6 rows") {
		t.Fatal("no footer, asked for")
	}
}

func TestSticky(t *testing.T) {
	t.Parallel()

	// The heading of the group stays under the column titles.
	m := newTable().GroupBy(byRegion).Sticky(true)
	u := newUI(t, m, 60, 7)
	u.keys("down", "down")
	screen := u.draw()
	lines := strings.Split(screen, "\n")
	if !strings.Contains(lines[0], "NAME") || !strings.Contains(lines[2], "▾ eu-west · 3") ||
		strings.Contains(screen, "api-gateway") {
		t.Fatalf("eu-west's heading isn't under the titles, over its first row:\n%s", screen)
	}
	if _, k, _ := m.CursorRow(); k != "ledger-sync" || !strings.Contains(screen, k) {
		t.Fatalf("cursor on %s, want ledger-sync, in sight:\n%s", k, screen)
	}
	// A click on it folds the group, as it does in its usual place.
	u.click(at(screen, "eu-west · 3"))
	if screen = u.draw(); !m.Folded("eu-west") || !strings.Contains(screen, "▸ eu-west · 3") {
		t.Fatalf("a click didn't fold eu-west:\n%s", screen)
	}
}

func TestStickyDetail(t *testing.T) {
	t.Parallel()

	// A row kept at the top has no details under it. In its usual place, it
	// does.
	all := svcs()
	m := New(columns()...).Key(func(s *svc) string { return s.Name }).SetRows(all[:1]).
		Children(func(s *svc) []*svc {
			if s == all[0] {
				return all[1:]
			}
			return nil
		}).
		Detail(func(s *svc) bloom.Child { return bloom.Text("about " + s.Name) }).
		Sticky(true).SetExpanded("api-gateway", true)
	m.ToggleOpen("api-gateway")
	u := newUI(t, m, 60, 7)
	if screen := u.draw(); !strings.Contains(screen, "about api-gateway") {
		t.Fatalf("api-gateway has no details:\n%s", screen)
	}
	u.keys("end")
	screen := u.draw()
	if !strings.Contains(strings.Split(screen, "\n")[2], "▾ api-gateway") || strings.Contains(screen, "about") ||
		!strings.Contains(screen, "ledger-sync") {
		t.Fatalf("want api-gateway at the top, without its details:\n%s", screen)
	}
}

func TestGroupAligned(t *testing.T) {
	t.Parallel()

	// A group's name starts where the first column's title and values do, and
	// its arrow is where the arrows of rows that open are.
	sc := style.Default().Scope
	for name, st := range map[string]Styles{
		"compact":     StylesFor(sc, Bar, Compact),
		"comfortable": StylesFor(sc, Bar, Comfortable),
		"arrow":       StylesFor(sc, Arrow, Compact),
	} {
		for _, mode := range []SelectionMode{SelectNone, SelectSingle, SelectMultiple} {
			for _, opens := range []bool{false, true} {
				m := newTable().GroupBy(byRegion).Styles(st).Selection(mode)
				if opens {
					m.Detail(func(*svc) bloom.Child { return bloom.Text("details") })
				}
				screen := newUI(t, m, 64, 24).draw()
				want, _ := at(screen, "NAME")
				group, y := at(screen, "eu-west · 3")
				row, _ := at(screen, "billing-worker")
				if group != want || row != want {
					t.Errorf("%s, selection %v, opens %v: the title starts at %d, the group at %d, and the row at %d:\n%s",
						name, mode, opens, want, group, row, screen)
				}
				lines := strings.Split(screen, "\n")
				arrow := strings.Index(lines[y], "▾")
				if _, ry := at(screen, "billing-worker"); opens && arrow != strings.Index(lines[ry], "▸") {
					t.Errorf("%s, selection %v: the arrows aren't in one column:\n%s", name, mode, screen)
				}
			}
		}
	}
}
