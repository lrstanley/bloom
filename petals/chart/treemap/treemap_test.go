// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"cmp"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestMove(t *testing.T) {
	t.Parallel()
	p := dark(80, 24, disk())
	p.draw()
	if got := p.cursor(); got != "cache//ab12.bin" {
		t.Fatalf("it starts on %q, not on the largest", got)
	}
	// Going somewhere and back ends where it started.
	for _, ways := range [][2]string{{"right", "left"}, {"down", "up"}} {
		p.key("home")
		start := p.cursor()
		p.key(ways[0])
		if p.cursor() == start {
			t.Errorf("%s stays on %q", ways[0], start)
		}
		p.key(ways[1])
		if got := p.cursor(); got != start {
			t.Errorf("%v goes from %q to %q", ways, start, got)
		}
	}
	// Every tile can be reached with the arrows.
	p.key("home")
	seen, todo := map[string]bool{p.cursor(): true}, []string{p.cursor()}
	for len(todo) > 0 {
		from := todo[0]
		todo = todo[1:]
		for _, way := range []string{"left", "right", "up", "down"} {
			p.m.SetCursor(strings.Split(strings.TrimSuffix(from, "+"), "/")...)
			at := slices.IndexFunc(p.m.drawn.scene.tiles, func(o tile) bool { return o.pick && strings.HasSuffix(from, o.key) })
			p.m.place(p.m.drawn.scene, at, p.m.drawn.scene.middle(at))
			p.key(way)
			if to := p.cursor(); !seen[to] {
				seen[to] = true
				todo = append(todo, to)
			}
		}
	}
	for i, o := range p.m.drawn.scene.tiles {
		if name := strings.Join(p.m.drawn.scene.path(i), "/"); o.pick && o.rest == 0 && !seen[name] {
			t.Errorf("no arrow leads to %q", name)
		}
	}
	p.moved = nil
	p.key("home", "home")
	if len(p.moved) > 1 {
		t.Errorf("staying where it is told %d moves", len(p.moved))
	}
	p.key("end")
	if got := p.moved[len(p.moved)-1]; got.ID != p.m.ID() || strings.Join(got.Path, "/") != p.cursor() {
		t.Errorf("it told %+v, and the cursor is on %q", got, p.cursor())
	}
}

func TestZoom(t *testing.T) {
	t.Parallel()
	p := dark(80, 24, disk())
	p.draw()
	p.m.SetCursor("src/", "views/")
	p.key("+")
	if got := p.m.Zoomed(); !slices.Equal(got, []string{"src/"}) {
		t.Fatalf("+ zoomed into %q", got)
	}
	if !strings.Contains(p.draw(), "‹") {
		t.Errorf("nothing shows that it can go back:\n%s", plain(p.draw()))
	}
	if got := p.cursor(); !strings.HasPrefix(got, "src//views/") {
		t.Errorf("the cursor went to %q", got)
	}
	p.key("-")
	if got := p.m.Zoomed(); len(got) != 0 {
		t.Errorf("- zoomed to %q", got)
	}
	p.m.SetCursor("src/", "views/")
	p.key("enter")
	if got := p.m.Zoomed(); !slices.Equal(got, []string{"src/", "views/"}) {
		t.Errorf("enter zoomed into %q", got)
	}
	p.key("enter")
	if len(p.activated) != 1 || p.activated[0].Item.Text != "table.go" {
		t.Errorf("enter on a file activated %+v", p.activated)
	}
	p.key("backspace", "backspace")
	if got := p.cursor(); !strings.HasPrefix(got, "src//views/") {
		t.Errorf("going back up, the cursor went to %q", got)
	}
	want := []string{"src/", "", "src//views/", "src/", ""}
	var got []string
	for _, z := range p.zoomed {
		got = append(got, strings.Join(z.Path, "/"))
	}
	if !slices.Equal(got, want) {
		t.Errorf("it told %q, want %q", got, want)
	}

	// From code, it goes as far as it can, and tells nothing.
	p.zoomed = nil
	p.m.Zoom("src/", "views/", "table.go", "x")
	if in := p.m.Zoomed(); !slices.Equal(in, []string{"src/", "views/"}) || len(p.zoomed) > 0 {
		t.Errorf("Zoom went to %q, and told %v", in, p.zoomed)
	}
	p.m.SetCursor("cache/", "cd34.bin")
	p.draw()
	if len(p.m.Zoomed()) != 0 || p.cursor() != "cache//cd34.bin" {
		t.Errorf("SetCursor is at %q in %q", p.cursor(), p.m.Zoomed())
	}
}

