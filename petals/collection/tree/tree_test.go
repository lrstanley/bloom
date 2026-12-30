// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tree

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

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

// find returns the first message of type T in ms.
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
	if rest, ok := strings.CutPrefix(s, "alt+"); ok {
		k := press(rest)
		k.Mod |= tea.ModAlt
		k.Text = ""
		return k
	}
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
	}
	r, _ := utf8.DecodeRuneInString(s)
	return tea.KeyPressMsg{Code: r, Text: s}
}

// ui is a tree drawn on screen in a Root, which routes its keys.
type ui struct {
	t    *testing.T
	root *bloom.Root
	m    *Model
}

func newUI(t *testing.T, m *Model) *ui {
	t.Helper()
	u := &ui{t: t, root: bloom.New(), m: m}
	u.draw()
	return u
}

func (u *ui) draw() string { return u.root.Render(50, 12, u.m) }

// view draws the tree and returns the text on screen, without styles.
func (u *ui) view() string { return ansi.Strip(u.draw()) }

// keys presses each key in turn through the Root, and draws the tree after
// each. It returns the messages that result.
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

func cursorKey(m *Model) string {
	_, k, _ := m.Cursor()
	return k
}

// files returns the items of a project's files. src has its children, and
// those of vendor haven't been read.
func files() Items {
	return Items{
		{Key: "src", Text: "src/", Children: Items{
			{Key: "src/main.go", Text: "main.go", Hint: "2.1K"},
			{Key: "src/gen", Text: "gen/", Children: Items{
				{Key: "src/gen/generate.go", Text: "generate.go"},
				{Key: "src/gen/types.go", Text: "types.go"},
			}},
		}},
		{Key: "vendor", Text: "vendor/", Lazy: true},
		{Key: "go.mod", Text: "go.mod"},
	}
}

// shown returns the keys of the rows shown, each after one dot per level of
// depth.
func shown(m *Model) []string {
	c := m.Collection()
	out := make([]string, 0, c.Len())
	for j := range c.Len() {
		r := c.Row(j)
		out = append(out, strings.Repeat(".", r.Depth)+r.Key)
	}
	return out
}

func TestExpandAndCollapse(t *testing.T) {
	t.Parallel()

	m := New(files())
	u := newUI(t, m)
	ms := u.keys("right")
	if e, ok := find[ExpandMsg](ms); !ok || e.Key != "src" || !e.Expanded || e.ID != m.ID() {
		t.Fatalf("right: %#v", ms)
	}
	// Right on an expanded branch steps into it. Left goes back to the
	// parent, and left again collapses the parent.
	u.keys("right", "down", "right", "right")
	if got := cursorKey(m); got != "src/gen/generate.go" {
		t.Fatalf("into gen: on %q", got)
	}
	u.keys("left")
	if got := cursorKey(m); got != "src/gen" {
		t.Fatalf("left: on %q", got)
	}
	u.keys("left")
	if m.Expanded("src/gen") {
		t.Fatal("left on an open branch didn't collapse it")
	}
	want := []string{"src", ".src/main.go", ".src/gen", "vendor", "go.mod"}
	if got := shown(m); !slices.Equal(got, want) {
		t.Fatalf("shown %v, want %v", got, want)
	}
}

func TestActivate(t *testing.T) {
	t.Parallel()

	// A leaf activates; a branch expands or collapses instead.
	m := New(files())
	u := newUI(t, m)
	if _, ok := find[ActivateMsg](u.keys("enter")); ok || !m.Expanded("src") {
		t.Fatal("enter on a branch activated it rather than expanding it")
	}
	m.SetCursor("go.mod")
	a, ok := find[ActivateMsg](u.keys("enter"))
	if !ok || a.Key != "go.mod" || a.Item.Text != "go.mod" || a.Index != 2 {
		t.Fatalf("enter on go.mod: %#v", a)
	}
}

func TestLazyLoad(t *testing.T) {
	t.Parallel()

	src := files()
	m := New(src)
	u := newUI(t, m)
	m.SetCursor("vendor")
	ms := u.keys("right")
	ld, ok := find[LoadMsg](ms)
	if !ok || ld.Key != "vendor" || !ld.Item.Lazy {
		t.Fatalf("expanding vendor asked for nothing: %#v", ms)
	}
	if !m.Loading("vendor") || !strings.Contains(u.view(), "loading…") {
		t.Fatalf("vendor isn't loading:\n%s", u.view())
	}
	// Expanding it again while it loads doesn't ask again.
	if _, again := find[LoadMsg](u.keys("left", "right")); again {
		t.Fatal("asked again while loading")
	}

	// The program gives the children, and says they were read.
	src[1].Children = Items{{Key: "vendor/x", Text: "x/"}, {Key: "vendor/y", Text: "y.go"}}
	m.SetSource(src).Loaded("vendor", nil)
	if m.Loading("vendor") || strings.Contains(u.view(), "loading…") {
		t.Fatalf("still loading:\n%s", u.view())
	}
	if want := []string{"src", "vendor", ".vendor/x", ".vendor/y", "go.mod"}; !slices.Equal(shown(m), want) {
		t.Fatalf("shown %v, want %v", shown(m), want)
	}
}

