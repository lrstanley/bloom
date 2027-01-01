// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/vt"
	"github.com/charmbracelet/x/ansi"
)

// plain draws m at w×h without styles, and trims the spaces at the end of
// each line.
func plain(m *Model, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, m)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func TestGuides(t *testing.T) {
	t.Parallel()

	st := DefaultStyles(style.Default().Scope)
	st.Guide = GuideLines
	m := New(Items{
		{Key: "a", Text: "a", Children: Items{
			{Key: "a/b", Text: "b", Children: Items{{Key: "a/b/c", Text: "c"}, {Key: "a/b/d", Text: "d"}}},
			{Key: "a/e", Text: "e"},
		}},
		{Key: "f", Text: "f", Children: Items{{Key: "f/g", Text: "g"}}},
	}).Styles(st).HideScrollbar(true)
	m.SetExpanded("a", true).SetExpanded("a/b", true).SetExpanded("f", true)
	want := strings.Join([]string{
		"▎ ▾ a",
		"  ├─▾ b",
		"  │ ├── c",
		"  │ └── d",
		"  └── e",
		"  ▾ f",
		"  └── g",
	}, "\n")
	if got := plain(m, 20, 7); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	// The lines follow the rows a filter shows.
	m.Filter("c")
	want = strings.Join([]string{
		"  ▾ a",
		"  └─▾ b",
		"▎   └── c",
	}, "\n")
	if got := plain(m, 20, 7); got != want {
		t.Fatalf("filtered, got:\n%s\nwant:\n%s", got, want)
	}

	// The lines also go on down a row taller than one line.
	m.Filter("").Render(func(r Row) bloom.Child { return bloom.Text(r.Item.Text + "\n" + r.Item.Text) })
	want = strings.Join([]string{
		"▎ ▾ a",
		"▎ │ a",
		"  ├─▾ b",
		"  │ │ b",
		"  │ ├── c",
		"  │ │   c",
		"  │ └── d",
		"  │     d",
		"  └── e",
		"      e",
	}, "\n")
	if got := plain(m, 20, 10); got != want {
		t.Fatalf("tall, got:\n%s\nwant:\n%s", got, want)
	}
}

