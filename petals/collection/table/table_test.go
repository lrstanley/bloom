// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// svc is a row of the tests' tables.
type svc struct {
	Name, Status, Owner, Region string
	CPU                         int
}

func svcs() []*svc {
	return []*svc{
		{"api-gateway", "running", "mara", "eu-west", 62},
		{"auth-service", "running", "joel", "us-east", 34},
		{"billing-worker", "degraded", "priya", "eu-west", 91},
		{"search-index", "deploying", "tomas", "ap-south", 48},
		{"notifier", "stopped", "-", "us-east", 0},
		{"ledger-sync", "running", "priya", "eu-west", 12},
	}
}

// columns returns the tests' columns:
//
//   - the name, which is pinned
//   - the status, which has a tone
//   - the owner, which can be edited
//   - the region, which is left out first
//   - the CPU, which is right aligned, with its sum in the footer
func columns() []Column[*svc] {
	return []Column[*svc]{
		NewColumn("NAME", func(s *svc) string { return s.Name }).Sortable().Pin(),
		NewColumn("STATUS", func(s *svc) string { return s.Status }).Sortable().Tone(func(s *svc) style.Tone {
			if s.Status == "degraded" {
				return style.Warning
			}
			return style.Success
		}),
		NewColumn("OWNER", func(s *svc) string { return s.Owner }).Editable(func(v string) error {
			if strings.Contains(v, " ") {
				return errors.New("one word")
			}
			return nil
		}),
		NewColumn("REGION", func(s *svc) string { return s.Region }).Sortable().Collapse(1),
		NewColumn("CPU", func(s *svc) string { return strconv.Itoa(s.CPU) + "%" }).Align(lipgloss.Right).
			Sort(func(a, b *svc) int { return a.CPU - b.CPU }).
			Footer(func(rows []*svc) string {
				n := 0
				for _, r := range rows {
					n += r.CPU
				}
				return "Σ " + strconv.Itoa(n) + "%"
			}),
	}
}

func newTable() *Model[*svc] {
	return New(columns()...).Key(func(s *svc) string { return s.Name }).SetRows(svcs())
}

// msgs runs cmd and any commands it batches, and returns their messages.
func msgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, msgs(c)...)
		}
		return out
	}
	if msg == nil {
		return nil
	}
	return []tea.Msg{msg}
}

// find returns the last message of type M in ms.
func find[M any](ms []tea.Msg) (M, bool) {
	for _, m := range slices.Backward(ms) {
		if v, ok := m.(M); ok {
			return v, true
		}
	}
	var zero M
	return zero, false
}

func press(s string) tea.KeyPressMsg {
	switch s {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "S", "Z":
		lower := rune(strings.ToLower(s)[0])
		return tea.KeyPressMsg{Code: lower, ShiftedCode: rune(s[0]), Mod: tea.ModShift, Text: s}
	case "shift+f10":
		return tea.KeyPressMsg{Code: tea.KeyF10, Mod: tea.ModShift}
	}
	r, _ := utf8.DecodeRuneInString(s)
	return tea.KeyPressMsg{Code: r, Text: s}
}

// ui is a table on screen in a Root, which routes its keys and the mouse.
type ui struct {
	t    *testing.T
	root *bloom.Root
	m    *Model[*svc]
	w, h int
}

func newUI(t *testing.T, m *Model[*svc], w, h int) *ui {
	t.Helper()
	u := &ui{t: t, root: bloom.New(), m: m, w: w, h: h}
	u.draw()
	return u
}

