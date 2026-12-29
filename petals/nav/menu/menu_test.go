// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
)

func TestKeysMove(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		keys []string
		want string
	}{
		{"nothing lit at first", nil, ""},
		{"down lights the first", []string{"down"}, "Open"},
		{"up lights the last", []string{"up"}, "Delete…"},
		{"down passes a separator", []string{"up", "up", "up", "up"}, "Sort by"},
		{"down wraps", []string{"end", "down"}, "Open"},
		{"up wraps", []string{"home", "up"}, "Delete…"},
		{"rests on one that can't be picked", []string{"up", "up", "up"}, "Rename"},
		{"pages", []string{"down", "pgdown"}, "Delete…"},
		{"right enters a submenu", []string{"s", "right"}, "Name"},
		{"enter enters a submenu", []string{"s", "enter"}, "Name"},
		{"right on a plain item stays", []string{"down", "right"}, "Open"},
		{"left leaves a submenu", []string{"s", "right", "down", "left"}, "Sort by"},
		{"esc leaves a submenu", []string{"s", "right", "esc"}, "Sort by"},
		{"left stays in the menu", []string{"down", "left"}, "Open"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(New(fileItems()...), 64, 16).openAt(2, 1).keys(tt.keys...)
			if got := r.lit(); got != tt.want || !r.m.IsOpen() {
				t.Errorf("lit %q, open %v, want %q\n%s", got, r.m.IsOpen(), tt.want, r.draw())
			}
		})
	}
}

func TestTypeahead(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		keys []string
		want string
	}{
		{"first letter", []string{"c"}, "Copy path"},
		{"any case", []string{"C"}, "Copy path"},
		{"more letters narrow it", []string{"s", "h"}, "Show hidden"},
		{"a repeated letter steps", []string{"s", "s"}, "Show hidden"},
		{"and wraps", []string{"s", "s", "s"}, "Sort by"},
		{"space adds to letters", []string{"o", "p", "e", "n", "space", "i"}, "Open in new tab"},
		{"skips one that can't be picked", []string{"down", "r"}, "Open"},
		{"nothing matches", []string{"down", "z"}, "Open"},
		{"in a submenu", []string{"s", "right", "m", "o"}, "Modified"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(New(fileItems()...), 64, 16).openAt(2, 1).keys(tt.keys...)
			if got := r.lit(); got != tt.want || len(r.picked) > 0 {
				t.Errorf("lit %q, picked %v, want %q lit", got, r.picked, tt.want)
			}
		})
	}

	t.Run("letters expire", func(t *testing.T) {
		t.Parallel()
		r := newRig(New(fileItems()...), 64, 16).openAt(2, 1).keys("s")
		if !strings.Contains(r.draw(), "╭─ s ─") {
			t.Fatalf("the letter typed doesn't show:\n%s", r.draw())
		}
		r.clock = r.clock.Add(2 * time.Second)
		if strings.Contains(r.draw(), "╭─ s ─") {
			t.Errorf("the letter typed still shows:\n%s", r.draw())
		}
		r.keys("d")
		if r.lit() != "Delete…" {
			t.Errorf("lit %q, want Delete…", r.lit())
		}
	})
}

func TestPick(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		keys []string
		want []string // the items picked; nil if the menu should stay open
	}{
		{"enter", []string{"c", "enter"}, []string{"copy"}},
		{"space", []string{"down", "space"}, []string{"open"}},
		{"in a submenu", []string{"s", "right", "down", "enter"}, []string{"modified"}},
		{"shortcut", []string{"ctrl+t"}, []string{"tab"}},
		{"shortcut from a submenu", []string{"s", "right", "delete"}, []string{"delete"}},
		{"nothing lit", []string{"enter"}, nil},
		{"one that can't be picked", []string{"up", "up", "up", "enter"}, nil},
		{"shortcut of one that can't be picked", []string{"f2"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(New(fileItems()...), 64, 16).openAt(2, 1).keys(tt.keys...)
			if !slices.Equal(r.picked, tt.want) || r.m.IsOpen() != (tt.want == nil) {
				t.Errorf("picked %v, open %v, want %v", r.picked, r.m.IsOpen(), tt.want)
			}
		})
	}
}

