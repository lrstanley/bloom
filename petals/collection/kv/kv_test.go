// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package kv

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const token = "acme_51Hq8Lx9Zd"

// harness draws a list with a root, and handles messages the way a program does.
// It has a clock of its own.
type harness struct {
	t      *testing.T
	r      *bloom.Root
	focus  bloom.Focus
	m      *Model
	w, h   int
	clock  time.Time
	out    string
	copied []string // what was copied, as "key=value"
}

// newHarness draws m at w×h, with the model's focus on it.
func newHarness(t *testing.T, m *Model, w, h int) *harness {
	t.Helper()
	hs := &harness{t: t, m: m, w: w, h: h, clock: time.Unix(1000, 0)}
	hs.r = bloom.New(bloom.WithFocus(&hs.focus))
	m.now = func() time.Time { return hs.clock }
	m.FocusFrom(&hs.focus).OnCopy(func(k, value string) tea.Cmd {
		hs.copied = append(hs.copied, k+"="+value)
		return nil
	}).Focus()
	hs.draw()
	return hs
}

func (hs *harness) draw() { hs.out = plain(hs.r.Render(hs.w, hs.h, hs.m)) }

// plain drops the styles in s, the spaces at the end of its lines, and the blank
// lines at its end.
func plain(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func (hs *harness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		hs.r.Update(msg)
		hs.draw()
	}
}

// press presses each of keys, which are characters or the names of keys.
func (hs *harness) press(keys ...string) {
	for _, k := range keys {
		hs.send(press(k))
	}
}

func press(k string) tea.KeyPressMsg {
	named := map[string]rune{
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"home": tea.KeyHome, "end": tea.KeyEnd, "enter": tea.KeyEnter,
	}
	if code, ok := named[k]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	code, _ := utf8.DecodeRuneInString(k)
	return tea.KeyPressMsg{Code: code, Text: k}
}

// at returns the cell where s starts on screen.
func (hs *harness) at(s string) tea.Mouse {
	hs.t.Helper()
	for y, line := range strings.Split(hs.out, "\n") {
		if before, _, ok := strings.Cut(line, s); ok {
			return tea.Mouse{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft}
		}
	}
	hs.t.Fatalf("no %q in\n%s", s, hs.out)
	return tea.Mouse{}
}

func (hs *harness) click(s string) {
	hs.t.Helper()
	at := hs.at(s)
	hs.send(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
}

func (hs *harness) hover(s string) {
	hs.t.Helper()
	at := hs.at(s)
	hs.send(tea.MouseMotionMsg{X: at.X, Y: at.Y})
}

func (hs *harness) pass(d time.Duration) { hs.clock = hs.clock.Add(d); hs.draw() }

func (hs *harness) want(lines ...string) {
	hs.t.Helper()
	if want := strings.Join(lines, "\n"); hs.out != want {
		hs.t.Fatalf("drew\n%s\nwant\n%s", hs.out, want)
	}
}

func (hs *harness) wantCopied(want ...string) {
	hs.t.Helper()
	if !slices.Equal(hs.copied, want) {
		hs.t.Fatalf("copied %q, want %q", hs.copied, want)
	}
}

func (hs *harness) wantCursor(want string) {
	hs.t.Helper()
	if it, _ := hs.m.Cursor(); it.Key != want {
		hs.t.Fatalf("the cursor is on %q, want %q", it.Key, want)
	}
}

// letters returns an item for each of the characters in s, and a heading for each
// space.
func letters(s string) []Item {
	var items []Item
	for _, r := range s {
		if r == ' ' {
			items = append(items, Heading("group"))
			continue
		}
		items = append(items, Item{Label: string(r), Value: strings.ToUpper(string(r))})
	}
	return items
}

func TestCopy(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(
		Item{Label: "region", Value: "eu-west-1"},
		Item{Label: "created", Value: "Oct 02", Copy: "2026-10-02"},
		Item{Key: "tags", Label: "labels", Badges: Tags("team:core", "pci")},
		Item{Label: "owner"},
	).Styles(brackets()), 40, 4)
	hs.want(
		"region   eu-west-1  ⧉",
		"created  Oct 02",
		"labels   [team:core] [pci]",
		"owner    —",
	)

	hs.press("enter")
	hs.want(
		"region   eu-west-1  ✓ copied",
		"created  Oct 02",
		"labels   [team:core] [pci]",
		"owner    —",
	)
	hs.pass(3 * time.Second)
	hs.want(
		"region   eu-west-1  ⧉",
		"created  Oct 02",
		"labels   [team:core] [pci]",
		"owner    —",
	)

	// A click anywhere on a row copies its value, and moves the cursor there.
	hs.click("created")
	hs.wantCursor("created")
	hs.click("pci")
	hs.wantCursor("tags")
	hs.wantCopied("region=eu-west-1", "created=2026-10-02", "tags=team:core pci")

	// There's nothing to copy in the last one.
	hs.press("end", "c")
	hs.wantCursor("owner")
	hs.click("owner")
	if hs.m.Copy("owner") != nil || hs.m.Copy("none") != nil {
		t.Error("copied an item without a value")
	}
	hs.wantCopied("region=eu-west-1", "created=2026-10-02", "tags=team:core pci")
}