func TestLoadedBySource(t *testing.T) {
	t.Parallel()

	// Giving the children is enough to stop the branch from loading.
	src := files()
	m := New(src)
	m.SetCursor("vendor")
	newUI(t, m).keys("right")
	src[1].Children = Items{{Key: "vendor/x", Text: "x"}}
	m.SetSource(src)
	if m.Loading("vendor") {
		t.Fatal("still loading with its children given")
	}
}

func TestLoadFailsAndRetries(t *testing.T) {
	t.Parallel()

	m := New(files())
	u := newUI(t, m)
	m.SetCursor("vendor")
	u.keys("right")
	m.Loaded("vendor", errors.New("permission denied"))
	if m.Expanded("vendor") || m.Failed("vendor") != "permission denied" {
		t.Fatalf("expanded %v, failed %q", m.Expanded("vendor"), m.Failed("vendor"))
	}
	if v := u.view(); !strings.Contains(v, "✗") || !strings.Contains(v, "permission denied  r retry") {
		t.Fatalf("no failure shown:\n%s", v)
	}
	// r tries again, in place.
	ld, ok := find[LoadMsg](u.keys("r"))
	if !ok || ld.Key != "vendor" || !m.Loading("vendor") || m.Failed("vendor") != "" || !m.Expanded("vendor") {
		t.Fatalf("r: load %v, loading %v, failed %q", ok, m.Loading("vendor"), m.Failed("vendor"))
	}
	// Expanding the branch tries again too, after another failure.
	m.Loaded("vendor", errors.New("timeout"))
	if _, asked := find[LoadMsg](u.keys("right")); !asked || !m.Loading("vendor") {
		t.Fatal("right on a failed branch didn't try again")
	}
}

func TestFilterKeepsAncestors(t *testing.T) {
	t.Parallel()

	m := New(files())
	u := newUI(t, m)
	u.keys("/", "g", "e", "n")
	if !m.Filtering() || m.Query() != "gen" {
		t.Fatalf("filtering %v, query %q", m.Filtering(), m.Query())
	}
	want := []string{"src", ".src/gen", "..src/gen/generate.go"}
	if got := shown(m); !slices.Equal(got, want) {
		t.Fatalf("shown %v, want %v", got, want)
	}
	if v := u.view(); !strings.Contains(v, "/ gen") || !strings.Contains(v, "2 matches") {
		t.Fatalf("the filter's line:\n%s", v)
	}
	// Typing r goes to the filter, not to retry.
	u.keys("r")
	if m.Query() != "genr" {
		t.Fatalf("query %q", m.Query())
	}
	// Esc clears the filter and puts back what was expanded, which was
	// nothing.
	u.keys("esc")
	if all := []string{"src", "vendor", "go.mod"}; !slices.Equal(shown(m), all) {
		t.Fatalf("after esc, shown %v", shown(m))
	}
}

func TestStableKeys(t *testing.T) {
	t.Parallel()

	// What's expanded, what's selected and the cursor follow their keys when
	// the items are read again in another order, with more of them.
	m := New(files()).Selection(SelectMultiple)
	m.SetExpanded("src", true).SetExpanded("src/gen", true).SetSelected("src/gen/types.go", "go.mod")
	m.SetCursor("src/gen/types.go")
	again := Items{
		{Key: "go.mod", Text: "go.mod"},
		{Key: "README.md", Text: "README.md"},
		{Key: "src", Text: "src/", Children: Items{
			{Key: "src/gen", Text: "gen/", Children: Items{
				{Key: "src/gen/types.go", Text: "types.go"},
				{Key: "src/gen/generate.go", Text: "generate.go"},
			}},
		}},
	}
	m.SetSource(again)
	if !m.Expanded("src") || !m.Expanded("src/gen") || cursorKey(m) != "src/gen/types.go" {
		t.Fatalf("expanded %v %v, cursor %q", m.Expanded("src"), m.Expanded("src/gen"), cursorKey(m))
	}
	if got := m.Selected(); !slices.Equal(got, []string{"go.mod", "src/gen/types.go"}) {
		t.Fatalf("selected %v", got)
	}
}

func TestReveal(t *testing.T) {
	t.Parallel()

	m := New(files())
	if !m.Reveal("src/gen/types.go") || cursorKey(m) != "src/gen/types.go" || !m.Expanded("src/gen") {
		t.Fatalf("reveal: cursor %q", cursorKey(m))
	}
	if m.Reveal("nope") {
		t.Fatal("revealed what isn't there")
	}
}

