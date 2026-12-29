// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timeline

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// noon is when the tests take place: a Wednesday.
var noon = time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) time.Time { return noon.Add(-d) }

// activity returns events over three days, of each kind there is.
func activity() []Event {
	const day = 24 * time.Hour
	return []Event{
		{Key: "merge", Time: ago(2 * time.Minute), Actor: "ana", Action: "merged", Target: "#412", Note: "retry on 5xx", Tone: style.Primary},
		{
			Key: "ci", Time: ago(5 * time.Minute), Actor: "ci", Action: "failed on", Target: "main", Tone: style.Danger,
			Body: "TestRefund timed out after 30s\nretry 2 of 3 · runner-eu-4",
		},
		{Key: "rollback", Time: ago(time.Hour), Actor: "deploy", Action: "rolled back", Target: "api v1.13.1", Tone: style.Warning, Body: "error rate over 2%"},
		{Key: "deploy", Time: ago(3 * time.Hour), Actor: "deploy", Action: "finished", Target: "api v1.14.0", Tone: style.Success},
		{Key: "assign", Time: ago(day), Actor: "ana", Action: "assigned", Target: "#409", Note: "to marek"},
		{
			Key: "review", Time: ago(day + 2*time.Hour), Actor: "marek", Action: "commented on", Target: "#405", Tone: style.Info,
			Body: "This holds the lock while it calls the provider, so one slow refund blocks the rest. Could we take a copy first?",
		},
		{Key: "open", Time: ago(22 * day), Actor: "marek", Action: "opened", Target: "#405", Note: "queue refunds", Tone: style.Success},
	}
}

func feed() *Model { return at(New(activity()...)) }

func at(m *Model) *Model {
	return m.Zone(time.UTC).Clock(func() time.Time { return noon })
}

// msgs runs cmd and any commands it batches, and returns their messages. It
// leaves out those of long timers, such as the one that updates the times. The
// limit is long enough that a busy machine doesn't lose a message.
func msgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(time.Second):
		return nil
	}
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

func find[T any](ms []tea.Msg) (T, bool) {
	for _, m := range ms {
		if v, ok := m.(T); ok {
			return v, true
		}
	}
	var zero T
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
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	}
	r, _ := utf8.DecodeRuneInString(s)
	return tea.KeyPressMsg{Code: r, Text: s}
}

// ui is a timeline drawn on screen in a Root, which routes its keys and the
// mouse.
type ui struct {
	t    *testing.T
	root *bloom.Root
	m    *Model
	w, h int
}

func newUI(t *testing.T, m *Model, w, h int, opts ...bloom.Option) *ui {
	t.Helper()
	u := &ui{t: t, root: bloom.New(opts...), m: m, w: w, h: h}
	u.draw()
	return u
}

func (u *ui) draw() string { return ansi.Strip(u.root.Render(u.w, u.h, u.m)) }

// keys presses each key in turn, and draws after each. It returns the messages
// that result.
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

// find returns the cell where text is on screen.
func (u *ui) find(text string) (x, y int) {
	u.t.Helper()
	for y, line := range strings.Split(u.draw(), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			return ansi.StringWidth(before), y
		}
	}
	u.t.Fatalf("%q isn't on screen:\n%s", text, u.draw())
	return 0, 0
}

// click clicks on text, and returns the messages that result.
func (u *ui) click(text string) []tea.Msg {
	u.t.Helper()
	x, y := u.find(text)
	out := msgs(u.root.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}))
	out = append(out, msgs(u.root.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}))...)
	u.draw()
	return out
}

func (u *ui) shows(want ...string) {
	u.t.Helper()
	got := u.draw()
	for _, s := range want {
		if !strings.Contains(got, s) {
			u.t.Errorf("%q isn't on screen:\n%s", s, got)
		}
	}
}

func (u *ui) hides(texts ...string) {
	u.t.Helper()
	got := u.draw()
	for _, s := range texts {
		if strings.Contains(got, s) {
			u.t.Errorf("%q is on screen:\n%s", s, got)
		}
	}
}