// brackets returns the default styles with badges in brackets, so that they show
// without styles.
func brackets() Styles {
	st := DefaultStyles(style.Default().Scope)
	st.BadgeOpen, st.BadgeClose = "[", "]"
	return st
}

// The value goes to the terminal's clipboard by default.
func TestCopyDefault(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var found bool
		for _, msg := range run(New(Item{Label: "a", Value: "b"}).Copy("a")) {
			found = found || msg == tea.SetClipboard("b")()
		}
		if !found {
			t.Error("copying didn't set the clipboard")
		}
	})
}

// run returns the messages of cmd and of the commands in it.
func run(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		out = append(out, run(c)...)
	}
	return out
}

// Where "✓ copied" has no room after the value, it covers the end of the row. The
// value doesn't move.
func TestCopiedNoRoom(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(Item{Label: "image", Value: "ghcr.io/acme/api-gateway:2.4.1"}), 30, 1)
	hs.want("image  ghcr.io/acme/api-gatew…")
	hs.press("c")
	hs.want("image  ghcr.io/acme/a ✓ copied")
	hs.wantCopied("image=ghcr.io/acme/api-gateway:2.4.1")
	if w := ansi.StringWidth(hs.out); w != 30 {
		t.Errorf("the row is %d cells wide, want 30", w)
	}
}

func TestSecret(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(
		Item{Label: "region", Value: "eu"},
		Item{Label: "api key", Value: token, Secret: true},
	), 50, 2)
	hidden := []string{"region   eu", "api key  ••••••••••••  ○ show"}
	hs.want(hidden[0]+"  ⧉", hidden[1])

	// Copying it doesn't reveal it, and the key that reveals does nothing on
	// another item.
	hs.press("v", "down", "c")
	hs.wantCopied("api key=" + token)
	hs.want(hidden[0], hidden[1]+"  ✓ copied")
	hs.pass(time.Minute)

	hs.press("v")
	hs.want(hidden[0], "api key  "+token+"  ◉ hide  ◔ 10s  ⧉")
	hs.pass(8500 * time.Millisecond)
	hs.want(hidden[0], "api key  "+token+"  ◉ hide  ◔ 2s  ⧉")
	hs.pass(1500 * time.Millisecond)
	hs.want(hidden[0], hidden[1]+"  ⧉")
	if hs.m.Revealed("api key") {
		t.Error("the secret is still revealed")
	}

	// The button reveals and hides it, and doesn't copy it.
	hs.press("home")
	hs.click("○ show")
	hs.wantCursor("api key")
	hs.want(hidden[0], "api key  "+token+"  ◉ hide  ◔ 10s  ⧉")
	hs.click("◉ hide")
	hs.want(hidden[0], hidden[1]+"  ⧉")
	hs.wantCopied("api key=" + token)
}