// TestKeysPassOn checks that a key the map has no use for is left to the program.
func TestKeysPassOn(t *testing.T) {
	t.Parallel()
	p := dark(80, 24, disk())
	p.draw()
	esc := tea.KeyPressMsg{Code: tea.KeyEscape}
	if _, used := p.m.HandleKey(esc); used {
		t.Error("esc is used with nothing to go back up to")
	}
	p.m.Zoom("src/")
	if _, used := p.m.HandleKey(esc); !used || len(p.m.Zoomed()) != 0 {
		t.Error("esc didn't zoom out")
	}
	p.m.Blur()
	if _, used := p.m.HandleKey(tea.KeyPressMsg{Code: tea.KeyLeft}); used {
		t.Error("it used a key without focus")
	}
}

func TestRest(t *testing.T) {
	t.Parallel()
	root := many(900, 11)
	for _, tiling := range Tilings() {
		t.Run(tiling.String(), func(t *testing.T) {
			t.Parallel()
			p := dark(60, 16, root)
			p.m.Tiling(tiling)
			p.draw()
			seen := map[string]bool{}
			left := len(root.Children)
			for depth := 1; ; depth++ {
				s := p.m.drawn.scene
				rest := -1
				for i, o := range s.tiles {
					if i > 0 && o.rest == 0 {
						if seen[o.key] {
							t.Fatalf("%q is there twice", o.key)
						}
						seen[o.key] = true
						left--
					} else if o.rest > 0 {
						rest = i
					}
				}
				if rest < 0 {
					break
				}
				if s.tiles[rest].rest != left {
					t.Fatalf("the rest is %d items, and %d weren't seen", s.tiles[rest].rest, left)
				}
				p.m.SetCursor()
				p.m.rest = true
				if !strings.HasSuffix(p.cursor(), "+") {
					t.Fatalf("the cursor is on %q, not on the rest", p.cursor())
				}
				p.key("enter")
				if last := p.zoomed[len(p.zoomed)-1]; !last.Rest || len(last.Path) != 0 {
					t.Fatalf("it told %+v", last)
				}
				if len(p.m.skips) != depth || depth > 100 {
					t.Fatalf("%d levels of the rest are open, want %d", len(p.m.skips), depth)
				}
			}
			if left != 0 {
				t.Errorf("%d items were never shown", left)
			}
			for len(p.m.skips) > 0 {
				p.key("-")
				if !strings.HasSuffix(p.cursor(), "+") {
					t.Fatalf("back up, the cursor is on %q", p.cursor())
				}
			}
		})
	}
}

func TestReload(t *testing.T) {
	t.Parallel()
	p := dark(80, 24, disk())
	p.draw()
	p.m.Zoom("src/", "views/")
	p.m.SetCursor("src/", "views/", "tree.go")
	next := disk()
	next.Children[1].Children[0].Children[1].Value = 90_000
	p.m.Refresh(next)
	p.settle()
	if p.cursor() != "src//views//tree.go" {
		t.Errorf("the cursor went to %q", p.cursor())
	}
	if c, _ := p.m.Cursor(); c.Value != 90_000 || c.Share < 0.8 {
		t.Errorf("it's still at %+v", c)
	}
	// Without views/, it's in src/.
	next.Children[1].Children = next.Children[1].Children[1:]
	p.m.SetRoot(next)
	p.draw()
	if got := p.m.Zoomed(); !slices.Equal(got, []string{"src/"}) || !strings.HasPrefix(p.cursor(), "src//") {
		t.Errorf("it's in %q, on %q", got, p.cursor())
	}
	p.m.SetRoot(Item{})
	p.draw()
	if p.cursor() != "none" || !strings.Contains(p.draw(), "No data") {
		t.Errorf("without items, the cursor is on %q in\n%s", p.cursor(), plain(p.draw()))
	}
	p.key("left", "enter", "home", "+")
	p.mouse(3, 3, down, up, wheelUp, wheelDown)
}