func TestNoArrows(t *testing.T) {
	t.Parallel()

	// Without arrows, a tree shows only its indent.
	st := DefaultStyles(style.Default().Scope)
	st.Expanded, st.Collapsed, st.Lead = "", "", ""
	m := New(tree()).Styles(st).HideScrollbar(true).SetExpanded("src", true)
	want := strings.Join([]string{" src", "   main.go", "   util", " docs", " go.mod"}, "\n")
	if got := plain(m, 20, 5); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestTypingKeys(t *testing.T) {
	t.Parallel()

	km := DefaultKeyMap().Typing()
	if slices.Contains(km.Down.Keys, "j") || !slices.Contains(km.Down.Keys, "down") || km.Down.Help != "↓" {
		t.Fatalf("down: %v, help %q", km.Down.Keys, km.Down.Help)
	}
	for _, b := range []key.Binding{km.Activate, km.Toggle, km.Home, km.ClearSelection, km.SelectAll, km.MoveUp, km.Indent} {
		if b.Enabled() {
			t.Fatalf("%s is on while typing", b.ID)
		}
	}
}

func TestMoveKeys(t *testing.T) {
	t.Parallel()

	m := New(tree()).Movable(true).SetExpanded("src", true)
	drop := func(at string, k string) DropMsg {
		t.Helper()
		if !m.SetCursor(at) {
			t.Fatalf("no %s", at)
		}
		msg, ok := find[DropMsg](keys(t, m, k))
		if !ok {
			t.Fatalf("%s on %s sent no drop", k, at)
		}
		return msg
	}
	for _, c := range []struct {
		at, key string
		want    DropMsg
	}{
		{"src/main.go", "alt+down", DropMsg{Parent: "src", Index: 2}},
		{"src/util", "alt+up", DropMsg{Parent: "src", Before: "src/main.go", Index: 0}},
		{"src/main.go", "alt+left", DropMsg{Before: "docs", Index: 1}},
		{"docs", "alt+right", DropMsg{Parent: "src", Index: 2}},
		{"go.mod", "alt+right", DropMsg{Parent: "docs", Index: 0}},
		{"docs", "alt+down", DropMsg{Index: 3}},
	} {
		got := drop(c.at, c.key)
		c.want.ID, c.want.Keys = m.ID(), []string{c.at}
		if !slices.Equal(got.Keys, c.want.Keys) || got.Parent != c.want.Parent || got.Before != c.want.Before || got.Index != c.want.Index {
			t.Fatalf("%s on %s: got %+v, want %+v", c.key, c.at, got, c.want)
		}
	}

	// None of these items has a place to go. The first can't go up, nor the
	// last down. A top-level item can't go out, and an item after a leaf
	// can't go in.
	for _, c := range [][2]string{{"src", "alt+up"}, {"go.mod", "alt+down"}, {"src", "alt+left"}, {"src/util", "alt+right"}} {
		m.SetCursor(c[0])
		if msg, ok := find[DropMsg](keys(t, m, c[1])); ok {
			t.Fatalf("%s on %s sent %+v", c[1], c[0], msg)
		}
	}

	// Items can't be moved while there's a filter.
	m.Filter("go")
	if _, used := m.HandleKey(press("alt+up"), nil); used {
		t.Fatal("alt+up moved while filtering")
	}
}

func TestMouseMove(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		from, to string
		dx       int // cells from the start of the text of to
		want     string
	}{
		// Dropped on a branch's text, it goes into the branch, first.
		{"into", "go.mod", "src", 0, `dropped go.mod in "src" before "src/main.go" at 0`},
		// Dropped into the branch it's already in, it goes before the first
		// of the others.
		{"into-own", "main.go", "src", 0, `dropped src/main.go in "src" before "src/util" at 1`},
		// Dropped left of a branch's arrow, or on a leaf, it goes before
		// that row.
		{"before-branch", "go.mod", "docs", -4, `dropped go.mod in "" before "docs" at 1`},
		{"before-leaf", "src", "go.mod", 0, `dropped src in "" before "go.mod" at 2`},
		{"up-a-level", "main.go", "docs", -4, `dropped src/main.go in "" before "docs" at 1`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := New(tree()).Movable(true).SetExpanded("src", true)
			h := drive(t, m, 70, 6)
			h.Wait("main.go")
			moveDrag(h, h.Locate(reel.Contains(tt.from)), h.Locate(reel.Contains(tt.to)).Offset(tt.dx, 0))
			h.Wait(tt.want).Wait("on " + strings.Split(tt.want, " ")[1] + " |")
		})
	}
}

func TestMouseMoveEnd(t *testing.T) {
	t.Parallel()

	// Dropped below the last row, it goes after that row, at the top level.
	m := New(tree()).Movable(true)
	h := drive(t, m, 70, 6)
	moveDrag(h, h.Locate(reel.Contains("src")), h.Locate(reel.Contains("go.mod")).Offset(0, 2))
	h.Wait(`dropped src in "" before "" at 3`)
}

func TestMouseMoveNowhere(t *testing.T) {
	t.Parallel()

	// Dropping an item into itself, or where it already is, isn't a move.
	// The drag isn't a click either.
	m := New(tree()).Movable(true).SetExpanded("src", true)
	h := hold(t, m)
	for _, tt := range []struct{ from, to string }{{"src", "main.go"}, {"docs", "go.mod"}} {
		to := h.at(tt.to, 0)
		h.drag(h.at(tt.from, 0), to)
		_, cmd := h.a.Update(tea.MouseReleaseMsg(to))
		got := msgs(cmd)
		_, moved := find[DropMsg](got)
		_, clicked := find[ActivateMsg](got)
		_, toggled := find[ExpandMsg](got)
		if moved || clicked || toggled {
			t.Errorf("dragging %s onto %s sent %+v", tt.from, tt.to, got)
		}
		if row, _ := m.Cursor(); row.Key != tt.from {
			t.Errorf("dragging %s left the cursor on %q", tt.from, row.Key)
		}
	}
}