// The tooltip of a value that's cut has all of it. A hidden secret isn't in the
// frame at any width, not even in its tooltip.
func TestTooltip(t *testing.T) {
	t.Parallel()
	drawn := func(it Item, w int) string {
		m := New(it)
		r := bloom.New(bloom.WithTooltips(bloom.Tooltips{Delay: -1}))
		r.Render(w, 3, m)
		r.Update(tea.MouseMotionMsg{X: min(8, max(w-1, 0))})
		return plain(r.Render(w, 3, m))
	}
	if s := drawn(Item{Label: "key", Value: token}, 18); !strings.Contains(s, token) {
		t.Errorf("the tooltip doesn't have the whole value:\n%s", s)
	}
	for w := range 40 {
		s := drawn(Item{Label: "key", Value: token, Secret: true, Child: bloom.Text(token)}, w)
		if strings.Contains(s, token[:4]) {
			t.Errorf("at %d cells wide, drew the secret:\n%s", w, s)
		}
	}
}

func TestRevealFor(t *testing.T) {
	t.Parallel()
	secret := Item{Label: "key", Value: token, Secret: true}

	// Without a limit, it shows until it's hidden, and nothing counts down.
	hs := newHarness(t, New(secret).RevealFor(0).Copyable(false), 40, 1)
	hs.press("v")
	hs.pass(time.Hour)
	hs.want("key  " + token + "  ◉ hide")
	hs.press("v")
	hs.want("key  ••••••••••••  ○ show")

	// A longer one counts down only at the end.
	hs = newHarness(t, New(secret).RevealFor(time.Minute).Copyable(false), 40, 1)
	hs.press("v")
	hs.want("key  " + token + "  ◉ hide")
	hs.pass(51 * time.Second)
	hs.want("key  " + token + "  ◉ hide  ◔ 9s")

	// Without Revealable, there's no way to show it.
	hs = newHarness(t, New(secret).Revealable(false), 40, 1)
	hs.press("v")
	if hs.m.Reveal("key") != nil || hs.m.Revealed("key") {
		t.Error("revealed a secret that can't be")
	}
	hs.want("key  ••••••••••••  ⧉")
}

// Revealing a secret draws a frame for each second of the countdown, and one when
// it's hidden.
func TestRevealRedraws(t *testing.T) {
	t.Parallel()
	m := New(Item{Label: "key", Value: token, Secret: true})
	synctest.Test(t, func(t *testing.T) {
		for _, tt := range []struct {
			d    time.Duration
			want int
		}{{3 * time.Second, 3}, {500 * time.Millisecond, 1}, {time.Hour, 11}, {0, 0}} {
			if got := len(run(m.RevealFor(tt.d).Reveal("key"))); got != tt.want {
				t.Errorf("for %v, %d frames, want %d", tt.d, got, tt.want)
			}
		}
	})
}

// In a narrow list, a secret loses its countdown first, then its button, and
// then the end of its value.
func TestSecretNarrow(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		w    int
		want string
	}{
		{34, "key  acme_51Hq8Lx9Zd  ◉ hide  ◔ 9s"},
		{33, "key  acme_51Hq8Lx9Zd  ◉ hide"},
		{28, "key  acme_51Hq8Lx9Zd  ◉ hide"},
		{24, "key  acme_51Hq8…  ◉ hide"},
		{19, "key  acme_…  ◉ hide"},
		{18, "key  acme_51Hq8Lx…"},
	} {
		hs := newHarness(t, New(Item{Label: "key", Value: token, Secret: true}).Copyable(false), tt.w, 1)
		hs.press("v")
		hs.pass(time.Second)
		if hs.out != tt.want {
			t.Errorf("at %d cells, drew\n%s\nwant\n%s", tt.w, hs.out, tt.want)
		}
	}
}