// TestGlide checks the frames between two sets of values, and between two levels.
func TestGlide(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, tiling := range Tilings() {
			t.Run(look.String()+"/"+tiling.String(), func(t *testing.T) {
				t.Parallel()
				p := dark(80, 24, disk())
				p.m.Look(look).Tiling(tiling)
				moving := func(what string, act func() tea.Cmd) {
					t.Helper()
					before := p.settle()
					if act() == nil {
						t.Fatalf("%s draws no frames", what)
					}
					last := p.draw()
					frames := 0
					for range 60 {
						p.at = p.at.Add(time.Second / 60)
						if now := p.draw(); now != last {
							last = now
							frames++
						}
						if h := lipgloss.Height(last); h != 24 {
							t.Fatalf("%s: a frame is %d rows", what, h)
						}
					}
					if frames < 3 || last == before {
						t.Errorf("%s has %d frames", what, frames)
					}
					if last != p.settle() || p.m.drawn.from != nil {
						t.Errorf("%s didn't come to rest", what)
					}
				}
				moving("zooming in", func() tea.Cmd { return p.m.Zoom("src/") })
				moving("zooming out", func() tea.Cmd { return p.m.Zoom() })
				if tiling != Jigsaw {
					moving("new values", func() tea.Cmd {
						next := disk()
						next.Children[2].Value *= 4
						return p.m.Refresh(next)
					})
				}
			})
		}
	}
}

func TestReducedMotion(t *testing.T) { //nolint:paralleltest // it sets the program's motion.
	t.Cleanup(func() { anim.SetMotion(anim.Full) })
	anim.SetMotion(anim.Reduced)
	p := dark(80, 24, disk())
	p.draw()
	if p.m.Zoom("src/") != nil {
		t.Error("it moves")
	}
	if now := p.draw(); now != p.settle() {
		t.Error("the first frame isn't the last")
	}
}

func TestMouse(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Lines, Filled, Boxes, Cushion} {
		t.Run(look.String(), func(t *testing.T) {
			t.Parallel()
			p := dark(80, 24, disk())
			p.m.Look(look)
			x, y := p.find(t, "go.sum")
			p.mouse(x, y, moveTo, down, up)
			if p.cursor() != "go.sum" || len(p.moved) != 1 {
				t.Fatalf("a click went to %q, and told %d moves", p.cursor(), len(p.moved))
			}
			p.mouse(x, y, down, up)
			if len(p.activated) != 1 || p.activated[0].Item.Text != "go.sum" {
				t.Errorf("a double click activated %v", p.activated)
			}

			x, y = p.find(t, "views/")
			p.mouse(x, y, wheelUp)
			if got := p.m.Zoomed(); !slices.Equal(got, []string{"src/"}) {
				t.Fatalf("the wheel zoomed into %q", got)
			}
			p.mouse(x, y, wheelUp)
			if got := p.m.Zoomed(); len(got) != 1 {
				t.Errorf("one turn of the wheel zoomed into %q", got)
			}
			p.settle()
			p.mouse(x, y, wheelDown)
			if got := p.m.Zoomed(); len(got) != 0 {
				t.Errorf("the wheel zoomed out to %q", got)
			}
			p.settle()

			if look != Cushion { // it has no names of branches
				x, y = p.find(t, "src/")
				p.mouse(x, y, down, up)
				if got := p.m.Zoomed(); !slices.Equal(got, []string{"src/"}) {
					t.Errorf("a click on a name zoomed into %q", got)
				}
				p.settle()
			} else {
				p.m.Zoom("src/")
				p.settle()
			}
			x, y = p.find(t, "‹")
			p.mouse(x, y, down, up)
			if got := p.m.Zoomed(); len(got) != 0 {
				t.Errorf("a click on the title zoomed to %q", got)
			}
		})
	}
}