// TestRun checks that an item's own function runs in place of the menu's,
// after the menu has closed.
func TestRun(t *testing.T) {
	t.Parallel()

	var m *Model
	var ran []string
	m = New(
		Item{Label: "Own", Run: func() tea.Cmd {
			if m.IsOpen() {
				t.Error("the menu is open while the item runs")
			}
			ran = append(ran, "own")
			return nil
		}},
		Item{Label: "Shared", ID: "shared"},
	).OnPick(func(msg PickMsg) tea.Cmd { ran = append(ran, msg.Item.ID); return nil })
	r := newRig(m, 40, 10)
	r.openAt(1, 1).keys("o", "enter")
	r.openAt(1, 1).keys("s", "enter")
	if want := []string{"own", "shared"}; !slices.Equal(ran, want) || len(r.picked) > 0 {
		t.Errorf("ran %v and sent %v, want %v and nothing", ran, r.picked, want)
	}
}

// switchedOn returns the labels of the items that are on, including those of
// submenus.
func switchedOn(items []Item) []string {
	var out []string
	for _, it := range items {
		if it.On {
			out = append(out, it.Label)
		}
		out = append(out, switchedOn(it.Items)...)
	}
	return out
}

func TestSwitches(t *testing.T) {
	t.Parallel()

	// A check switches, and a radio turns off only its own group.
	items := fileItems()
	r := newRig(New(items...), 64, 16)
	r.openAt(2, 1).keys("s", "h", "enter")
	r.openAt(2, 1).keys("s", "right", "s", "enter")
	r.openAt(2, 1).keys("s", "right", "d", "enter")
	if got, want := switchedOn(r.m.Items()), []string{"Size", "Descending"}; !slices.Equal(got, want) {
		t.Errorf("on: %v, want %v", got, want)
	}
	if got, want := switchedOn(items), []string{"Name", "Show hidden"}; !slices.Equal(got, want) {
		t.Errorf("the program's items changed: %v, want %v", got, want)
	}
}

func TestStayOpen(t *testing.T) {
	t.Parallel()

	r := newRig(New(fileItems()...).StayOpen(true), 64, 16)
	r.openAt(2, 1).keys("s", "right", "down", "space", "end", "space")
	if !r.m.IsOpen() || r.lit() != "Descending" {
		t.Fatalf("open %v with %q lit, want Descending", r.m.IsOpen(), r.lit())
	}
	if got, want := switchedOn(r.m.Items()), []string{"Modified", "Descending", "Show hidden"}; !slices.Equal(got, want) {
		t.Errorf("on: %v, want %v", got, want)
	}
	r.keys("esc", "home", "enter")
	if r.m.IsOpen() {
		t.Error("an action left the menu open")
	}
}

// TestItemsFunc checks that the items are read again each time the menu
// opens, and after a pick that leaves it open.
func TestItemsFunc(t *testing.T) {
	t.Parallel()

	wrap, calls := false, 0
	m := New().StayOpen(true).ItemsFunc(func() []Item {
		calls++
		label := "Wrap (off)"
		if wrap {
			label = "Wrap (on)"
		}
		return []Item{{Label: label, Kind: Check, On: wrap, Run: func() tea.Cmd { wrap = !wrap; return nil }}}
	})
	r := newRig(m, 40, 10).openAt(1, 1)
	if !strings.Contains(r.draw(), "Wrap (off)") || calls != 1 {
		t.Fatalf("read %d times:\n%s", calls, r.draw())
	}
	r.keys("w", "enter")
	if !strings.Contains(r.draw(), "✓ Wrap (on)") || calls != 2 {
		t.Errorf("read %d times:\n%s", calls, r.draw())
	}
}

// TestSetItemsWhileOpen checks that an open menu follows its items, and that
// a submenu closes when its item is gone.
func TestSetItemsWhileOpen(t *testing.T) {
	t.Parallel()

	r := newRig(New(fileItems()...), 64, 16).openAt(2, 1).keys("s", "right", "down")
	items := fileItems()
	items[3].Items[1].Label = "Changed"
	r.m.SetItems(items...)
	if r.lit() != "Changed" {
		t.Errorf("lit %q, want the same row", r.lit())
	}
	if !strings.Contains(r.draw(), "Changed") {
		t.Errorf("the submenu shows its old items:\n%s", r.draw())
	}
	r.m.SetItems(Item{Label: "Only"})
	if got := r.draw(); !strings.Contains(got, "Only") || strings.Contains(got, "Changed") {
		t.Errorf("want one item and no submenu:\n%s", got)
	}
	r.m.SetItems()
	if r.m.IsOpen() {
		t.Error("a menu without items is open")
	}
	r.openAt(1, 1)
	if r.m.IsOpen() {
		t.Error("a menu without items opened")
	}
}