// cursor returns the key of the event under the cursor.
func cursor(m *Model) string {
	_, k, _ := m.Cursor()
	return k
}

func TestAgo(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	for _, tt := range []struct {
		d    time.Duration
		want string
	}{
		{0, "now"},
		{59 * time.Second, "now"},
		{time.Minute, "1m ago"},
		{119 * time.Second, "1m ago"},
		{59 * time.Minute, "59m ago"},
		{time.Hour, "1h ago"},
		{23 * time.Hour, "23h ago"},
		{day, "1d ago"},
		{6 * day, "6d ago"},
		{7 * day, "1w ago"},
		{364 * day, "52w ago"},
		{365 * day, "1y ago"},
		{800 * day, "2y ago"},
		{-30 * time.Second, "now"},
		{-5 * time.Minute, "in 5m"},
		{-3 * day, "in 3d"},
	} {
		if got := Ago(noon.Add(-tt.d), noon); got != tt.want {
			t.Errorf("Ago(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestDayName(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ at, want string }{
		{"2026-07-16 00:00", "Tomorrow"},
		{"2026-07-15 00:00", "Today"},
		{"2026-07-15 23:59", "Today"},
		{"2026-07-14 23:59", "Yesterday"},
		{"2026-07-13 12:00", "Monday"},
		{"2026-07-09 00:00", "Thursday"},
		{"2026-07-08 23:59", "8 Jul"},
		{"2026-01-01 00:00", "1 Jan"},
		{"2025-12-31 23:59", "2025-12-31"},
		{"2026-07-17 00:00", "17 Jul"},
	} {
		at, err := time.Parse("2006-01-02 15:04", tt.at)
		if err != nil {
			t.Fatal(err)
		}
		if got := dayName(at, noon); got != tt.want {
			t.Errorf("dayName(%s) = %q, want %q", tt.at, got, tt.want)
		}
	}
}

// TestDays checks that the headings follow the days of the time zone, and that an
// event with no time stays under the one before it.
func TestDays(t *testing.T) {
	t.Parallel()

	late := time.Date(2026, 7, 14, 23, 0, 0, 0, time.UTC)
	m := at(New(Event{Time: noon, Actor: "a"}, Event{Actor: "timeless"}, Event{Time: late, Actor: "b"}))
	u := newUI(t, m, 50, 8)
	u.shows("Today", "Yesterday")

	m.Zone(time.FixedZone("CEST", 2*60*60)) // where it's already 01:00 of the next day
	u.shows("Today")
	u.hides("Yesterday")

	m.DayFormat(func(day, now time.Time) string { return day.Format("Mon 2") + "/" + now.Format("2") })
	u.shows("Wed 15/15")
}

// TestAppendKeepsDay checks that events that are appended go on under the day that
// the last one was in.
func TestAppendKeepsDay(t *testing.T) {
	t.Parallel()

	m := at(New(Event{Key: "a", Time: noon, Actor: "a"})).More("more")
	m.Append(Event{Key: "b", Time: ago(time.Hour), Actor: "b"}, Event{Key: "c", Time: ago(24 * time.Hour), Actor: "c"})
	whole := at(New(m.Events()...)).More("more")
	if got, want := newUI(t, m, 40, 8).draw(), newUI(t, whole, 40, 8).draw(); got != want {
		t.Errorf("after Append:\n%s\nwant what New draws:\n%s", got, want)
	}
}

// TestAppendDoesNotWriteToCaller checks that the program's own slice isn't written
// past its end.
func TestAppendDoesNotWriteToCaller(t *testing.T) {
	t.Parallel()

	all := []Event{{Key: "a"}, {Key: "b"}}
	New(all[:1]...).Append(Event{Key: "c"})
	if all[1].Key != "b" {
		t.Errorf("Append wrote %q into the program's slice", all[1].Key)
	}
}

func TestCursor(t *testing.T) {
	t.Parallel()

	u := newUI(t, feed(), 60, 20)
	if got := cursor(u.m); got != "merge" {
		t.Fatalf("the cursor starts on %q", got)
	}
	got, ok := find[MoveMsg](u.keys("down"))
	if !ok || got.Key != "ci" || got.Index != 1 || got.Event.Actor != "ci" || got.ID != u.m.ID() {
		t.Errorf("down sent %+v", got)
	}
	// The headings are passed over.
	u.keys("down", "down", "down")
	if got := cursor(u.m); got != "assign" {
		t.Errorf("the cursor is on %q, want assign", got)
	}

	// It stays with its event.
	u.m.Prepend(Event{Key: "new", Time: noon, Actor: "eve"})
	if got := cursor(u.m); got != "assign" {
		t.Errorf("after Prepend, the cursor is on %q", got)
	}
	if u.m.SetCursor("nothing") || !u.m.SetCursor("ci") {
		t.Error("SetCursor went to an event that isn't there, or not to one that is")
	}

	u.m.SetEvents()
	if _, k, there := u.m.Cursor(); there || k != "" {
		t.Errorf("without events, the cursor is on %q", k)
	}
	u.keys("down", "enter", "space", "o", "t", "right")
}

func TestExpand(t *testing.T) {
	t.Parallel()

	u := newUI(t, feed(), 60, 20)
	u.shows("▸ TestRefund", "error rate over 2%")
	u.hides("runner-eu-4")

	u.keys("down")
	got, ok := find[ExpandMsg](u.keys("enter"))
	if !ok || !got.Expanded || got.Key != "ci" {
		t.Errorf("enter sent %+v", got)
	}
	u.shows("▾ TestRefund", "runner-eu-4")
	if got, _ = find[ExpandMsg](u.keys("space")); got.Expanded || got.Key != "ci" {
		t.Errorf("space sent %+v", got)
	}
	u.hides("runner-eu-4")
	u.keys("right", "right")
	u.shows("runner-eu-4")
	u.keys("left", "left")
	u.hides("runner-eu-4")

	// What's expanded stays so when the events are set again, and is forgotten
	// with the event.
	u.keys("l")
	u.m.SetEvents(activity()...)
	u.shows("runner-eu-4")
	u.m.SetEvents().SetEvents(activity()...)
	u.hides("runner-eu-4")

	var ran []string
	u.m.OnExpand(func(e ExpandMsg) tea.Cmd { ran = append(ran, fmt.Sprint(e.Key, e.Expanded)); return nil })
	u.m.SetCursor("ci")
	u.keys("space", "space")
	if want := []string{"citrue", "cifalse"}; !slices.Equal(ran, want) {
		t.Errorf("OnExpand ran for %q, want %q", ran, want)
	}
}

// TestFoldable checks that only events with more to show can be expanded, which
// for a long line depends on the width.
func TestFoldable(t *testing.T) {
	t.Parallel()

	m := at(New(
		Event{Key: "none", Time: noon, Actor: "none"},
		Event{Key: "short", Time: noon, Actor: "short", Body: "\nshort\n"},
		Event{Key: "long", Time: noon, Actor: "long", Body: "a line that needs all of thirty cells"},
		Event{Key: "child", Time: noon, Actor: "child", Child: bloom.Text("inside")},
	))
	folds := func(w int, look Look) []string {
		m.Look(look)
		newUI(t, m, w, 20)
		var out []string
		for i, e := range m.Events() {
			if m.foldable(i) {
				out = append(out, e.Key)
			}
		}
		return out
	}
	for _, tt := range []struct {
		w    int
		look Look
		want []string
	}{
		{70, Rail, []string{"child"}},
		{40, Rail, []string{"long", "child"}},
		{70, Brief, []string{"short", "long", "child"}},
	} {
		if got := folds(tt.w, tt.look); !slices.Equal(got, tt.want) {
			t.Errorf("at %d cells in the %v look, %q can be expanded, want %q", tt.w, tt.look, got, tt.want)
		}
	}

	m.Look(Rail).SetExpanded(true, "child")
	u := newUI(t, m, 70, 20)
	u.shows("inside")
	u.hides("details")
}

func TestActivate(t *testing.T) {
	t.Parallel()

	u := newUI(t, feed(), 60, 20)
	// Enter activates an event with nothing to expand.
	if got, ok := find[ActivateMsg](u.keys("enter")); !ok || got.Event.Target != "#412" {
		t.Errorf("enter sent %+v", got)
	}
	// The o key does so for any.
	if got, ok := find[ActivateMsg](u.keys("down", "o")); !ok || got.Key != "ci" {
		t.Errorf("o sent %+v", got)
	}
	u.hides("runner-eu-4")

	var ran []string
	u.m.OnActivate(func(r Ref) tea.Cmd { ran = append(ran, r.Key); return nil })
	u.keys("o")
	if want := []string{"ci"}; !slices.Equal(ran, want) {
		t.Errorf("OnActivate ran for %q, want %q", ran, want)
	}
}

func TestMouse(t *testing.T) {
	t.Parallel()

	for _, look := range []Look{Rail, Alternating} {
		t.Run(look.String(), func(t *testing.T) {
			t.Parallel()
			u := newUI(t, feed().Look(look), 80, 20)
			// A click on a target activates the event, and moves the cursor.
			got := u.click("main")
			if a, ok := find[ActivateMsg](got); !ok || a.Key != "ci" {
				t.Errorf("a click on the target sent %+v", got)
			}
			if mv, ok := find[MoveMsg](got); !ok || mv.Key != "ci" {
				t.Errorf("a click on the target sent %+v, without a move", got)
			}
			if _, ok := find[ExpandMsg](got); ok {
				t.Error("a click on the target expanded the event")
			}
			// Anywhere else expands it.
			if e, ok := find[ExpandMsg](u.click("failed")); !ok || !e.Expanded {
				t.Error("a click on the event didn't expand it")
			}
			// The details can be clicked without folding them.
			u.m.SetCursor("merge")
			got = u.click("runner-eu-4")
			if _, ok := find[ExpandMsg](got); ok || cursor(u.m) != "ci" {
				t.Errorf("a click on the details sent %+v, and the cursor is on %q", got, cursor(u.m))
			}
			if e, ok := find[ExpandMsg](u.click("5m ago")); !ok || e.Expanded {
				t.Error("a click on the time didn't fold the event")
			}
		})
	}
}

func TestTimes(t *testing.T) {
	t.Parallel()

	u := newUI(t, feed(), 60, 20)
	u.shows("2m ago", "3w ago")
	u.keys("t")
	u.shows("11:58", "12:00")
	u.hides("ago")
	u.keys("t")
	u.shows("2m ago")

	u.m.TimeFormat(func(t, now time.Time) string { return now.Sub(t).String() + " before" })
	u.shows("2m0s befo…")
	u.m.ExactTimes(true)
	u.shows("11:58")

	// A minute later, the times are a minute older.
	now := noon
	u.m.TimeFormat(nil).ExactTimes(false).Clock(func() time.Time { return now })
	now = now.Add(time.Minute)
	u.shows("3m ago")
}

func TestTooltips(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ over, want string }{
		{"2m ago", "Wednesday, 15 July 2026 11:58:00 UTC"},
		{"Yesterday", "Tuesday, 14 July 2026"},
		{"ana", "ana merged #412 retry on 5xx"}, // cut
	} {
		u := newUI(t, feed(), 42, 20, bloom.WithTooltips(bloom.Tooltips{Delay: -1}))
		if tt.over == "ana" {
			u.w = 26
		}
		x, y := u.find(tt.over)
		u.root.Update(tea.MouseMotionMsg{X: x, Y: y})
		if got := u.draw(); !strings.Contains(strings.Join(strings.Fields(got), " "), tt.want) {
			t.Errorf("over %q, there's no %q:\n%s", tt.over, tt.want, got)
		}
	}
}

func TestStart(t *testing.T) {
	t.Parallel()

	m := feed()
	if m.Start() == nil {
		t.Fatal("Start returned no command")
	}
	first := tickMsg{m, m.run}
	if cmd, used := m.Update(first, nil); cmd == nil || !used {
		t.Error("a minute passed, and no other follows")
	}
	m.Start()
	if cmd, used := m.Update(first, nil); cmd != nil || !used {
		t.Error("the minutes of an earlier Start go on")
	}
	if _, used := feed().Update(first, nil); used {
		t.Error("another timeline used the message")
	}
}

func TestFilter(t *testing.T) {
	t.Parallel()

	u := newUI(t, feed().More("load 20 more"), 60, 20)
	u.keys("/", "m", "a", "r")
	if !u.m.Filtering() || u.m.Query() != "mar" {
		t.Fatalf("filtering: %v, for %q", u.m.Filtering(), u.m.Query())
	}
	u.shows("3 of 7", "to marek", "Yesterday", "23 Jun")
	u.hides("ana merged", "Today", "load 20 more")
	// The letters are typed, and don't fold or open anything.
	if got := u.keys("t", "o"); len(got) > 0 && u.m.Query() != "marto" {
		t.Errorf("typing sent %v, and the query is %q", got, u.m.Query())
	}
	u.hides("to marek")
	u.keys("esc")
	u.shows("Today", "load 20 more")

	u.m.NoMatch("Nothing like").Filter("zzz")
	u.shows("Nothing like")
	u.m.ClearFilter().SetEvents().More("").Empty("Nothing happened yet", "it will")
	u.shows("Nothing happened yet", "it will")
}

// TestFirstEvents checks that the cursor is on the first event when the events
// come after the row that loads more.
func TestFirstEvents(t *testing.T) {
	t.Parallel()

	for name, add := range map[string]func(*Model, ...Event) *Model{
		"set": (*Model).SetEvents, "prepend": (*Model).Prepend, "append": (*Model).Append,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			u := newUI(t, at(New()).More("load 20 more"), 60, 8)
			add(u.m, big(30)...)
			u.shows("Today", "ana merged #0")
			if got := cursor(u.m); got != "0" {
				t.Errorf("the cursor is on %q", got)
			}
		})
	}
}