func TestTip(t *testing.T) {
	t.Parallel()
	p := dark(40, 14, disk())
	p.draw()
	p.m.SetCursor("src/", "store.go")
	if got := plain(p.draw()); !strings.Contains(got, "src/") || !strings.Contains(got, "store.go") || !strings.Contains(got, "12k · ") {
		t.Errorf("a label that's cut has no box:\n%s", got)
	}
	p.m.SetCursor("cache/", "ab12.bin")
	if got := plain(p.draw()); strings.Contains(got, " · ") {
		t.Errorf("a whole label has a box:\n%s", got)
	}
	p.m.Tip(func(o Tile) bloom.Child { return bloom.Text("about " + o.Item.Text) })
	if got := plain(p.draw()); !strings.Contains(got, "about ab12.bin") {
		t.Errorf("the program's box isn't there:\n%s", got)
	}
	x, y := p.find(t, "go.sum")
	p.mouse(x, y, moveTo)
	if got := plain(p.draw()); !strings.Contains(got, "about go.sum") {
		t.Errorf("the tile under the pointer has no box:\n%s", got)
	}
	p.key("left")
	if got := plain(p.draw()); strings.Contains(got, "about go.sum") {
		t.Errorf("a key didn't take the box along:\n%s", got)
	}
	p.m.Tip(func(Tile) bloom.Child { return nil })
	if got := plain(p.draw()); strings.Contains(got, "about") {
		t.Errorf("there's still a box:\n%s", got)
	}
}

func TestLabel(t *testing.T) {
	t.Parallel()
	red := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000"))
	for _, look := range Looks() {
		p := dark(60, 14, disk())
		p.m.Look(look).Label(func(o Tile, w, h int) string {
			if o.Item.Text != "go.sum" {
				return ""
			}
			return red.Render("one") + "\n" + strconv.FormatBool(w > 3 && h > 0) + strings.Repeat("x", 200)
		})
		got := p.draw()
		if s := plain(got); !strings.Contains(s, "one") || !strings.Contains(s, "true") || !strings.Contains(s, "ab12.bin") {
			t.Errorf("%s:\n%s", look, s)
		}
		if !strings.Contains(got, "255;0;0") {
			t.Errorf("%s: the label lost its color", look)
		}
		for l := range strings.SplitSeq(got, "\n") {
			if ansi.StringWidth(l) > 60 {
				t.Errorf("%s: a row is too wide", look)
			}
		}
	}
}

// TestUnsafe checks that a name can't reach the terminal, or break the layout.
func TestUnsafe(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		p := dark(50, 10, branch("a\x1b[2J", leaf("b\x1b]0;x\x07\nc", 3), leaf("日本語のとても長い名前のファイル", 2), leaf("e\tf", 1)))
		p.m.Look(look)
		got := p.draw()
		if strings.Contains(got, "\x1b[2J") || strings.Contains(got, "\x1b]0") {
			t.Errorf("%s: a name has commands in it", look)
		}
		for l := range strings.SplitSeq(got, "\n") {
			if w := ansi.StringWidth(l); w > 50 {
				t.Errorf("%s: a row is %d wide", look, w)
			}
		}
	}
}

func TestSizes(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, tiling := range Tilings() {
			p := dark(1, 1, deepTree(6, 3, 8))
			p.m.Look(look).Tiling(tiling).Levels(3).Gap(1, 1).Gauge(true)
			for p.w = 1; p.w < 30; p.w += 2 {
				for p.h = 1; p.h < 12; p.h++ {
					got := p.draw()
					if h := lipgloss.Height(got); h > p.h {
						t.Fatalf("%s %s: %d rows in %dx%d", look, tiling, h, p.w, p.h)
					}
				}
			}
		}
	}
}