// TestHighlight checks that a menu can start on any of its items, in sight.
func TestHighlight(t *testing.T) {
	t.Parallel()

	items := []Item{Heading("Region")}
	for i := range 30 {
		items = append(items, Item{ID: strconv.Itoa(i), Label: "region " + strconv.Itoa(i)})
	}
	items = append(items, Separator(), Item{Label: "Off", Status: feedback.Unavailable})
	r := newRig(New(items...), 40, 10)

	r.m.Highlight(5)
	if r.m.IsOpen() {
		t.Fatal("opened the menu")
	}
	// In the same update as Open, before the menu is drawn.
	r.run(r.m.Open())
	r.m.Highlight(25)
	if got := r.draw(); r.lit() != "region 24" || !strings.Contains(got, "region 24") {
		t.Fatalf("lit %q, want region 24 in sight:\n%s", r.lit(), got)
	}
	for _, i := range []int{-1, 0, 31, 33} {
		r.m.Highlight(i)
		if r.lit() != "region 24" {
			t.Errorf("Highlight(%d) lit %q", i, r.lit())
		}
	}
	r.m.Highlight(32)
	if r.lit() != "Off" {
		t.Errorf("lit %q, want the item that can't be picked", r.lit())
	}
	r.m.Highlight(25)
	r.draw()
	r.keys("down", "enter")
	if !slices.Equal(r.picked, []string{"25"}) {
		t.Errorf("picked %q, want the item after", r.picked)
	}

	// It leaves an open submenu.
	r = newRig(New(fileItems()...), 64, 16).openAt(2, 1).keys("s", "right")
	r.m.Highlight(2)
	if r.lit() != "Copy path" || strings.Contains(r.draw(), "Modified") {
		t.Errorf("lit %q, want Copy path and no submenu:\n%s", r.lit(), r.draw())
	}
}

// TestHover checks what the pointer does to the highlight at once, and to the
// submenus once it rests.
func TestHover(t *testing.T) {
	t.Parallel()

	const copyPath, sortBy, rename = 2, 3, 5
	r := newRig(New(fileItems()...), 64, 16).openAt(2, 1)
	hover := func(level, item int) {
		r.run(r.m.hovered(r.m.levels[level], item))
		r.draw()
	}
	open := func() bool { return len(r.m.levels) > 1 }

	hover(0, sortBy)
	if r.lit() != "Sort by" || open() {
		t.Fatalf("lit %q, submenu open %v before the pointer rests", r.lit(), open())
	}
	r.rest()
	if r.lit() != "Sort by" || !open() {
		t.Fatalf("lit %q, submenu open %v after the pointer rests", r.lit(), open())
	}

	// The pointer crosses another item on its way into the submenu.
	hover(0, rename)
	if r.lit() != "Rename" || !open() {
		t.Fatalf("lit %q, submenu open %v while crossing", r.lit(), open())
	}
	hover(1, 1)
	r.rest()
	if r.lit() != "Modified" || !open() || r.m.levels[0].cursor() != sortBy {
		t.Fatalf("lit %q, submenu open %v, and the menu on %d", r.lit(), open(), r.m.levels[0].cursor())
	}

	// Resting on another item closes the submenu.
	hover(0, copyPath)
	r.rest()
	if r.lit() != "Copy path" || open() {
		t.Errorf("lit %q, submenu open %v", r.lit(), open())
	}

	// Resting on an item that a key has highlighted opens its submenu. Moving
	// within it doesn't start the wait again.
	r.keys("s")
	hover(0, sortBy)
	hover(0, sortBy)
	if len(r.waiting) != 1+1 { // the other is for the letter typed to expire
		t.Errorf("%d waiting, want 2", len(r.waiting))
	}
	r.rest()
	if !open() {
		t.Error("resting on an item that was highlighted opened nothing")
	}
	hover(0, copyPath)
	r.rest()

	// A key cancels the submenu that was about to open.
	hover(0, sortBy)
	r.keys("up")
	r.rest()
	if r.lit() != "Copy path" || open() {
		t.Errorf("after a key: lit %q, submenu open %v", r.lit(), open())
	}
}