func TestMouseMoveMarker(t *testing.T) {
	t.Parallel()

	// During the drag, a line shows where the item would go, indented to the
	// depth it would have.
	m := New(tree()).Movable(true).SetExpanded("src", true)
	h := drive(t, m, 70, 7)
	from := h.Locate(reel.Contains("go.mod"))
	to := h.Locate(reel.Contains("main.go"))
	h.Mouse(vt.MousePress, vt.MouseLeft, from.X, from.Y)
	h.Mouse(vt.MouseMotion, vt.MouseLeft, to.X, to.Y)
	h.Wait("──────")
	got := strings.Split(h.View(), "\n")
	if !strings.HasPrefix(got[1], "    ───") || !strings.Contains(got[2], "main.go") {
		t.Fatalf("no line above main.go:\n%s", h.View())
	}
	h.Mouse(vt.MouseRelease, vt.MouseLeft, to.X, to.Y)
	h.Wait(`dropped go.mod in "src" before "src/main.go" at 0`).WaitNot("──")
}

// held is a collection drawn without a terminal, so that a test can change
// the rows while a drag holds an item.
type held struct {
	t *testing.T
	a *term
}

func hold(t *testing.T, m *Model) held {
	t.Helper()
	h := held{t: t, a: &term{ui: bloom.New(), list: m, w: 40, h: 12}}
	h.a.View()
	return h
}

// at returns where text is drawn, dx cells from its start.
func (h held) at(text string, dx int) tea.Mouse {
	h.t.Helper()
	for y, line := range strings.Split(ansi.Strip(h.a.View().Content), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			return tea.Mouse{X: ansi.StringWidth(before) + dx, Y: y, Button: tea.MouseLeft}
		}
	}
	h.t.Fatalf("%q isn't drawn:\n%s", text, ansi.Strip(h.a.View().Content))
	return tea.Mouse{}
}

// drag presses the button on from, moves the pointer to to, and draws the
// rows again. It leaves the button down.
func (h held) drag(from, to tea.Mouse) {
	h.a.Update(tea.MouseClickMsg(from))
	h.a.View()
	h.a.Update(tea.MouseMotionMsg(to))
	h.a.View()
}

// release lets go of the button at p, and returns the move it sent, if any.
func (h held) release(p tea.Mouse) (DropMsg, bool) {
	_, cmd := h.a.Update(tea.MouseReleaseMsg(p))
	return find[DropMsg](msgs(cmd))
}

// A drag that's canceled over a place to drop moves nothing, and clicks nothing.
func TestMouseMoveCanceled(t *testing.T) {
	t.Parallel()

	for name, cancel := range map[string]tea.Msg{
		"esc":          tea.KeyPressMsg{Code: tea.KeyEscape},
		"blur":         tea.BlurMsg{},
		"lost release": tea.MouseMotionMsg{X: 4, Y: 1},
	} {
		h := hold(t, New(tree()).Movable(true))
		to := h.at("docs", 0)
		h.drag(h.at("go.mod", 0), to)
		if h.a.list.held.move == nil {
			t.Fatalf("%s: the drag didn't start", name)
		}
		_, cmd := h.a.Update(cancel)
		if msg, ok := find[DropMsg](msgs(cmd)); ok {
			t.Errorf("%s: dropped %+v", name, msg)
		}
		if strings.Contains(ansi.Strip(h.a.View().Content), "──") {
			t.Errorf("%s: the line that shows where it would go is still there", name)
		}
		if msg, ok := h.release(to); ok {
			t.Errorf("%s: the release dropped %+v", name, msg)
		}
	}
}

// A tree can have branches without arrows. Items can still be dropped into
// them, on their text.
func TestMouseMoveNoArrows(t *testing.T) {
	t.Parallel()

	st := DefaultStyles(style.Default().Scope)
	st.Expanded, st.Collapsed = "", ""
	h := hold(t, New(tree()).Movable(true).Styles(st))
	to := h.at("docs", 0)
	h.drag(h.at("go.mod", 0), to)
	if msg, ok := h.release(to); !ok || msg.Parent != "docs" {
		t.Errorf("dropped on docs: got %+v, %v; want it in docs", msg, ok)
	}
	to = h.at("docs", -1)
	h.drag(h.at("go.mod", 0), to)
	if msg, ok := h.release(to); !ok || msg.Parent != "" || msg.Before != "docs" {
		t.Errorf("dropped left of docs: got %+v, %v; want it before docs", msg, ok)
	}
}