func TestColoring(t *testing.T) {
	t.Parallel()
	tm := terminals()["truecolor"]
	root := branch("x",
		Item{Text: "low", Value: 5, Ratio: 0}, Item{Text: "high", Value: 4, Ratio: 1}, Item{Text: "bad", Value: 3, Tone: style.Danger},
		Item{Text: "in", Tone: style.Success, Children: []Item{{Text: "warm", Value: 2}}},
	)
	p := newPage(tm, 60, 12, root)
	p.m.Look(Filled).Color(ByRatio).Ramp(func(sc style.Scope) chart.Ramp { return chart.Diverging(sc, style.Danger, style.Success) })
	p.m.Blur()
	p.draw()
	fill := func(name string) color.Color {
		s := p.m.drawn.scene
		i := slices.IndexFunc(s.tiles, func(o tile) bool { return o.key == name })
		return p.m.drawn.inks[i].fill
	}
	ramp := chart.Diverging(tm.theme.Scope, style.Danger, style.Success)
	danger, success := PaintFor(tm.theme.Scope, style.Danger), PaintFor(tm.theme.Scope, style.Success)
	for name, want := range map[string]color.Color{
		"low": ramp(0), "high": ramp(1), "bad": danger.Solid.GetBackground(), "warm": success.Solid.GetBackground(),
	} {
		if got := fill(name); got != want {
			t.Errorf("%s is %v, want %v", name, got, want)
		}
	}
}

// TestOwnFocus checks a map that keeps its own focus.
func TestOwnFocus(t *testing.T) {
	t.Parallel()
	m := New(disk())
	ui := bloom.New(bloom.WithTheme(terminals()["truecolor"].theme))
	draw := func() tea.View {
		ui.Update(tea.WindowSizeMsg{Width: 60, Height: 14})
		return ui.View(m)
	}
	draw()
	if m.Focused() {
		t.Error("it starts focused")
	}
	draw().OnMouse(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseLeft})
	cmd := draw().OnMouse(tea.MouseReleaseMsg{X: 5, Y: 5, Button: tea.MouseLeft})
	if !m.Focused() {
		t.Error("a click didn't focus it")
	}
	if cmd != nil {
		_ = cmd()
	}
	m.Focus()
	draw()
	was, _ := m.Cursor()
	ui.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if now, _ := m.Cursor(); slices.Equal(was.Path, now.Path) {
		t.Error("right didn't move it")
	}
	m.Blur()
	draw()
	was, _ = m.Cursor()
	ui.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if now, _ := m.Cursor(); !slices.Equal(was.Path, now.Path) {
		t.Error("it moved without focus")
	}
}

// TestMessages checks what the map sends without the functions for it.
func TestMessages(t *testing.T) {
	t.Parallel()
	p := dark(80, 24, disk())
	p.m.OnMove(nil).OnZoom(nil).OnActivate(nil)
	p.draw()
	var got []string
	var run func(cmd tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				run(c)
			}
		case MoveMsg:
			got = append(got, "move "+strings.Join(msg.Path, "/"))
		case ZoomMsg:
			got = append(got, "zoom "+strings.Join(msg.Path, "/"))
		case ActivateMsg:
			got = append(got, "activate "+strings.Join(msg.Path, "/"))
		}
	}
	run(p.m.open(p.m.cursor(p.m.drawn.scene)))
	p.m.SetCursor("src/", "main.go")
	run(p.m.up())
	run(p.m.open(p.m.drawn.scene.find([]string{"src/", "views/"}, false)))
	want := []string{"activate cache//ab12.bin", "zoom src//views/", "move src//views//table.go"}
	if !slices.Equal(got, want) {
		t.Errorf("it sent %q, want %q", got, want)
	}
}

// TestPure checks that drawing doesn't change where the cursor is.
func TestPure(t *testing.T) {
	t.Parallel()
	p := dark(80, 24, disk())
	p.m.SetCursor("src/", "store.go")
	p.m.Zoom("src/")
	for _, w := range []int{80, 10, 3, 80} {
		p.w = w
		p.settle()
	}
	if got := p.cursor(); got != "src//store.go" {
		t.Errorf("after getting narrow and wide again, the cursor is on %q", got)
	}
}