// TestSubmenuOpenedByPointer checks that a submenu opened by the pointer has
// no highlight, and leaves the keys to the menu, until a key goes into it.
func TestSubmenuOpenedByPointer(t *testing.T) {
	t.Parallel()

	r := newRig(New(fileItems()...), 64, 16).openAt(2, 1)
	rested := func() {
		r.run(r.m.hovered(r.m.levels[0], 3))
		r.rest()
	}
	rested()
	r.keys("right")
	if r.lit() != "Name" {
		t.Errorf("right: lit %q, want Name", r.lit())
	}
	r.keys("left")
	rested()
	r.keys("up")
	if r.lit() != "Copy path" || len(r.m.levels) != 1 {
		t.Errorf("up: lit %q with %d levels, want Copy path and 1", r.lit(), len(r.m.levels))
	}
}

func TestAttach(t *testing.T) {
	t.Parallel()

	r := newRig(New(Item{Label: "One"}, Item{Label: "Two"}), 30, 10)
	r.trigger = bloom.Text("[ More ]")
	r.open()
	if r.lit() != "One" {
		t.Errorf("lit %q, want the first", r.lit())
	}
	if lines := strings.Split(r.draw(), "\n"); lines[0] != "[ More ]" || !strings.HasPrefix(lines[1], "╭") {
		t.Errorf("not under the button:\n%s", r.draw())
	}
	r.m.Toggle()
	r.draw()
	if r.m.IsOpen() {
		t.Error("Toggle left it open")
	}
	r.m.Side(bloom.Right, bloom.Start).Toggle()
	if got := r.draw(); !strings.HasPrefix(got, "[ More ]╭") {
		t.Errorf("not beside the button:\n%s", got)
	}
}

// TestOpenKey checks where the menu key opens the menu of an area, and that
// it closes it again.
func TestOpenKey(t *testing.T) {
	t.Parallel()

	r := newRig(New(Item{Label: "One"}), 30, 10)
	r.keys("menu")
	if r.lit() != "One" || !strings.HasPrefix(r.draw(), "╭") {
		t.Errorf("lit %q, want the first, at the top left:\n%s", r.lit(), r.draw())
	}
	r.keys("menu")
	if r.m.IsOpen() {
		t.Error("the key left it open")
	}

	// The menu goes below the rectangle it's for, or above it where there's no
	// room below, so that it never covers it.
	for y, top := range map[int]int{2: 3, 8: 5} {
		r.m.KeyRect(func(*bloom.Frame) (image.Rectangle, bool) { return image.Rect(4, y, 9, y+1), true })
		r.keys("menu")
		if lines := strings.Split(r.draw(), "\n"); len(lines) <= top || !strings.HasPrefix(lines[top], "    ╭") {
			t.Errorf("for row %d it's not on row %d:\n%s", y, top, r.draw())
		}
		r.keys("menu")
	}
}

// TestKeyRectOfList checks that the menu key opens the menu under the row of
// a list's cursor, also once the list has scrolled.
func TestKeyRectOfList(t *testing.T) {
	t.Parallel()

	names := make([]string, 30)
	for i := range names {
		names[i] = "row " + strconv.Itoa(i)
	}
	files := collection.New(collection.Strings(names...))
	m := New(Item{Label: "Open"}).KeyRect(files.CursorRect)
	m.Styles(still(m.styles.Get()))
	ui := bloom.New()
	draw := func() []string { return strings.Split(screen(ui.Render(30, 12, m.Area(files))), "\n") }
	draw()
	for _, k := range []string{"row 3", "row 20", "row 12"} {
		files.SetCursor(k)
		draw()
		ui.Key(press("menu"))
		lines := draw()
		at := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "▎ "+k) })
		below := at >= 0 && at+1 < len(lines) && strings.Contains(lines[at+1], "╭")
		above := at > 0 && strings.Contains(lines[at-1], "╰")
		if !below && !above {
			t.Errorf("%s: the menu isn't beside its row:\n%s", k, strings.Join(lines, "\n"))
		}
		m.Close()
	}
}