func TestMarkedInside(t *testing.T) {
	t.Parallel()

	// A collapsed branch says how many are marked inside it, at any depth.
	m := New(files()).Selection(SelectMultiple)
	u := newUI(t, m)
	m.SetSelected("src/main.go", "src/gen/types.go")
	if v := u.view(); !strings.Contains(v, "src/  2 marked") || !strings.Contains(v, "2 selected") {
		t.Fatalf("no count:\n%s", v)
	}
	u.keys("right") // expanded, it shows them instead
	if v := u.view(); strings.Contains(v, "src/  2 marked") || !strings.Contains(v, "gen/  1 marked") {
		t.Fatalf("expanded:\n%s", v)
	}
	u.keys("down", "space") // main.go's mark off
	m.SetExpanded("src", false)
	if v := u.view(); !strings.Contains(v, "src/  1 marked") {
		t.Fatalf("after a mark came off:\n%s", v)
	}
}

func TestMoveKeys(t *testing.T) {
	t.Parallel()

	m := New(files()).Movable(true).SetExpanded("src", true)
	u := newUI(t, m)
	m.SetCursor("src/gen")
	d, ok := find[DropMsg](u.keys("alt+up"))
	if !ok || d.ID != m.ID() || !slices.Equal(d.Keys, []string{"src/gen"}) || d.Parent != "src" || d.Before != "src/main.go" || d.Index != 0 {
		t.Fatalf("alt+up: %#v", d)
	}
	d, _ = find[DropMsg](u.keys("alt+left"))
	if d.Parent != "" || d.Before != "vendor" || d.Index != 1 {
		t.Fatalf("alt+left: %#v", d)
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"tree.filter": {"f"}, "collection.expand": {"o"}})
	if err != nil {
		t.Fatal(err)
	}
	m := New(files()).Rebind(km)
	u := newUI(t, m)
	u.keys("o")
	if !m.Expanded("src") {
		t.Fatal("o didn't expand")
	}
	u.keys("f")
	if !m.Filtering() {
		t.Fatal("f didn't open the filter")
	}
}

func TestOwnRouting(t *testing.T) {
	t.Parallel()

	// Without Root.Key, HandleKey takes the keys.
	m := New(files())
	if _, used := m.HandleKey(press("right"), nil); !used || !m.Expanded("src") {
		t.Fatal("right wasn't used")
	}
	if _, used := m.HandleKey(press("x"), nil); used {
		t.Fatal("x was used")
	}
}

func TestMarkUnread(t *testing.T) {
	t.Parallel()

	// If a directory is marked before it's read, what it holds is marked
	// once it's read.
	src := files()
	m := New(src).Selection(SelectMultiple)
	u := newUI(t, m)
	m.SetCursor("vendor")
	u.keys("space", "right")
	src[1].Children = Items{{Key: "vendor/x", Text: "x/"}, {Key: "vendor/y", Text: "y.go"}}
	m.SetSource(src).Loaded("vendor", nil)
	if got, want := m.Selected(), []string{"vendor", "vendor/x", "vendor/y"}; !slices.Equal(got, want) {
		t.Fatalf("selected %q, want %q", got, want)
	}

	// Taking the mark off one of its children leaves the directory partly
	// marked.
	m.SetCursor("vendor/y")
	u.keys("space")
	if !strings.Contains(u.view(), "▣ vendor/") {
		t.Fatalf("vendor isn't partly marked:\n%s", u.view())
	}
}

func TestSticky(t *testing.T) {
	t.Parallel()

	var gen Items
	for i := range 20 {
		gen = append(gen, Item{Key: "src/gen/" + strconv.Itoa(i), Text: strconv.Itoa(i) + ".go"})
	}
	src := Items{
		{Key: "src", Text: "src/", Children: Items{
			{Key: "src/main.go", Text: "main.go"},
			{Key: "src/gen", Text: "gen/", Children: gen},
		}},
		{Key: "go.mod", Text: "go.mod"},
		{Key: "go.sum", Text: "go.sum"},
	}
	m := New(src).Sticky(true).SetExpanded("src", true).SetExpanded("src/gen", true)
	u := newUI(t, m)
	// The branches that the top row is in stay above it, each below the one
	// it's in.
	for range 15 {
		u.keys("down")
	}
	screen := strings.Split(u.view(), "\n")
	if !strings.Contains(screen[0], "▾ src/") || !strings.Contains(screen[1], "▾ gen/") || strings.Contains(u.view(), "main.go") {
		t.Fatalf("src/ and gen/ aren't at the top:\n%s", u.view())
	}
	// Left goes to the branch that the cursor is in, in its usual place.
	u.keys("left")
	if got := cursorKey(m); got != "src/gen" || strings.Count(u.view(), "gen/") != 1 {
		t.Fatalf("left went to %s:\n%s", got, u.view())
	}
}