// draw draws the table without its styles, and trims the spaces at the ends
// of its lines.
func (u *ui) draw() string {
	lines := strings.Split(ansi.Strip(u.root.Render(u.w, u.h, u.m)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// keys presses each key in turn through the Root, and draws the table after
// each. It returns the messages of the commands they ran.
func (u *ui) keys(ks ...string) []tea.Msg {
	u.t.Helper()
	var out []tea.Msg
	for _, k := range ks {
		cmd, _ := u.root.Key(press(k))
		out = append(out, msgs(cmd)...)
		u.draw()
	}
	return out
}

// rightClick clicks the cell at x, y with the right button, and runs the
// commands that returns.
func (u *ui) rightClick(x, y int) {
	u.t.Helper()
	for _, msg := range []tea.Msg{
		tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight},
		tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseRight},
	} {
		msgs(u.root.Update(msg))
	}
	u.draw()
}

// at returns the cell where text first shows on screen, at its first
// character, or -1, -1 if it doesn't show.
func at(screen, text string) (x, y int) {
	for y, line := range strings.Split(screen, "\n") {
		if before, _, found := strings.Cut(line, text); found {
			return ansi.StringWidth(before), y
		}
	}
	return -1, -1
}

// click clicks the cell at x, y, and returns the messages of the commands it
// ran.
func (u *ui) click(x, y int) []tea.Msg {
	u.t.Helper()
	var out []tea.Msg
	for _, msg := range []tea.Msg{
		tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft},
	} {
		out = append(out, msgs(u.root.Update(msg))...)
	}
	u.draw()
	return out
}

// names returns the names of the rows shown, in the order shown.
func names(m *Model[*svc]) []string {
	var out []string
	for j := range m.Len() {
		r := m.Collection().Row(j)
		if e, ok := m.entryOf(r.Source, r.Index); ok && e.row >= 0 {
			out = append(out, m.data[e.row].Name)
		}
	}
	return out
}

func cursorKey(m *Model[*svc]) string {
	_, k, _ := m.CursorRow()
	return k
}

func TestSort(t *testing.T) {
	t.Parallel()

	u := newUI(t, newTable(), 60, 10)
	if got := cursorKey(u.m); got != "api-gateway" {
		t.Fatalf("starts on %q", got)
	}
	// Clicks on a title sort by its column, reverse the order, then restore the
	// order given. The cursor stays on its row.
	click := func() SortMsg {
		t.Helper()
		x := strings.Index(u.draw(), "CPU")
		msg, ok := find[SortMsg](u.click(x, 0))
		if !ok {
			t.Fatalf("no SortMsg:\n%s", u.draw())
		}
		return msg
	}
	if msg := click(); msg.Column != 4 || msg.Desc {
		t.Fatalf("first click sorts %+v, want column 4 up", msg)
	}
	if got := names(u.m); got[0] != "notifier" || got[5] != "billing-worker" {
		t.Fatalf("sorted up: %v", got)
	}
	if !strings.Contains(u.draw(), "CPU ▲") {
		t.Fatalf("no arrow:\n%s", u.draw())
	}
	if msg := click(); !msg.Desc {
		t.Fatalf("second click sorts %+v, want it reversed", msg)
	}
	if got := names(u.m); got[0] != "billing-worker" {
		t.Fatalf("sorted down: %v", got)
	}
	if msg := click(); msg.Column != -1 {
		t.Fatalf("third click sorts %+v, want the order given", msg)
	}
	if got := names(u.m); got[0] != "api-gateway" || cursorKey(u.m) != "api-gateway" {
		t.Fatalf("order given: %v, cursor on %q", got, cursorKey(u.m))
	}

	// With a row cursor, s moves on to the next sortable column, and S reverses
	// the order.
	u.keys("s")
	if c, desc := u.m.Sorted(); c != 0 || desc {
		t.Fatalf("s sorts by %d (%v), want the name", c, desc)
	}
	u.keys("s")
	if c, _ := u.m.Sorted(); c != 1 {
		t.Fatalf("s again sorts by %d, want the status", c)
	}
	u.keys("S")
	if _, desc := u.m.Sorted(); !desc {
		t.Fatal("S didn't reverse the order")
	}
	// s skips the owner, which can't be sorted by. The region and the CPU are
	// next, then the order given.
	u.keys("s", "s", "s")
	if c, _ := u.m.Sorted(); c != -1 {
		t.Fatalf("s past the last sorts by %d, want the order given", c)
	}
}