// TestDoubleClickName checks that the second click on a name, which lands on what the
// first zoomed to, doesn't open that.
func TestDoubleClickName(t *testing.T) {
	t.Parallel()
	p := dark(80, 24, disk())
	x, y := p.find(t, "src/")
	p.mouse(x, y, down, up)
	p.mouse(x, y, down, up)
	if got := p.m.Zoomed(); !slices.Equal(got, []string{"src/"}) || len(p.activated) > 0 {
		t.Errorf("it zoomed into %q and opened %v", got, p.activated)
	}
}

// TestReorder checks that items in another order of size aren't laid out in the old one.
func TestReorder(t *testing.T) {
	t.Parallel()
	var up, down Item
	for i := range 10 {
		up.Children = append(up.Children, leaf(strconv.Itoa(i), float64(1+i*i)))
		down.Children = append(down.Children, leaf(strconv.Itoa(i), float64(1+(9-i)*(9-i))))
	}
	p, fresh := dark(80, 24, up), dark(80, 24, down)
	p.draw()
	p.m.SetRoot(down)
	if got, want := plain(p.draw()), plain(fresh.draw()); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestRestChanges checks that the zoom into the rest and the cursor stay right when the items
// change.
func TestRestChanges(t *testing.T) {
	t.Parallel()
	root := many(300, 1)
	rest := func() *page {
		p := dark(80, 24, root)
		p.draw()
		s := p.m.drawn.scene
		p.m.open(s.find(nil, true))
		p.settle()
		if len(p.m.skips) != 1 {
			t.Fatal("the rest didn't open")
		}
		return p
	}

	p := rest()
	few := root
	few.Children = root.Children[:p.m.skips[0]]
	p.m.SetRoot(few)
	p.draw()
	if _, ok := p.m.Cursor(); !ok || p.m.zoomed() {
		t.Errorf("with no items left in the rest, it still shows that:\n%s", plain(p.draw()))
	}

	p = rest()
	for _, it := range []int{0, 1} { // the smallest and the largest
		all := slices.Clone(root.Children)
		slices.SortFunc(all, func(x, y Item) int { return cmp.Compare(x.Value, y.Value) })
		key := all[it*(len(all)-1)].Text
		p.m.SetCursor(key)
		p.draw()
		if zoomed := p.m.zoomed(); zoomed != (it == 0) {
			t.Errorf("with the cursor on %s, in the rest is %v", key, zoomed)
		}
		if it == 1 && p.cursor() != key {
			t.Errorf("the cursor is on %q, want %q", p.cursor(), key)
		}
	}

	// What's under the cursor goes away.
	p.key("down")
	if tile, _ := p.m.Cursor(); tile.Rest > 0 {
		t.Fatal("the cursor is on the rest already")
	}
	gone := p.cursor()
	left := root
	left.Children = slices.DeleteFunc(slices.Clone(root.Children), func(it Item) bool { return it.Text == gone })
	p.m.Refresh(left)
	p.settle()
	if tile, ok := p.m.Cursor(); !ok || tile.Rest > 0 {
		t.Errorf("after %s went away, the cursor is on %q", gone, p.cursor())
	}

	// What's under the cursor in the rest gets too large for that.
	p = rest()
	grown := root
	grown.Children = slices.Clone(root.Children)
	for i := range grown.Children {
		if grown.Children[i].Text == p.cursor() {
			grown.Children[i].Value *= 1000
		}
	}
	p.m.Refresh(grown)
	p.settle()
	if tile, ok := p.m.Cursor(); !ok || tile.Rest > 0 {
		t.Errorf("after it grew out of the rest, the cursor is on %q", p.cursor())
	}
}

// TestRefreshSame checks that nothing is animated if nothing moves.
func TestRefreshSame(t *testing.T) {
	t.Parallel()
	p := dark(80, 24, disk())
	p.draw()
	if cmd := p.m.Refresh(disk()); cmd != nil {
		t.Error("the same items glide")
	}
	other := disk()
	other.Children[2].Value *= 3
	if cmd := p.m.Refresh(other); cmd == nil {
		t.Error("other sizes don't glide")
	}
}