func TestSetItems(t *testing.T) {
	t.Parallel()
	secret := func(k, v string) Item { return Item{Label: k, Value: v, Secret: true} }
	m := New(Item{Label: "a", Value: "1"}, secret("b", "x"), secret("c", "y"), secret("d", "z"))
	for _, k := range []string{"b", "c", "d"} {
		m.Reveal(k)
	}
	m.SetCursor("c")

	// The cursor stays on the key. Only the secret that's the same is still
	// shown.
	m.SetItems(Heading("group"), secret("c", "y"), Item{Label: "a", Value: "2"}, secret("b", "changed"))
	if it, ok := m.Cursor(); !ok || it.Key != "c" {
		t.Errorf("the cursor is on %q", it.Key)
	}
	if !m.Revealed("c") || m.Revealed("b") || m.Revealed("d") {
		t.Errorf("revealed: b %v, c %v, d %v; want only c", m.Revealed("b"), m.Revealed("c"), m.Revealed("d"))
	}
	m.SetItems(secret("b", "changed"), secret("d", "z"), secret("c", "y"))
	if m.Revealed("b") || m.Revealed("d") {
		t.Error("a secret that came back is revealed")
	}

	// The cursor's item is gone, and a heading is in its place. It passes over
	// that. There's no cursor without items.
	m.SetCursor("b")
	m.SetItems(letters(" xy")...)
	if it, _ := m.Cursor(); it.Key != "x" {
		t.Errorf("the cursor is on %q", it.Key)
	}
	m.SetItems()
	if it, ok := m.Cursor(); ok {
		t.Errorf("the cursor is on %q in an empty list", it.Key)
	}
	if m.SetCursor("a") || m.ItemID("a") != "" {
		t.Error("found an item in an empty list")
	}
	m.Focus()
	if m.Focused() || m.Reveal("a") != nil {
		t.Error("an empty list did something")
	}
}

// ANSI styles in the texts are dropped, and the caller's badges aren't changed.
func TestStyledItems(t *testing.T) {
	t.Parallel()
	badges := Tags("\x1b[31mred\x1b[m")
	m := New(Item{Label: "\x1b[1mname\x1b[m", Value: "\x1b[32mok\x1b[m", Note: "\x1b[2mnow\x1b[m", Badges: badges})
	if got, want := plain(bloom.Render(40, 1, m.Styles(brackets()))), "name  ok  [red]  now"; got != want {
		t.Errorf("drew %q, want %q", got, want)
	}
	if it, _ := m.Cursor(); it.Key != "name" || it.Value != "ok" {
		t.Errorf("item is %q=%q", it.Key, it.Value)
	}
	if badges[0].Text != "\x1b[31mred\x1b[m" {
		t.Error("changed the caller's badges")
	}
}

func TestMove(t *testing.T) {
	t.Parallel()
	// A gap of 4 between columns of at least 10 cells.
	items := append(letters("abcde fgh"), Item{Label: "w", Value: "wide", Wide: true})
	items = append(items, letters("xy")...)
	hs := newHarness(t, New(items...).Columns(2).ColumnWidth(10), 24, 9)
	hs.want(
		"a  A  ⧉       d  D",
		"b  B          e  E",
		"c  C",
		"group ──────────────────",
		"f  F          h  H",
		"g  G",
		"w  wide",
		"x  X          y  Y",
	)
	for _, tt := range []struct{ keys, want string }{
		{"right", "d"},
		{"down", "e"},
		{"down", "c"}, // the last row has one column
		{"down", "h"}, // over the heading, in the same column again
		{"down", "g"},
		{"down", "w"},
		{"down", "y"},
		{"down", "y"},
		{"right", "y"},
		{"left", "x"},
		{"up", "w"},
		{"up", "g"},
		{"up", "f"},
		{"l", "h"},
		{"k", "c"},
		{"home", "a"},
		{"end", "y"},
		{"h", "x"},
	} {
		hs.press(tt.keys)
		if it, _ := hs.m.Cursor(); it.Key != tt.want {
			t.Fatalf("after %s, the cursor is on %q, want %q", tt.keys, it.Key, tt.want)
		}
	}

	// In one column, right does nothing, and down goes in order.
	hs.w, hs.h = 23, 12
	hs.press("home", "right")
	for want := range strings.SplitSeq("bcdefghwxy", "") {
		hs.press("down")
		hs.wantCursor(want)
	}
}

// Up on the first row and down on the last go to the nodes around the list, as do
// left and right in one column.
func TestKeysPass(t *testing.T) {
	t.Parallel()
	m := New(letters("ab")...)
	m.Focus()
	var passed []string
	r := bloom.New()
	draw := func() {
		r.Render(20, 2, bloom.Column(m).Keys(key.Do(key.New("outer", "outer", "up", "down", "left"), func() tea.Cmd {
			it, _ := m.Cursor()
			passed = append(passed, it.Key)
			return nil
		})))
	}
	draw()
	for _, k := range []string{"up", "down", "down", "up", "left"} {
		r.Update(press(k))
		draw()
	}
	if want := []string{"a", "b", "a"}; !slices.Equal(passed, want) {
		t.Errorf("passed with the cursor on %q, want %q", passed, want)
	}
}