func TestSortGroups(t *testing.T) {
	t.Parallel()

	m := newTable().GroupBy(func(s *svc) string { return s.Region }).SortBy(4, true)
	u := newUI(t, m, 60, 14)
	// The groups are in the order each first appears in the rows given. The
	// rows are sorted within each group.
	want := []string{"billing-worker", "api-gateway", "ledger-sync", "auth-service", "notifier", "search-index"}
	if got := names(m); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	screen := u.draw()
	if !strings.Contains(screen, "eu-west · 3") || !strings.Contains(screen, "ap-south · 1") {
		t.Fatalf("no headings:\n%s", screen)
	}
	// The cursor stayed on its row, which is now second in its group. It also
	// stops on headings.
	u.keys("down", "down")
	if g, ok := m.onHeading(); !ok || g != "us-east" {
		r, _ := m.Collection().Cursor()
		t.Fatalf("cursor on %q, want us-east's heading", r.Key)
	}
	u.keys("down")
	if got := cursorKey(m); got != "auth-service" {
		t.Fatalf("cursor on %q, want auth-service", got)
	}
}

func TestFilter(t *testing.T) {
	t.Parallel()

	u := newUI(t, newTable().Footer(true), 60, 12)
	u.keys("/", "p", "r", "i")
	if shown, total := u.m.Matched(); shown != 2 || total != 6 {
		t.Fatalf("matched %d of %d, want the two of priya's", shown, total)
	}
	if got := names(u.m); !slices.Equal(got, []string{"billing-worker", "ledger-sync"}) {
		t.Fatalf("shown %v", got)
	}
	// The footer counts and sums only the rows shown.
	if screen := u.draw(); !strings.Contains(screen, "2 of 6 rows") || !strings.Contains(screen, "Σ 103%") {
		t.Fatalf("footer:\n%s", screen)
	}
	// A match counts only in the value it's in.
	r := u.m.Collection().Row(0)
	if got := u.m.cellMatches(u.m.view[r.Index].row, 2, r.Matches); !slices.Equal(got, []int{0, 1, 2}) {
		t.Fatalf("owner's matches %v, want the first three letters", got)
	}
	if got := u.m.cellMatches(u.m.view[r.Index].row, 0, r.Matches); len(got) != 0 {
		t.Fatalf("name's matches %v, want none", got)
	}
	u.keys("esc")
	if u.m.Query() != "" {
		t.Fatalf("esc left %q", u.m.Query())
	}
}

func TestPlace(t *testing.T) {
	t.Parallel()

	m := newTable()
	st := DefaultStyles(style.Default().Scope)
	shown := func(p plan) []int {
		var out []int
		for _, s := range p.cols {
			out = append(out, s.c)
		}
		return out
	}

	// In a wide table, every column shows, in the order given.
	p := m.place(st.sizes(m.mode, false, false, m.method), 80)
	if got := shown(p); !slices.Equal(got, []int{0, 1, 2, 3, 4}) || p.left || p.right {
		t.Fatalf("wide: %v, left %v, right %v", got, p.left, p.right)
	}
	// In a narrower one, the region is left out first and the others shrink.
	p = m.place(st.sizes(m.mode, false, false, m.method), 44)
	if got := shown(p); !slices.Equal(got, []int{0, 1, 2, 4}) || p.left || p.right {
		t.Fatalf("narrow: %v, left %v, right %v", got, p.left, p.right)
	}
	// When the others don't fit at their narrowest, the name stays pinned and
	// the rest scroll.
	p = m.place(st.sizes(m.mode, false, false, m.method), 24)
	if got := shown(p); got[0] != 0 || !p.right || p.left {
		t.Fatalf("too narrow: %v, left %v, right %v", got, p.left, p.right)
	}
	// The column of a cell cursor is kept in sight.
	m.Cursor(CursorCell).SetCursorColumn(4)
	p = m.place(st.sizes(m.mode, false, false, m.method), 24)
	if got := shown(p); got[0] != 0 || got[len(got)-1] != 4 || !p.left {
		t.Fatalf("cursor on the CPU: %v, left %v", got, p.left)
	}
	if !slices.Equal(p.order, []int{0, 1, 2, 4}) {
		t.Fatalf("reachable %v, want all but the region, left out", p.order)
	}
}