// TestLongLine checks that a body of one line has an arrow if it doesn't fit, with
// its tabs as they're drawn, and that not all of a very long one is measured.
func TestLongLine(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		body string
		want bool
	}{
		"fits":      {"short", false},
		"long":      {strings.Repeat("word ", 20), true},
		"tabs":      {strings.Repeat("\t", 12) + "end", true},
		"very long": {strings.Repeat("x", 1<<20), true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			u := newUI(t, at(New(Event{Actor: "ana", Body: tt.body})), 60, 8)
			if got := u.m.foldable(0); got != tt.want {
				t.Errorf("foldable is %v, want %v", got, tt.want)
			}
		})
	}
	if first, _ := firstLine(strings.Repeat("x", 1<<20)); len(first) > longLine {
		t.Errorf("%d bytes of a line are measured", len(first))
	}
}

func TestLoadMore(t *testing.T) {
	t.Parallel()

	u := newUI(t, feed().More("load 20 more"), 60, 24)
	u.shows("↓  load 20 more")
	u.keys("end")
	if _, _, ok := u.m.Cursor(); ok {
		t.Error("the row that loads more counts as an event")
	}
	if got, ok := find[MoreMsg](u.keys("enter")); !ok || got.ID != u.m.ID() {
		t.Errorf("enter sent %+v", got)
	}
	u.shows("loading…")
	if !u.m.Loading() {
		t.Error("it isn't loading")
	}
	if got := u.keys("enter"); len(got) > 0 || u.m.LoadMore() != nil {
		t.Errorf("it loads twice: %v", got)
	}

	u.m.LoadFailed(errors.New("connection refused"))
	u.shows("✗  connection refused · try again")
	if _, ok := find[MoreMsg](u.click("connection refused")); !ok {
		t.Error("a click didn't try again")
	}
	u.hides("refused")
	// A long reason is cut, and not what to do about it.
	u.m.LoadFailed(errors.New(strings.Repeat("a long reason ", 10)))
	u.shows("✗  a long reason", "… · try again")

	// The cursor goes on to what was loaded.
	u.m.Append(Event{Key: "older", Time: ago(500 * time.Hour), Actor: "zoe", Action: "joined"})
	u.shows("zoe joined", "↓  load 20 more")
	if got := cursor(u.m); got != "older" || u.m.Loading() {
		t.Errorf("the cursor is on %q, loading: %v", got, u.m.Loading())
	}
	// It stays where it is if it was moved meanwhile.
	msgs(u.m.LoadMore())
	u.m.SetCursor("ci")
	u.m.Append(Event{Key: "oldest", Time: ago(600 * time.Hour), Actor: "yan"})
	if got := cursor(u.m); got != "ci" {
		t.Errorf("the cursor went to %q", got)
	}

	u.m.More("")
	u.hides("load 20 more")
	if u.m.LoadMore() != nil {
		t.Error("it loads more after there are no more")
	}

	ran := 0
	u.m.More("load").OnMore(func() tea.Cmd { ran++; return nil })
	if got := msgs(u.m.LoadMore()); ran != 1 {
		t.Errorf("OnMore ran %d times", ran)
	} else if _, ok := find[MoreMsg](got); ok {
		t.Error("it sends a message too")
	}
}