func TestHandleKey(t *testing.T) {
	t.Parallel()
	m := New(letters("abcd")...).Columns(2).ColumnWidth(8)
	f := bloom.Solve(20, 2, m)
	if _, ok := m.HandleKey(press("down"), f); ok {
		t.Error("used a key without focus")
	}
	m.Focus()
	if _, ok := m.HandleKey(press("right"), f); !ok {
		t.Error("didn't use right in two columns")
	}
	if it, _ := m.Cursor(); it.Key != "c" {
		t.Errorf("the cursor is on %q, want c", it.Key)
	}
	if _, ok := m.HandleKey(press("x"), f); ok {
		t.Error("used x")
	}
	if _, ok := m.HandleKey(press("right"), nil); ok { // one column before it's drawn
		t.Error("used right without a frame")
	}
	if cmd, ok := m.HandleKey(press("y"), nil); !ok || cmd == nil {
		t.Error("didn't copy")
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(letters("ab")...), 20, 2)
	km := DefaultKeyMap()
	km.Copy = key.New("kv.copy", "copy", "f")
	hs.m.KeyMap(km)
	hs.draw()
	hs.press("c", "enter")
	hs.wantCopied()
	hs.press("f")
	hs.wantCopied("a=A")
}

// A list that only shows its values has no focus, hint or handlers.
func TestShowOnly(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(letters("ab")...).Copyable(false), 20, 2)
	if hs.m.Focused() || hs.focus.Current() != "" {
		t.Error("took the focus")
	}
	hs.press("c", "down")
	hs.click("A")
	hs.hover("B")
	hs.want("a  A", "b  B")
	hs.wantCopied()

	// With a secret in it, a click on that reveals it.
	hs = newHarness(t, New(Item{Label: "a", Value: "A"}, Item{Label: "b", Value: "B", Secret: true}).Copyable(false), 40, 2)
	hs.click("•")
	hs.want("a  A", "b  B  ◉ hide  ◔ 10s")
	hs.click("A")
	hs.wantCopied()
	hs.wantCursor("b")
}

func TestHover(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(letters("abc")...), 20, 4)
	hs.hover("b")
	hs.want("a  A  ⧉", "b  B  ⧉", "c  C")
	hs.hover("c")
	hs.want("a  A  ⧉", "b  B", "c  C  ⧉")
	hs.send(tea.MouseMotionMsg{X: 1, Y: 3})
	hs.want("a  A  ⧉", "b  B", "c  C")
}

// Without the model's focus, a click focuses the list.
func TestOwnFocus(t *testing.T) {
	t.Parallel()
	m := New(letters("ab")...)
	r := bloom.New()
	r.Render(20, 2, m)
	r.Update(press("down"))
	if it, _ := m.Cursor(); it.Key != "a" || m.Focused() {
		t.Fatalf("the cursor is on %q, focused %v", it.Key, m.Focused())
	}
	at := tea.Mouse{X: 1, Y: 1, Button: tea.MouseLeft}
	r.Update(tea.MouseClickMsg(at))
	r.Update(tea.MouseReleaseMsg(at))
	r.Render(20, 2, m)
	if it, _ := m.Cursor(); it.Key != "b" || !m.Focused() {
		t.Fatalf("after a click, the cursor is on %q, focused %v", it.Key, m.Focused())
	}
	r.Update(press("up"))
	if it, _ := m.Cursor(); it.Key != "a" {
		t.Errorf("the cursor is on %q, want a", it.Key)
	}
	m.Blur()
	if m.Focused() {
		t.Error("focused after Blur")
	}
}

func TestFocusFrom(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(letters("ab")...).SetID("details"), 20, 2)
	if !hs.focus.Is("details") || !hs.m.Focused() {
		t.Fatal("not focused")
	}
	hs.m.Blur()
	hs.draw()
	hs.want("a  A", "b  B")
	hs.press("down")
	hs.wantCursor("a")
	hs.click("b")
	if !hs.m.Focused() {
		t.Error("a click didn't focus it")
	}
	hs.wantCursor("b")
}