// Nothing can be dropped into a disabled branch, as with the keys. Dropped
// on the branch, it goes before it instead. Dropped on one of its children,
// it doesn't move.
func TestMouseMoveDisabled(t *testing.T) {
	t.Parallel()

	src := tree()
	src[0].Disabled = true
	h := hold(t, New(src).Movable(true).SetExpanded("src", true))
	to := h.at("src", 0)
	h.drag(h.at("go.mod", 0), to)
	if msg, ok := h.release(to); !ok || msg.Parent != "" || msg.Before != "src" {
		t.Errorf("dropped on src: got %+v, %v; want it before src", msg, ok)
	}
	to = h.at("main.go", 0)
	h.drag(h.at("go.mod", 0), to)
	if msg, ok := h.release(to); ok {
		t.Errorf("dropped on main.go, in src: got %+v; want no move", msg)
	}
}

// A branch the item would go into is filled during the drag, and nothing
// else is.
func TestMouseMoveFillsBranch(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xff, A: 0xff}
	st := DefaultStyles(style.Default().Scope)
	st.DropInto = lipgloss.NewStyle().Background(red)
	h := hold(t, New(tree()).Movable(true).Styles(st))
	h.drag(h.at("go.mod", 0), h.at("docs", 0))
	c := canvas.Parse(h.a.View().Content, ansi.GraphemeWidth)
	for _, text := range []string{"src", "docs", "go.mod"} {
		p := h.at(text, 0)
		if filled := c.CellAt(p.X, p.Y).Style.Bg == color.Color(red); filled != (text == "docs") {
			t.Errorf("%s filled: %v", text, filled)
		}
	}
}

// The rows can change while an item is held, for example because a branch's
// children were read. The place it would go stays with the item it was
// next to, rather than with the row that item was on.
func TestMouseMoveRowsChange(t *testing.T) {
	t.Parallel()

	src := Items{
		{Key: "lazy", Text: "lazy", Branch: true},
		{Key: "src", Text: "src", Children: Items{{Key: "main.go", Text: "main.go"}, {Key: "util.go", Text: "util.go"}}},
		{Key: "docs", Text: "docs", Branch: true},
		{Key: "go.mod", Text: "go.mod"},
	}
	start := func(t *testing.T) (*Model, held, tea.Mouse) {
		t.Helper()
		m := New(src).Movable(true).SetExpanded("src", true).SetExpanded("lazy", true)
		h := hold(t, m)
		to := h.at("docs", 0)
		h.drag(h.at("src", 0), to)
		return m, h, to
	}

	t.Run("added", func(t *testing.T) {
		t.Parallel()
		m, h, to := start(t)
		read := slices.Clone(src)
		read[0].Children = Items{{Key: "a", Text: "a"}, {Key: "b", Text: "b"}}
		m.SetSource(read)
		h.a.View()
		if msg, ok := h.release(to); !ok || msg.Parent != "docs" {
			t.Errorf("got %+v, %v; want src in docs", msg, ok)
		}
	})
	t.Run("filtered", func(t *testing.T) {
		t.Parallel()
		m, h, to := start(t)
		m.Filter("docs")
		m.SetSource(slices.Insert(slices.Clone(src), 0, Item{Key: "new", Text: "new"}))
		m.Filter("")
		h.a.View()
		if msg, ok := h.release(to); !ok || msg.Parent != "docs" {
			t.Errorf("got %+v, %v; want src in docs", msg, ok)
		}
	})
	t.Run("removed", func(t *testing.T) {
		t.Parallel()
		m, h, to := start(t)
		m.SetSource(slices.Delete(slices.Clone(src), 2, 3))
		h.a.View()
		if msg, ok := h.release(to); ok {
			t.Errorf("got %+v; want no move, because docs is gone", msg)
		}
	})
}

// moveDrag drags from from to to in one move of the pointer. A drag that
// moved over the rows in between could drop on one of those, depending on
// when the rows are drawn.
func moveDrag(h *steep.Harness, from, to steep.Location) {
	h.Mouse(vt.MousePress, vt.MouseLeft, from.X, from.Y)
	h.Mouse(vt.MouseMotion, vt.MouseLeft, to.X, to.Y)
	h.Mouse(vt.MouseRelease, vt.MouseLeft, to.X, to.Y)
}