// TestOpenKeyFocus checks that with the model's focus, the menu key opens the
// menu of the area that the focus is in, under what has the focus.
func TestOpenKeyFocus(t *testing.T) {
	t.Parallel()

	var focus bloom.Focus
	ui := bloom.New(bloom.WithFocus(&focus))
	a, b := New(Item{Label: "In A"}).FocusFrom(&focus), New(Item{Label: "In B"}).FocusFrom(&focus)
	b.Styles(still(b.styles.Get()))
	field := func(id bloom.ID) bloom.Child {
		return bloom.Column(bloom.Fixed(1, nil), bloom.Fixed(1, bloom.Text("field").ID(id).Focusable()), bloom.Fill(nil))
	}
	draw := func() string {
		return screen(ui.Render(40, 6, bloom.Row(bloom.Fill(a.Area(field("a"))), bloom.Fill(b.Area(field("b"))))))
	}
	draw()
	focus.Set("b")
	draw()
	ui.Key(press("menu"))
	if a.IsOpen() || !b.IsOpen() {
		t.Fatalf("open: %v and %v, want only the second", a.IsOpen(), b.IsOpen())
	}
	if lines := strings.Split(draw(), "\n"); len(lines) < 3 || !strings.HasPrefix(lines[2], strings.Repeat(" ", 20)+"╭") {
		t.Errorf("not under the field:\n%s", draw())
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"menu.down": {"j"}})
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(New(fileItems()...).Rebind(km), 64, 16).openAt(2, 1).keys("j", "j")
	if r.lit() != "Open in new tab" {
		t.Errorf("lit %q, want Open in new tab", r.lit())
	}
}