func TestCellCursor(t *testing.T) {
	t.Parallel()

	u := newUI(t, newTable().Cursor(CursorCell), 60, 10)
	ms := u.keys("right", "right")
	if u.m.CursorColumn() != 2 {
		t.Fatalf("on column %d, want the owner", u.m.CursorColumn())
	}
	if msg, ok := find[MoveMsg[*svc]](ms); !ok || msg.Column != 2 || msg.Key != "api-gateway" {
		t.Fatalf("move %+v (%v)", msg, ok)
	}
	// When the table is too narrow for its columns, right still moves the
	// cursor on, scrolling the columns, and left moves it back.
	u.w = 24
	u.draw()
	u.keys("right", "right")
	if u.m.CursorColumn() != 4 {
		t.Fatalf("on column %d, want the CPU, past the region, left out", u.m.CursorColumn())
	}
	if screen := u.draw(); !strings.Contains(screen, "CPU") || !strings.Contains(screen, "◂") {
		t.Fatalf("CPU not in sight:\n%s", screen)
	}
	u.keys("left", "left", "left", "left")
	if u.m.CursorColumn() != 0 {
		t.Fatalf("on column %d, want the name", u.m.CursorColumn())
	}
}

func TestScrollColumns(t *testing.T) {
	t.Parallel()

	u := newUI(t, newTable(), 24, 8)
	if screen := u.draw(); !strings.Contains(screen, "▸") || strings.Contains(screen, "◂") {
		t.Fatalf("not scrolled:\n%s", screen)
	}
	// With a row cursor, right and left scroll the columns instead.
	u.keys("right")
	if !u.m.laid.left {
		t.Fatalf("right didn't scroll:\n%s", u.draw())
	}
	u.keys("left")
	if u.m.laid.left {
		t.Fatalf("left didn't scroll back:\n%s", u.draw())
	}
	// A click on the mark scrolls the columns too.
	screen := u.draw()
	head, _, _ := strings.Cut(screen, "\n")
	before, _, ok := strings.Cut(head, "▸")
	if !ok {
		t.Fatalf("no mark of more columns:\n%s", screen)
	}
	u.click(ansi.StringWidth(before), 0)
	if !u.m.laid.left {
		t.Fatalf("a click on ▸ didn't scroll:\n%s", u.draw())
	}
}

func TestResize(t *testing.T) {
	t.Parallel()

	u := newUI(t, newTable().Cursor(CursorCell), 70, 10)
	w := u.m.widthOf(0)
	u.keys("+", "+")
	if got := u.m.Width(0); got != w+2 {
		t.Fatalf("+ twice made it %d, want %d", got, w+2)
	}
	u.keys("-")
	if got := u.m.Width(0); got != w+1 {
		t.Fatalf("- made it %d, want %d", got, w+1)
	}
	u.keys("=")
	if got := u.m.Width(0); got != 0 {
		t.Fatalf("= left it %d, want its values' width", got)
	}

	// Dragging the edge of a title resizes the column.
	x := u.m.laid.cols[0].x + u.m.laid.cols[0].w - 1
	for _, msg := range []tea.Msg{
		tea.MouseClickMsg{X: x, Y: 0, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: x + 3, Y: 0, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: x + 3, Y: 0, Button: tea.MouseLeft},
	} {
		u.root.Update(msg)
		u.draw()
	}
	if got := u.m.Width(0); got != w+3 {
		t.Fatalf("drag made it %d, want %d", got, w+3)
	}
}

func TestEdit(t *testing.T) {
	t.Parallel()

	u := newUI(t, newTable().Cursor(CursorCell), 60, 10)
	// A column that isn't editable can't be edited.
	u.keys("e")
	if u.m.Editing() {
		t.Fatal("e edits the name")
	}
	u.keys("right", "right", "e")
	if !u.m.Editing() {
		t.Fatal("e doesn't edit the owner")
	}
	// Keys type into the cell, even j, and don't move through the rows.
	ms := u.keys("backspace", "backspace", "backspace", "backspace", "j", "o", " ", "x")
	if cursorKey(u.m) != "api-gateway" {
		t.Fatalf("typing moved the cursor to %q", cursorKey(u.m))
	}
	// An invalid value isn't committed.
	ms = append(ms, u.keys("enter")...)
	if _, ok := find[EditMsg[*svc]](ms); ok || !u.m.Editing() {
		t.Fatal("committed an invalid value")
	}
	ms = u.keys("backspace", "backspace", "enter")
	msg, ok := find[EditMsg[*svc]](ms)
	if !ok || msg.Value != "jo" || msg.Column != 2 || msg.Key != "api-gateway" || u.m.Editing() {
		t.Fatalf("edit %+v (%v), editing %v", msg, ok, u.m.Editing())
	}
	// Esc cancels the edit, and the keys move through the rows again.
	u.keys("e", "z", "esc")
	if u.m.Editing() {
		t.Fatal("esc didn't cancel")
	}
	u.keys("down")
	if cursorKey(u.m) != "auth-service" {
		t.Fatalf("down after editing moved to %q", cursorKey(u.m))
	}
	// The edit stops when its row is gone.
	u.keys("e")
	u.m.SetRows(svcs()[2:])
	if u.m.Editing() {
		t.Fatal("still editing a row that's gone")
	}
}