// TestSides checks that events stay on their side of the rail as others are added
// before them.
func TestSides(t *testing.T) {
	t.Parallel()

	u := newUI(t, feed().Look(Alternating), 80, 20)
	x, _ := u.find("ci failed")
	for i := range 3 {
		u.m.Prepend(Event{Key: strconv.Itoa(i), Time: noon, Actor: "eve"})
		if got, _ := u.find("ci failed"); got != x {
			t.Errorf("after %d more, ci went from column %d to %d", i+1, x, got)
		}
	}
	u.w = 71 // there's too little room for two sides
	if got, _ := u.find("ci failed"); got != 16 {
		t.Errorf("at 71 cells, ci is at column %d", got)
	}
}

// TestFits checks that no line is wider than the timeline, and that a row isn't
// taller than what it shows, at any width.
func TestFits(t *testing.T) {
	t.Parallel()

	for _, look := range []Look{Rail, Alternating, Brief} {
		m := feed().Look(look).SetExpanded(true, "ci", "review").More("load 20 more")
		for w := 1; w < 100; w++ {
			out := ansi.Strip(bloom.Render(w, 40, m))
			if got := lipgloss.Width(out); got > w {
				t.Fatalf("%v at %d cells is %d wide:\n%s", look, w, got, out)
			}
			if w < 16 {
				continue
			}
			// Each line shows something beside the rail.
			for line := range strings.SplitSeq(strings.TrimRight(out, " \n"), "\n") {
				if strings.Trim(line, " │▎") == "" {
					t.Fatalf("%v at %d cells has an empty line:\n%s", look, w, out)
				}
			}
		}
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	u := newUI(t, feed(), 60, 20)
	km, err := key.NewMap(map[string][]string{"timeline.times": {"z"}})
	if err != nil {
		t.Fatal(err)
	}
	u.m.Rebind(km)
	u.draw() // keys go to what's on screen
	u.keys("t")
	u.shows("2m ago")
	u.keys("z")
	u.shows("11:58")
}

func TestNames(t *testing.T) {
	t.Parallel()
	for l, want := range map[Look]string{Rail: "rail", Alternating: "alternating", Brief: "brief", 9: "look(9)"} {
		if got := l.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