// TestKeysTaken checks which keys the open menu keeps from what's under it.
func TestKeysTaken(t *testing.T) {
	t.Parallel()

	r := newRig(New(fileItems()...), 64, 16)
	if _, used := r.m.HandleKey(press("down"), r.ui.Frame()); used {
		t.Error("the closed menu used a key")
	}
	r.openAt(2, 1)
	for k, want := range map[string]bool{"q": true, "z": true, "left": true, "enter": true, "ctrl+c": false, "tab": false} {
		if _, used := r.m.HandleKey(press(k), r.ui.Frame()); used != want {
			t.Errorf("%s: used %v, want %v", k, used, want)
		}
	}
	if cmd, used := r.m.HandleKey(press("esc"), r.ui.Frame()); !used || cmd == nil || r.m.IsOpen() {
		t.Errorf("esc: used %v, open %v", used, r.m.IsOpen())
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()
	for v, want := range map[fmt.Stringer]string{
		Action: "action", Radio: "radio", Radio + 1: "kind(3)",
		Normal: "normal", Compact: "compact", Spacious: "spacious", Spacious + 1: "density(3)",
		Borderless: "borderless", Bordered: "bordered", Bordered + 1: "frame(2)",
	} {
		if got := v.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// Help lists each of the open menu's keys once.
func TestBindings(t *testing.T) {
	t.Parallel()

	r := newRig(New(fileItems()...), 60, 20).openAt(2, 2)
	r.keys("s", "right") // opens a submenu
	n := map[string]int{}
	for _, scope := range r.ui.Bindings() {
		for _, b := range scope.Bindings {
			n[b.Label]++
		}
	}
	for _, label := range []string{"up", "down", "pick", "close"} {
		if n[label] != 1 {
			t.Errorf("%q is listed %d times, want once: %v", label, n[label], n)
		}
	}
}

// TestReason checks that an item that can't be picked says why, in the
// program's words or the status's.
func TestReason(t *testing.T) {
	t.Parallel()

	r := newRig(New(
		Item{Label: "Drop", Status: feedback.Denied},
		Item{Label: "Edit", Status: feedback.ReadOnly, Why: "sealed"},
		Item{Label: "Ship", Status: feedback.Pending, Why: "waits for approval"},
	), 60, 10).openAt(0, 0)
	got := r.draw()
	for _, want := range []string{"⊘ Drop  " + feedback.Denied.Reason(), "◇ Edit  sealed", "⧗ Ship  "} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "waits") {
		t.Errorf("an item that can be picked shows a reason:\n%s", got)
	}
}

// TestReplacedWhileHovering checks that items replaced before the pointer has
// rested long enough don't open a submenu that's gone.
func TestReplacedWhileHovering(t *testing.T) {
	t.Parallel()

	r := newRig(New(fileItems()...), 64, 16).openAt(2, 1)
	r.run(r.m.hovered(r.m.levels[0], 3))
	r.m.SetItems(Item{Label: "Only"})
	r.rest()
	if len(r.m.levels) != 1 {
		t.Errorf("%d levels, want 1", len(r.m.levels))
	}

	// A submenu also closes when its item can't be picked anymore.
	items := fileItems()
	r.m.SetItems(items...)
	r.keys("s", "right")
	items[3].Status = feedback.ReadOnly
	r.m.SetItems(items...)
	if r.lit() != "Sort by" || len(r.m.levels) != 1 {
		t.Errorf("lit %q with %d levels, want Sort by and 1", r.lit(), len(r.m.levels))
	}
}

// TestItemsFuncAfterPickMsg checks that a menu that stays open shows the
// state the program has once it has handled the [PickMsg], and says so when
// that leaves no items.
func TestItemsFuncAfterPickMsg(t *testing.T) {
	t.Parallel()

	wrap, gone := false, false
	m := New().StayOpen(true).ItemsFunc(func() []Item {
		if gone {
			return nil
		}
		return []Item{{Label: "Wrap", Kind: Check, On: wrap}}
	})
	r := newRig(m, 40, 10).openAt(1, 1).keys("down")
	pick := func() tea.Msg {
		t.Helper()
		cmd, _ := r.ui.Key(press("enter"))
		msg, ok := cmd().(PickMsg)
		if !ok {
			t.Fatal("no PickMsg")
		}
		// The menu gets the message before the program acts on it.
		cmd, used := m.Update(msg, r.ui.Frame())
		if used || cmd == nil {
			t.Fatalf("used %v, command %v", used, cmd != nil)
		}
		wrap = msg.Item.On
		cmd, _ = m.Update(cmd(), r.ui.Frame())
		if cmd == nil {
			return nil
		}
		return cmd()
	}
	pick()
	if !wrap || !strings.Contains(r.draw(), "✓ Wrap") {
		t.Errorf("wrap is %v, and the menu shows:\n%s", wrap, r.draw())
	}
	gone = true
	if _, ok := pick().(overlay.ClosedMsg); !ok || m.IsOpen() {
		t.Errorf("closed with a message %v, open %v", ok, m.IsOpen())
	}
}

// TestPointerRests checks that a pointer that doesn't move leaves the
// highlight to the keys, though items scroll past under it.
func TestPointerRests(t *testing.T) {
	t.Parallel()

	items := make([]Item, 30)
	for i := range items {
		items[i].Label = "Item " + strconv.Itoa(i+1)
	}
	r := newRig(New(items...), 24, 10).openAt(0, 0)
	r.run(r.ui.Update(tea.MouseMotionMsg{X: 4, Y: 5}))
	r.draw()
	if r.lit() != "Item 5" {
		t.Fatalf("lit %q after the pointer moved, want Item 5", r.lit())
	}
	for range 20 {
		r.keys("down")
		r.run(r.ui.Update(redraw.Msg{})) // the Root looks at what's under the pointer
	}
	if r.lit() != "Item 25" {
		t.Errorf("lit %q, want Item 25", r.lit())
	}
}

// TestGlide checks that a key moves the highlight over the frames of the rows'
// Glide, though the menu moves it rather than the collection's own keys.
func TestGlide(t *testing.T) {
	t.Parallel()

	sc := depths()["truecolor"]
	st := DefaultStyles(sc)
	st.Rows.Glide = sc.Theme().Motion(style.MotionChange)
	r := newRig(New(fileItems()...).Styles(st), 64, 16).openAt(2, 1).keys("down")
	cmd, _ := r.ui.Key(press("down"))
	frames := 0
	var count func(cmd tea.Cmd)
	count = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				count(c)
			}
		case redraw.Msg:
			frames++
		}
	}
	count(cmd)
	if frames < 5 {
		t.Errorf("the move asked for %d frames, want those of the glide", frames)
	}
}