func TestEditInvalid(t *testing.T) {
	t.Parallel()

	u := newUI(t, newTable().Cursor(CursorCell), 60, 10)
	u.keys("right", "right", "e", "space", "x", "enter")
	if !u.m.Editing() {
		t.Fatal("an invalid value stopped the edit")
	}
	// The row stays one line tall. The error goes beside it, not under it.
	screen := u.draw()
	_, y := at(screen, "api-gateway")
	if _, next := at(screen, "auth-service"); next != y+1 {
		t.Fatalf("the edited row isn't a line tall:\n%s", screen)
	}
	// A click elsewhere cancels the edit, because the value can't be committed.
	x, y := at(screen, "notifier")
	ms := u.click(x, y)
	if _, ok := find[EditMsg[*svc]](ms); ok || u.m.Editing() {
		t.Fatalf("a click elsewhere left it editing %v, or committed it", u.m.Editing())
	}
}

func TestCellCursorCollapsed(t *testing.T) {
	t.Parallel()

	// The region is left out first. A cell cursor on it moves to the nearest
	// column shown.
	u := newUI(t, newTable().Cursor(CursorCell).SetCursorColumn(3), 60, 10)
	u.w = 36
	u.draw()
	if c := u.m.CursorColumn(); c != 2 || slices.Contains(u.m.laid.order, 3) {
		t.Fatalf("cursor on column %d, of %v", c, u.m.laid.order)
	}
	u.keys("left")
	if c := u.m.CursorColumn(); c != 1 {
		t.Fatalf("left moved to column %d", c)
	}
}

func TestMarks(t *testing.T) {
	t.Parallel()

	u := newUI(t, newTable().Selection(SelectMultiple).Title("Services"), 60, 10)
	ms := u.keys("space", "down", "down", "space")
	msg, ok := find[SelectMsg](ms)
	if !ok || !slices.Equal(msg.Keys, []string{"api-gateway", "billing-worker"}) {
		t.Fatalf("select %+v (%v)", msg, ok)
	}
	rows := u.m.SelectedRows()
	if len(rows) != 2 || rows[1].Name != "billing-worker" {
		t.Fatalf("selected rows %v", rows)
	}
	screen := u.draw()
	if !strings.Contains(screen, "2 selected") || !strings.Contains(screen, "■  api-gateway") {
		t.Fatalf("marks:\n%s", screen)
	}
}

// A table with lines between its columns can be drawn at its natural height, where there
// is no end to the room under its rows.
func TestNaturalHeight(t *testing.T) {
	t.Parallel()
	st := DefaultStyles(style.Default().Scope)
	st.Separator = "│"
	m := New(columns()...).SetRows(svcs()).Styles(st).HideScrollbar(true)
	if got := bloom.Measure(80, 0, m).H; got != len(svcs())+4 {
		t.Errorf("it's %d lines tall", got)
	}
}

func TestLoading(t *testing.T) {
	t.Parallel()

	m := New(columns()...).Footer(true)
	m.Loading(true)
	u := newUI(t, m, 50, 8)
	screen := u.draw()
	if !strings.Contains(screen, "░") || !strings.Contains(screen, "loading…") || !strings.Contains(screen, "NAME") {
		t.Fatalf("no skeleton:\n%s", screen)
	}
	u.m.SetRows(svcs())
	u.m.Loading(false)
	if screen = u.draw(); strings.Contains(screen, "░") || !strings.Contains(screen, "api-gateway") {
		t.Fatalf("still a skeleton:\n%s", screen)
	}
}