func TestWrap(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(
		Item{Label: "note", Value: "three of five replicas ready"},
		Item{Label: "lines", Value: "one\ntwo"},
	).Copyable(false), 22, 6)
	hs.want("note   three of five …", "lines  one two")
	hs.m.Wrap(true)
	hs.draw()
	hs.want(
		"note   three of five",
		"       replicas ready",
		"lines  one",
		"       two",
	)

	// One item can wrap on its own.
	hs.m.Wrap(false).SetItems(
		Item{Label: "note", Value: "three of five replicas ready", Wrap: true},
		Item{Label: "lines", Value: "one\ntwo"},
	)
	hs.draw()
	hs.want("note   three of five", "       replicas ready", "lines  one two")
}

// Labels take at most two fifths of the width, and at least what LabelWidth
// says.
func TestLabelWidth(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(Item{Label: "a", Value: "b"}).Copyable(false).LabelWidth(6), 30, 1)
	hs.want("a       b")
	hs.m.SetItems(Item{Label: "a very long label", Value: "value"}).LabelWidth(0)
	hs.w = 20
	hs.draw()
	hs.want("a very …  value")
}

func TestLabelsRight(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(
		Item{Label: "a", Value: "1"}, Item{Label: "long", Value: "2"},
	).Copyable(false).Look(LabelsRight), 20, 2)
	hs.want("   a  1", "long  2")
}

// Where "✓ copied" covers the button of a secret, a click there copies again. It
// doesn't press the button.
func TestClickCopied(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(Item{Label: "api key", Value: token, Secret: true}), 30, 1)
	hs.press("c")
	hs.want("api key  •••••••••••• ✓ copied")
	hs.click("copied")
	hs.want("api key  •••••••••••• ✓ copied")
	hs.wantCopied("api key="+token, "api key="+token)
}

// A Child is drawn in place of the value, and takes its own clicks.
func TestChild(t *testing.T) {
	t.Parallel()
	hs := newHarness(t, New(
		Item{Label: "cpu", Value: "62%", Child: bloom.Text("███░░")},
		Item{Label: "mem", Child: bloom.Text("█░░░░")},
	), 24, 2)
	hs.want("cpu  ███░░", "mem  █░░░░")
	hs.click("███")
	hs.want("cpu  ███░░      ✓ copied", "mem  █░░░░")
	hs.click("█░░░")
	hs.wantCopied("cpu=62%")
}

// At every size, the frame is no wider than the list, and no value makes it
// panic.
func TestSizes(t *testing.T) {
	t.Parallel()
	m := New(details()...).Columns(3).ColumnWidth(1)
	m.Focus()
	m.Reveal("api key")
	m.Copy("image")
	for w := 1; w < 90; w++ {
		for _, wrap := range []bool{false, true} {
			for i, line := range strings.Split(bloom.Render(w, 40, m.Wrap(wrap)), "\n") {
				if got := ansi.StringWidth(line); got > w {
					t.Fatalf("at %d cells, line %d is %d wide: %q", w, i, got, line)
				}
			}
		}
	}
}

// The list keeps its height in more room, and can be measured with no limit on
// its width.
func TestInScroll(t *testing.T) {
	t.Parallel()
	m := New(letters("abcdefgh")...).Columns(2)
	f := bloom.Solve(20, 3, bloom.Scroll(m, 0).ID("pane"))
	if o, ok := f.Reveal("pane", m.ItemID("h")); !ok || o.Y != 5 {
		t.Errorf("to show the last item, scroll to %d (%v), want 5", o.Y, ok)
	}
	if r, _ := f.Rect(m.ID()); r.Dy() != 8 {
		t.Errorf("the list is %d rows tall, want 8", r.Dy())
	}
}

func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{10, 200} {
		items := make([]Item, n)
		for i := range items {
			items[i] = Item{Label: fmt.Sprintf("label %d", i), Value: "value", Badges: Tags("a", "b")}
		}
		m := New(items...).Columns(2)
		m.Focus()
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				bloom.Render(80, n, m)
			}
		})
	}
}