func TestKeysWithoutRoot(t *testing.T) {
	t.Parallel()

	// A program that routes keys itself gives them to HandleKey.
	m := newTable().Cursor(CursorCell)
	r := bloom.New()
	r.Render(60, 10, m)
	for _, k := range []string{"down", "right", "s"} {
		if _, used := m.HandleKey(press(k), r.Frame()); !used {
			t.Fatalf("%s unused", k)
		}
		r.Render(60, 10, m)
	}
	if cursorKey(m) != "auth-service" || m.CursorColumn() != 1 {
		t.Fatalf("on %q, column %d", cursorKey(m), m.CursorColumn())
	}
	if c, _ := m.Sorted(); c != 1 {
		t.Fatalf("sorted by %d, want the status", c)
	}
	if _, used := m.HandleKey(press("x"), r.Frame()); used {
		t.Fatal("x used")
	}
}

// Dragging the edge of a column stays on that column as it gets wide enough to scroll
// the others, and ends there.
func TestResizeScrolls(t *testing.T) {
	t.Parallel()

	u := newUI(t, newTable().Cursor(CursorCell), 40, 10)
	u.keys("right", "right", "right", "right", "right", "right")
	cols := u.m.laid.cols
	at := slices.IndexFunc(cols, func(s slot) bool { return !s.pinned })
	c, x, w := cols[at].c, cols[at].x+cols[at].w-1, cols[at].w
	u.root.Update(tea.MouseClickMsg{X: x, Button: tea.MouseLeft})
	u.draw()
	for by := 1; by <= 12; by++ {
		u.root.Update(tea.MouseMotionMsg{X: x + by, Button: tea.MouseLeft})
		u.draw()
	}
	u.root.Update(tea.MouseReleaseMsg{X: x + 12, Button: tea.MouseLeft})
	u.draw()
	if got := u.m.Width(c); got <= w {
		t.Errorf("the drag left column %d at %d", c, got)
	}
	for i := range u.m.edges {
		if u.m.edges[i].Held() {
			t.Errorf("column %d is still held", i)
		}
		if i != c && u.m.Width(i) != 0 {
			t.Errorf("the drag resized column %d too", i)
		}
	}
}

// TestResizeWide checks that a column's edge can be dragged to where the mark for
// more columns goes, and still be canceled. Past the table's own edge, which ends
// the drag, the column stays as wide as it got.
func TestResizeWide(t *testing.T) {
	t.Parallel()

	for c := range 3 {
		for _, end := range []int{58, 75} {
			u := newUI(t, newTable(), 60, 10)
			s := *u.m.laid.find(c)
			x, was := s.x+s.w-1, 0
			u.root.Update(tea.MouseClickMsg{X: x, Button: tea.MouseLeft})
			u.draw()
			for x++; x <= end; x++ {
				u.root.Update(tea.MouseMotionMsg{X: x, Button: tea.MouseLeft})
				u.draw()
				if got := u.m.Width(c); got < was {
					t.Fatalf("column %d went from %d to %d wide with the pointer at %d", c, was, got, x)
				}
				was = u.m.Width(c)
			}
			if end > 60 {
				continue
			}
			if !u.m.edges[c].Held() {
				t.Errorf("the drag of column %d is over", c)
			}
			u.root.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
			if got := u.m.Width(c); got != 0 {
				t.Errorf("canceled, column %d is set to %d", c, got)
			}
		}
	}
}

func TestResizeCanceled(t *testing.T) {
	t.Parallel()

	for _, was := range []int{0, 9} {
		u := newUI(t, newTable().SetWidth(1, was), 60, 10)
		s := *u.m.laid.find(1)
		x := s.x + s.w - 1
		u.root.Update(tea.MouseClickMsg{X: x, Button: tea.MouseLeft})
		u.draw()
		u.root.Update(tea.MouseMotionMsg{X: x + 3, Button: tea.MouseLeft})
		u.draw()
		if got := u.m.Width(1); got <= was {
			t.Fatalf("the drag left the width at %d", got)
		}
		u.root.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		u.draw()
		if got := u.m.Width(1); got != was || u.m.edges[1].Held() {
			t.Errorf("canceled, the width is %d, want %d; held: %v", got, was, u.m.edges[1].Held())
		}
	}
}
