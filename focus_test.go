// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"maps"
	"slices"
	"testing"

	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func focusTree(dialog bool) Child {
	base := Column(
		Text("a").ID("a").Focusable(),
		Text("b").ID("b").Focusable(),
		Text("not focusable").ID("c"),
	)
	if !dialog {
		return base
	}
	return Overlay(base, Layer(Row(Text("ok").ID("ok").Focusable(), Text("cancel").ID("cancel").Focusable()).Gap(1)).ID("dialog").Modal())
}

func TestFocus(t *testing.T) {
	t.Parallel()

	var f Focus
	r := New(WithFocus(&f))
	r.Render(20, 5, focusTree(false))
	for _, want := range []ID{"a", "b", "a"} {
		f.Next(r.Frame())
		if !f.Is(want) {
			t.Fatalf("Next focused %v, want %v", f.Current(), want)
		}
	}
	f.Prev(r.Frame())
	if !f.Is("b") {
		t.Fatalf("Prev focused %v", f.Current())
	}

	r.Render(20, 5, focusTree(true))
	f.Push("dialog")
	if !f.Current().IsZero() || f.Scope() != "dialog" {
		t.Fatal("Push did not clear the focus")
	}
	for _, want := range []ID{"ok", "cancel", "ok"} {
		f.Next(r.Frame())
		if !f.Is(want) {
			t.Fatalf("Next inside the dialog focused %v, want %v", f.Current(), want)
		}
	}
	if !f.Within(r.Frame(), "dialog") {
		t.Fatal("focus is not within the dialog")
	}

	r.Render(20, 5, focusTree(true))
	r.ClickAt(0, 0)
	if !f.Is("ok") {
		t.Fatalf("a click outside the dialog focused %v", f.Current())
	}

	f.Pop()
	if !f.Is("b") || f.Within(r.Frame(), "dialog") {
		t.Fatalf("Pop focused %v, want b", f.Current())
	}

	r.Render(20, 5, focusTree(false))
	r.ClickAt(0, 0)
	if !f.Is("a") {
		t.Fatalf("clicking a focused %v", f.Current())
	}
}

// TestFocusAll checks that focus moves between every focusable node with an
// ID, passing over one without, and that Current is "" with none focused.
func TestFocusAll(t *testing.T) {
	t.Parallel()

	tree := Row(
		Text("name").ID("name").Focusable(),
		Text("x").Focusable(),
		Text("ok").ID("ok").Focusable(),
		Text("email").ID("email").Focusable(),
	)
	r := New()
	r.Render(30, 1, tree)

	var f Focus
	if id := f.Current(); !id.IsZero() || f.Is("") {
		t.Fatalf("a zero Focus has %q focused", id)
	}
	for _, want := range []ID{"name", "ok", "email", "name"} {
		f.Next(r.Frame())
		if !f.Is(want) {
			t.Fatalf("Next focused %q, want %q", f.Current(), want)
		}
	}
	f.Set("")
	if !f.Current().IsZero() {
		t.Fatalf("Set(\"\") left %q focused", f.Current())
	}
}

// TestFocusVisible checks that a click hides the focus it moves until a key
// is pressed. It also checks that the focus shows when a key moves it, or
// when code sets it after a key press.
func TestFocusVisible(t *testing.T) {
	t.Parallel()

	var f Focus
	r := New(WithFocus(&f))
	tree := Row(Text("a").ID("a").Focusable(), Text("b").ID("b").Focusable()).Gap(1)
	r.Render(10, 1, tree)
	if !f.Visible() {
		t.Fatal("the zero focus isn't visible")
	}

	r.ClickAt(2, 0)
	if !f.Is("b") || f.Visible() {
		t.Fatalf("a click focused %q, visible %v", f.Current(), f.Visible())
	}
	f.Set("a") // set in code, after a click
	if f.Visible() {
		t.Fatal("focus set in code after a click shows")
	}
	r.Key(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if !f.Visible() {
		t.Fatal("a key press doesn't show the focus")
	}

	r.ClickAt(0, 0)
	r.Key(tea.KeyPressMsg{Code: tea.KeyTab})
	if !f.Is("b") || !f.Visible() {
		t.Fatalf("tab focused %q, visible %v", f.Current(), f.Visible())
	}

	// A click on nothing that takes focus leaves the focus showing.
	r.ClickAt(9, 0)
	if !f.Visible() {
		t.Fatal("a click on nothing hid the focus")
	}

	// Focus.HandleKey also makes the focus show.
	r.ClickAt(0, 0)
	f.HandleKey(tea.KeyPressMsg{Code: tea.KeyTab}, r.Frame())
	if !f.Is("b") || !f.Visible() {
		t.Fatalf("Focus.HandleKey's tab focused %q, visible %v", f.Current(), f.Visible())
	}
}

// TestFocusVisibleClickHandlers checks that a focus moved by a click's
// handlers is hidden, like one moved by the click itself. That holds whether
// the handlers run at once or are held back for a double click. Handlers
// that don't move the focus leave it showing.
func TestFocusVisibleClickHandlers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		held    bool // the click is held back, because it may be the first of a double click
		handler func(f *Focus, r *Root) on.Handler
		want    ID
		visible bool
	}{
		{name: "a click", want: "b", handler: func(f *Focus, _ *Root) on.Handler {
			return on.Click(func() tea.Cmd { f.Set("b"); return nil })
		}},
		{name: "a click held back", held: true, want: "b", handler: func(f *Focus, _ *Root) on.Handler {
			return on.Click(func() tea.Cmd { f.Set("b"); return nil })
		}},
		{name: "a press", want: "b", handler: func(f *Focus, _ *Root) on.Handler {
			return on.Drag(func(on.Event) tea.Cmd { f.Set("b"); return nil })
		}},
		{name: "a click leaving the focus alone", want: "a", visible: true, handler: func(*Focus, *Root) on.Handler {
			return on.Click(func() tea.Cmd { return nil })
		}},
		{name: "a click stepping as tab does", want: "b", visible: true, handler: func(f *Focus, r *Root) on.Handler {
			return on.Click(func() tea.Cmd { f.Next(r.Frame()); return nil })
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var f Focus
			r := New(WithFocus(&f))
			r.after = immediate
			target := Text("go").On(tt.handler(&f, r))
			if tt.held {
				target = target.Selectable()
			}
			r.Render(10, 3, Column(
				Text("a").ID("a").Focusable(),
				Text("b").ID("b").Focusable(),
				target,
			))
			f.Set("a")

			cmd := r.ClickAt(0, 2)
			if tt.held && !f.Is("a") {
				t.Fatal("the click wasn't held back")
			}
			for _, msg := range drain(cmd) {
				r.Update(msg)
			}
			if !f.Is(tt.want) || f.Visible() != tt.visible {
				t.Fatalf("focused %q, visible %v; want %q, visible %v", f.Current(), f.Visible(), tt.want, tt.visible)
			}
		})
	}
}

// TestFocusSession checks that a session holds until the focus moves,
// whichever way it moves. Focusing the focused node again, or clearing the
// focus when there is none, doesn't move it.
func TestFocusSession(t *testing.T) {
	t.Parallel()

	var f Focus
	if f.Holds(FocusSession{}) {
		t.Fatal("the zero session holds")
	}
	none := f.Session()
	if !f.Holds(none) || !none.ID().IsZero() {
		t.Fatalf("a session of no focus doesn't hold, or has %q", none.ID())
	}
	f.Clear()
	if !f.Holds(none) {
		t.Fatal("clearing no focus moved it")
	}

	r := New(WithFocus(&f))
	r.Render(20, 5, focusTree(false))
	f.Set("a")
	if f.Holds(none) {
		t.Fatal("a session of no focus holds once a node is focused")
	}
	s := f.Session()
	f.Set("a")
	if !f.Holds(s) || s.ID() != "a" {
		t.Fatalf("focusing a again ended its session, or it has %q", s.ID())
	}

	moves := []struct {
		name string
		move func()
	}{
		{"Set", func() { f.Set("b") }},
		{"Clear", f.Clear},
		{"Next", func() { f.Next(r.Frame()) }},
		{"Prev", func() { f.Prev(r.Frame()) }},
		{"Push", func() { f.Push("dialog") }},
		{"a click on b", func() { r.ClickAt(0, 1) }},
	}
	for _, mv := range moves {
		f.Set("a")
		before := f.Session()
		mv.move()
		if f.Holds(before) {
			t.Fatalf("%s left a's session holding, with %q focused", mv.name, f.Current())
		}
		for f.Scope() != "" {
			f.Pop()
		}
	}

	// Moving away and back counts as a move, even though the focus ends up
	// where it was.
	f.Set("a")
	s = f.Session()
	f.Push("dialog")
	f.Pop()
	if !f.Is("a") || f.Holds(s) {
		t.Fatalf("a's session held through Push and Pop, with %q focused", f.Current())
	}
}

// TestFocusSetScopes checks that a click on a file in another folder
// can replace the scopes, and that Pop then goes out through that
// file's folders.
func TestFocusSetScopes(t *testing.T) {
	t.Parallel()

	var f Focus
	r := New(WithFocus(&f))
	jump := func() tea.Cmd {
		f.SetScopes(FocusScope{ID: "in b", Return: "b"}, FocusScope{ID: "in c", Return: "c"})
		f.Set("c1")
		return nil
	}
	r.Render(20, 6, Column(
		Text("a").ID("a").Focusable(),
		Auto(Text("a1").ID("a1").Focusable()).ID("in a").Scope(),
		Text("b").ID("b").Focusable(),
		Auto(Column(
			Text("c").ID("c").Focusable(),
			Auto(Column(
				Text("c1").ID("c1").Focusable().On(on.Click(jump)),
				Text("c2").ID("c2").Focusable(),
			)).ID("in c").Scope(),
		)).ID("in b").Scope(),
	))

	f.Set("a")
	f.Push("in a")
	f.Set("a1")
	r.ClickAt(0, 5)
	if !f.Is("a1") {
		t.Fatalf("a click outside the scope focused %q", f.Current())
	}
	r.ClickAt(0, 4)
	if !f.Is("c1") || f.Scope() != "in c" {
		t.Fatalf("the click focused %q in %q, want c1 in in c", f.Current(), f.Scope())
	}

	// Jumping to the node that is already focused isn't a move.
	s := f.Session()
	r.ClickAt(0, 4)
	if !f.Holds(s) {
		t.Fatal("jumping to the focused node ended its session")
	}

	for _, want := range []ID{"c2", "c1"} {
		f.Next(r.Frame())
		if !f.Is(want) {
			t.Fatalf("Next focused %q, want %q", f.Current(), want)
		}
	}
	for _, want := range []FocusScope{{ID: "in b", Return: "c"}, {Return: "b"}} {
		f.Pop()
		if f.Scope() != want.ID || !f.Is(want.Return) {
			t.Fatalf("Pop focused %q in %q, want %q in %q", f.Current(), f.Scope(), want.Return, want.ID)
		}
	}
}

// TestFocusScopes checks that the scopes passed in and returned are copies.
// It also checks that SetScopes doesn't change the focus, and that Clear
// doesn't change the scopes.
func TestFocusScopes(t *testing.T) {
	t.Parallel()

	var f Focus
	f.Set("open")
	f.Push("dialog")
	f.Set("tree")
	outer := f.Scopes()
	if want := []FocusScope{{ID: "dialog", Return: "open"}}; !slices.Equal(outer, want) {
		t.Fatalf("Scopes = %v, want %v", outer, want)
	}

	set := append(slices.Clone(outer), FocusScope{ID: "folder", Return: "tree"})
	want := slices.Clone(set)
	f.SetScopes(set...)
	set[1].ID = "changed"
	f.Scopes()[0].ID = "changed"
	if got := f.Scopes(); !slices.Equal(got, want) {
		t.Fatalf("Scopes = %v, want %v", got, want)
	}

	f.Clear()
	if !f.Current().IsZero() || f.Scope() != "folder" {
		t.Fatalf("Clear left %q focused in %q, want none in folder", f.Current(), f.Scope())
	}

	f.Set("tree")
	f.SetScopes()
	if f.Scope() != "" || len(f.Scopes()) != 0 || !f.Is("tree") {
		t.Fatalf("SetScopes with none left %v, with %q focused", f.Scopes(), f.Current())
	}
}

// scrolledForm returns a form with fields a to f, one per row, in a scroll
// with ID "form" that shows two rows from row y. The scroll is inside the
// scope "panel". The field "top" comes before the scope, and "end" after it.
func scrolledForm(y int) Child {
	var rows []Child
	for _, id := range []ID{"a", "b", "c", "d", "e", "f"} {
		rows = append(rows, Text(string(id)).ID(id).Focusable())
	}
	return Column(
		Text("top").ID("top").Focusable(),
		Fixed(2, Scroll(Column(rows...), y).ID("form")).ID("panel").Scope(),
		Text("end").ID("end").Focusable(),
	)
}

// TestFocusScrolledOut checks that the focus moves to fields that a scroll
// moved out of sight, in their usual place in the tab order. It also checks
// that scopes and Within include those fields.
func TestFocusScrolledOut(t *testing.T) {
	t.Parallel()

	var f Focus
	r := New(WithFocus(&f))
	r.Render(10, 5, scrolledForm(2)) // c and d in sight
	var order []ID
	for range 9 {
		f.Next(r.Frame())
		order = append(order, f.Current())
	}
	want := []ID{"top", "a", "b", "c", "d", "e", "f", "end", "top"}
	if !slices.Equal(order, want) {
		t.Fatalf("tab order is %v, want %v", order, want)
	}
	f.Prev(r.Frame())
	if !f.Is("end") {
		t.Fatalf("Prev from top focused %q, want end", f.Current())
	}

	f.Set("f")
	if !f.Within(r.Frame(), "panel") {
		t.Fatal("f, out of sight in the panel, isn't within it")
	}
	f.Push("panel")
	order = order[:0]
	for range 7 {
		f.Next(r.Frame())
		order = append(order, f.Current())
	}
	if inside := []ID{"a", "b", "c", "d", "e", "f", "a"}; !slices.Equal(order, inside) {
		t.Fatalf("tab order inside the panel is %v, want %v", order, inside)
	}
}

// TestFrameReveal checks the offsets that Reveal returns to bring a node
// into a scroll's view, starting from where the scroll was drawn.
func TestFrameReveal(t *testing.T) {
	t.Parallel()

	r := New()
	r.Render(10, 5, scrolledForm(2)) // c and d in sight
	tests := []struct {
		id   ID
		want int
		ok   bool
	}{
		{"c", 2, true}, // in sight already
		{"d", 2, true},
		{"e", 3, true}, // below, scrolled as little as possible
		{"f", 4, true},
		{"b", 1, true}, // above
		{"a", 0, true},
		{"top", 0, false}, // outside the scroll
		{"nope", 0, false},
	}
	for _, tt := range tests {
		at, ok := r.Frame().Reveal("form", tt.id)
		if ok != tt.ok || at.Y != tt.want || at.X != 0 {
			t.Errorf("Reveal(form, %s) = %v, %v; want y %d, %v", tt.id, at, ok, tt.want, tt.ok)
		}
	}
	if _, ok := r.Frame().Reveal("panel", "c"); ok {
		t.Error("Reveal found a scroll in a slot")
	}

	// After scrolling to the offset from Reveal, the node is in sight.
	at, _ := r.Frame().Reveal("form", "f")
	r.Render(10, 5, scrolledForm(at.Y))
	if rect, ok := r.Frame().Rect("f"); !ok || !rect.In(image.Rect(0, 1, 10, 3)) {
		t.Fatalf("f is at %v, %v once revealed", rect, ok)
	}

	// A node taller than the view is shown from its top. With X, a node
	// wider than the view is shown from its left edge.
	tall := Scroll(Column(Text("x\nx\nx\nx").ID("tall"), Text("y").ID("y")), 1).X(0).ID("s")
	r.Render(2, 2, tall)
	at, ok := r.Frame().Reveal("s", "tall")
	if !ok || at != image.Pt(0, 0) {
		t.Fatalf("Reveal(s, tall) = %v, %v; want (0,0)", at, ok)
	}
	r.Render(2, 2, Scroll(Text("abcdef").ID("wide"), 0).X(1).ID("s"))
	if at, ok = r.Frame().Reveal("s", "wide"); !ok || at != image.Pt(0, 0) {
		t.Fatalf("Reveal(s, wide) = %v, %v; want (0,0)", at, ok)
	}

	// The outer scroll shows only the first two rows of the four-row inner
	// one. The inner scroll's fourth row is therefore two rows past the part
	// in sight.
	inner := Fixed(4, Scroll(Column(
		Text("1").ID("1").Focusable(), Text("2").ID("2").Focusable(),
		Text("3").ID("3").Focusable(), Text("4").ID("4").Focusable(),
		Text("5").ID("5").Focusable(),
	), 0).ID("inner"))
	r.Render(10, 2, Fixed(2, Scroll(Column(inner, Text("after")), 0).ID("outer")))
	if at, ok = r.Frame().Reveal("inner", "4"); !ok || at.Y != 2 {
		t.Fatalf("Reveal(inner, 4) = %v, %v; want y 2", at, ok)
	}
	if at, ok = r.Frame().Reveal("outer", "inner"); !ok || at.Y != 0 {
		t.Fatalf("Reveal(outer, inner) = %v, %v; want y 0", at, ok)
	}

	// When the inner scroll is wholly out of the outer one's sight, its own
	// view already includes its second row, so it doesn't need to scroll.
	r.Render(10, 1, Fixed(1, Scroll(Column(Text("top"), inner), 0).ID("outer")))
	if at, ok = r.Frame().Reveal("inner", "2"); !ok || at.Y != 0 {
		t.Fatalf("Reveal(inner, 2) out of sight = %v, %v; want y 0", at, ok)
	}
	r.Render(10, 1, Fixed(1, Scroll(Transition(1, Column(Text("top"), inner), fx.Fade{}), 0).ID("outer")))
	if at, ok = r.Frame().Reveal("inner", "2"); !ok || at.Y != 0 {
		t.Fatalf("Reveal(inner, 2) out of sight through an effect = %v, %v; want y 0", at, ok)
	}
}

// TestFocusScrolledOutNodes checks which nodes out of a scroll's sight the
// focus can reach. It reaches a scope that is wholly out of sight and fields
// drawn through an effect, but not a field cut off by something other than
// the scroll.
func TestFocusScrolledOutNodes(t *testing.T) {
	t.Parallel()

	tab := func(f *Focus, r *Root, n int) []ID {
		var out []ID
		for range n {
			f.Next(r.Frame())
			out = append(out, f.Current())
		}
		return out
	}

	t.Run("scope", func(t *testing.T) {
		t.Parallel()
		// The scope "lower" is wholly below the scroll's view.
		var f Focus
		r := New(WithFocus(&f))
		r.Render(10, 2, Fixed(2, Scroll(Column(
			Text("a").ID("a").Focusable(),
			Text("b").ID("b").Focusable(),
			Fixed(2, Column(Text("c").ID("c").Focusable(), Text("d").ID("d").Focusable())).ID("lower").Scope(),
		), 0)))
		f.Set("d")
		if !f.Within(r.Frame(), "lower") {
			t.Fatal("d isn't within its scope, out of sight")
		}
		f.Push("lower")
		if got, want := tab(&f, r, 3), []ID{"c", "d", "c"}; !slices.Equal(got, want) {
			t.Fatalf("tab order in the scope out of sight is %v, want %v", got, want)
		}
	})

	t.Run("effect", func(t *testing.T) {
		t.Parallel()
		// Fields below the view still count when they are drawn through
		// an effect.
		var f Focus
		r := New(WithFocus(&f))
		r.Render(10, 2, Fixed(2, Scroll(Transition(1, Column(
			Text("a").ID("a").Focusable(),
			Text("b").ID("b").Focusable(),
			Text("c").ID("c").Focusable(),
		), fx.Fade{}), 0)))
		if got, want := tab(&f, r, 4), []ID{"a", "b", "c", "a"}; !slices.Equal(got, want) {
			t.Fatalf("tab order through an effect is %v, want %v", got, want)
		}

		// Like a node out of sight without an effect, c takes no keys of
		// its own.
		var used bool
		x := key.New("test.x", "x", "x")
		r.Render(10, 2, Fixed(2, Scroll(Transition(1, Column(
			Text("a").ID("a").Focusable(),
			Text("b").ID("b").Focusable(),
			Text("c").ID("c").Focusable().Keys(key.Do(x, func() tea.Cmd { used = true; return nil })),
		), fx.Fade{}), 0)))
		f.Set("c")
		r.Key(keyPress("x"))
		if used {
			t.Fatal("c, drawn out of sight through an effect, took a key")
		}
	})

	t.Run("sliding in", func(t *testing.T) {
		t.Parallel()
		// A layer with a scroll comes in from the edge of the screen. What has
		// the focus in it takes keys from the first frame, while it's still past
		// the edge. What the scroll has out of sight doesn't.
		for _, id := range []ID{"a", "b"} {
			want := id == "a"
			var f Focus
			r := New(WithFocus(&f))
			var used bool
			x := key.Do(key.New("test.x", "x", "x"), func() tea.Cmd { used = true; return nil })
			panel := Fixed(1, Scroll(Column(
				Text("a").ID("a").Focusable().Keys(x),
				Text("b").ID("b").Focusable().Keys(x),
			), 0))
			r.Render(10, 1, Transition(0, Column(panel), fx.Slide{From: fx.Right}))
			if _, ok := r.Frame().Visible("a"); ok {
				t.Fatal("a is in sight before its layer is")
			}
			f.Set(id)
			r.Key(keyPress("x"))
			if used != want {
				t.Errorf("%s took a key: %v, want %v", id, used, want)
			}
		}
	})

	t.Run("cut", func(t *testing.T) {
		t.Parallel()
		// A one-row list at the top of the scroll's view holds a two-row
		// item. The list always cuts off the item's second row, however far
		// the scroll moves. c, below the view, can be scrolled to.
		var f Focus
		r := New(WithFocus(&f))
		item := func(int) Child {
			return Column(Text("b").ID("b").Focusable(), Text("cut").ID("cut").Focusable())
		}
		r.Render(10, 1, Fixed(1, Scroll(Column(
			Fixed(1, List(1, item)),
			Text("c").ID("c").Focusable(),
		), 0)))
		if got, want := tab(&f, r, 3), []ID{"b", "c", "b"}; !slices.Equal(got, want) {
			t.Fatalf("tab order past a list's edge is %v, want %v", got, want)
		}

		// The row is still cut off when it is drawn through an effect.
		faded := func(i int) Child { return Transition(1, item(i), fx.Fade{}) }
		r.Render(10, 1, Fixed(1, Scroll(Column(
			Fixed(1, List(1, faded)),
			Text("c").ID("c").Focusable(),
		), 0)))
		f.Clear()
		if got, want := tab(&f, r, 3), []ID{"b", "c", "b"}; !slices.Equal(got, want) {
			t.Fatalf("tab order past a list's edge, through an effect, is %v, want %v", got, want)
		}
	})
}

// TestFocusScrolledOutKeys checks where keys go while the focused node is
// out of a scroll's sight: to the nodes around it.
func TestFocusScrolledOutKeys(t *testing.T) {
	t.Parallel()

	var f Focus
	r := New(WithFocus(&f))
	pressed := false
	x := key.New("test.x", "x", "x")
	tree := Fixed(1, Scroll(Column(
		Text("a").ID("a").Focusable(),
		Text("b").ID("b").Focusable(),
	), 0)).ID("pane").Focusable().Keys(key.Do(x, func() tea.Cmd { pressed = true; return nil }))
	r.Render(10, 1, tree)
	f.Set("b")
	if _, used := r.Key(keyPress("x")); !used || !pressed {
		t.Fatalf("x pressed with b out of sight: used %v, pane's binding ran %v", used, pressed)
	}
}

// TestFocusScrolledOutHover checks that a node is told the pointer left when
// a scroll moves the node out of sight from under it, as when a node leaves
// the frame.
func TestFocusScrolledOutHover(t *testing.T) {
	t.Parallel()

	var hovered []bool
	tree := func(y int) Child {
		return Fixed(1, Scroll(Column(
			Text("f").ID("f").Focusable().On(on.Hover(func(over bool) tea.Cmd {
				hovered = append(hovered, over)
				return nil
			})),
			Text("g"),
		), y))
	}
	r := New()
	r.Render(10, 1, tree(0))
	r.Update(tea.MouseMotionMsg{X: 0, Y: 0})
	r.Render(10, 1, tree(1))
	r.Update(nil)
	if !slices.Equal(hovered, []bool{true, false}) {
		t.Fatalf("f was told %v, want [true false]", hovered)
	}
}

// TestFocusScrolledOutSelectAll checks that SelectAll ignores a node that a
// scroll moved out of sight, which draws none of its text. It must not
// select the text of the node around it instead.
func TestFocusScrolledOutSelectAll(t *testing.T) {
	t.Parallel()

	r := New()
	r.Render(10, 1, Fixed(1, Scroll(Column(
		Text("a"),
		Text("b").ID("b").Focusable().Selectable(),
	).Selectable(), 0)))
	if r.SelectAll("b") {
		text, _ := r.Selection()
		t.Fatalf("SelectAll took b, out of sight, selecting %q", text)
	}
}

// TestNewID checks that NewID never returns the same ID twice, even for the
// same name, and that Sub makes IDs for parts of a node.
func TestNewID(t *testing.T) {
	t.Parallel()

	a, b := NewID("select"), NewID("select")
	if a == b || a == "select" {
		t.Fatalf("NewID returned %q and %q", a, b)
	}
	if got := ID("tabs").Sub(2); got != "tabs/2" {
		t.Fatalf("Sub(2) = %q", got)
	}
}

func TestFocusHandleKey(t *testing.T) {
	t.Parallel()
	var f Focus
	pressed := 0
	r := New(WithFocus(&f))
	r.Render(10, 2, Row(
		Text("a").ID("a").Focusable(),
		Auto(Text("b").ID("b").Focusable().On(on.Press(func() tea.Cmd { pressed++; return nil }))).ID("scope").Scope(),
	))
	for _, tt := range []struct {
		msg     tea.Msg
		handled bool
		want    ID
	}{
		{tea.KeyPressMsg{Code: tea.KeyTab}, true, "a"},
		{tea.KeyPressMsg{Code: tea.KeyEnter}, false, "a"}, // a has no Press handler
		{tea.KeyPressMsg{Code: tea.KeyTab}, true, "b"},
		{tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}, true, "a"},
		{tea.KeyReleaseMsg{Code: tea.KeyTab}, false, "a"},
		{tea.KeyPressMsg{Code: 'x'}, false, "a"},
		{tea.MouseClickMsg{X: 1, Y: 0, Button: tea.MouseLeft}, false, "b"},
		{tea.KeyPressMsg{Code: tea.KeyEnter}, true, "b"},
		{tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, true, "b"},
	} {
		got := false
		if k, press := tt.msg.(tea.KeyPressMsg); press {
			_, got = f.HandleKey(k, r.Frame())
		} else {
			r.Update(tt.msg)
		}
		if got != tt.handled || !f.Is(tt.want) {
			t.Fatalf("%T %v: handled %v, focus %v; want %v, %s", tt.msg, tt.msg, got, f.Current(), tt.handled, tt.want)
		}
	}
	if pressed != 2 {
		t.Fatalf("enter and space pressed b %d times, want 2", pressed)
	}
	f.Push("scope")
	if _, ok := f.HandleKey(tea.KeyPressMsg{Code: tea.KeyTab}, r.Frame()); !ok || !f.Within(r.Frame(), "scope") {
		t.Fatal("tab escaped scope")
	}
	r.ClickAt(0, 0)
	if !f.Is("b") {
		t.Fatal("click escaped scope")
	}
	if _, ok := f.HandleKey(tea.KeyPressMsg{Code: tea.KeyTab}, nil); !ok {
		t.Fatal("tab not handled without frame")
	}
	if _, ok := f.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, nil); ok {
		t.Fatal("enter handled without frame")
	}
	// b is focused, but it is outside the scope pushed, so it can't
	// be pressed.
	f.Set("b")
	f.Push("elsewhere")
	f.Set("b")
	if _, ok := f.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, r.Frame()); ok || pressed != 2 {
		t.Fatal("enter pressed a node outside the scope")
	}

	// It also can't be pressed once it is no longer focusable, like a
	// disabled button.
	f.Pop()
	r.Render(10, 2, Text("b").ID("b").On(on.Press(func() tea.Cmd { pressed++; return nil })))
	if _, ok := f.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, r.Frame()); ok || pressed != 2 {
		t.Fatal("enter pressed a node that can't be focused")
	}
}

// TestFocusPressPasses checks that a key is left to the program when a Press
// handler passes it on with [on.Pass].
func TestFocusPressPasses(t *testing.T) {
	t.Parallel()
	var f Focus
	disabled, pressed := true, 0
	r := New(WithFocus(&f))
	r.Render(10, 1, Text("save").ID("save").Focusable().On(on.Press(func() tea.Cmd {
		if disabled {
			return on.Pass
		}
		pressed++
		return nil
	})))
	f.Set("save")
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	if cmd, ok := f.HandleKey(enter, r.Frame()); ok || cmd != nil {
		t.Fatalf("a passed press was handled (%v), with command %v", ok, cmd != nil)
	}
	disabled = false
	if _, ok := f.HandleKey(enter, r.Frame()); !ok || pressed != 1 {
		t.Fatalf("handled %v, pressed %d times, want handled once", ok, pressed)
	}
}

// TestFocusEveryNode checks that the focus moves to the node types that got
// Focusable later than the others.
func TestFocusEveryNode(t *testing.T) {
	t.Parallel()

	buf := NewBuffer("v")
	tree := Column(
		Row(Text("r")).ID("row").Focusable(),
		Box(lipgloss.NewStyle(), Text("b")).ID("box").Focusable(),
		List(1, func(int) Child { return Text("l") }).ID("list").Focusable(),
		Fixed(1, Viewport(buf)).ID("slot"),
		Viewport(buf).ID("viewport").Focusable(),
		Centered(Text("c")).ID("center").Focusable(),
		Marquee("m", 0).ID("marquee").Focusable(),
	)
	var f Focus
	r := New(WithFocus(&f))
	r.Render(10, 7, tree)
	for _, want := range []ID{"row", "box", "list", "viewport", "center", "marquee", "row"} {
		f.Next(r.Frame())
		if !f.Is(want) {
			t.Fatalf("Next focused %v, want %v", f.Current(), want)
		}
	}
	r.ClickAt(0, 5)
	if !f.Is("center") {
		t.Fatalf("a click on the centered node focused %v", f.Current())
	}
}

// TestFocusPicksCursor checks which cursor is shown when there is a focus.
// The cursor inside the focused node is shown. A cursor inside another node
// that can take the focus is never shown. A cursor outside all of these
// nodes is shown as it would be without a focus.
func TestFocusPicksCursor(t *testing.T) {
	t.Parallel()

	panel := lipgloss.NewStyle()
	cur := tea.NewCursor(2, 0)
	input := func(id ID) Child {
		// The node with the cursor has no ID. The box around it takes the
		// focus, as with a Bubbles text input.
		return Box(panel, Text("> "+string(id)).Cursor(cur)).ID(id).Focusable()
	}
	viewport := func() Child {
		// The tests run in parallel, so each gets its own buffer and range.
		sel := Range{Anchor: Pos{Col: 1}, Head: Pos{Col: 1}}
		return Viewport(NewBuffer("text")).Caret(&sel).Cursor(cur).ID("vp").Focusable()
	}
	tests := []struct {
		name  string
		tree  Child
		focus ID // "" for none
		want  *image.Point
	}{
		{"the focused input", Column(input("a"), input("b")), "a", &image.Point{2, 0}},
		{"the focused input drawn last", Column(input("a"), input("b")), "b", &image.Point{2, 1}},
		{"nothing focused", Column(input("a"), input("b")), "", nil},
		{"focus on a node without a cursor", Column(Text("a").ID("a").Focusable(), input("b")), "a", nil},
		{"a cursor outside focusable nodes", Column(input("a"), Text("> c").Cursor(cur)), "", &image.Point{2, 1}},
		{"the focused cursor over a free one drawn later", Column(input("a"), Text("> c").Cursor(cur)), "a", &image.Point{2, 0}},
		{"a focusable node without an ID", Column(input("a"), Box(panel, Text("> c").Cursor(cur)).Focusable()), "", &image.Point{2, 1}},
		{"an unfocused input inside the focused panel", Column(input("a"), Column(input("b")).ID("panel").Focusable()), "panel", nil},
		{"text inside the focused panel", Column(input("a"), Column(Text("> b").Cursor(cur)).ID("panel").Focusable()), "panel", &image.Point{2, 1}},
		{"a focused viewport's caret", Column(input("a"), viewport()), "vp", &image.Point{1, 1}},
		{"an unfocused viewport's caret", Column(input("a"), viewport()), "a", &image.Point{2, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var f Focus
			if !tt.focus.IsZero() {
				f.Set(tt.focus)
			}
			got := New(WithFocus(&f)).ViewSize(10, 2, tt.tree).Cursor
			switch {
			case tt.want == nil && got != nil:
				t.Fatalf("cursor shown at %v, want none", got.Position)
			case tt.want != nil && (got == nil || got.X != tt.want.X || got.Y != tt.want.Y):
				t.Fatalf("cursor = %+v, want %v", got, *tt.want)
			}
		})
	}
}

// TestFocusCursorFollowsClick checks that the cursor moves to the input that
// a click focuses. Without a focus, the cursor drawn last is shown,
// whichever input the app treats as focused.
func TestFocusCursorFollowsClick(t *testing.T) {
	t.Parallel()

	cur := tea.NewCursor(2, 0)
	tree := Column(
		Text("> a").Cursor(cur).ID("a").Focusable(),
		Text("> b").Cursor(cur).ID("b").Focusable(),
	)
	var f Focus
	f.Set("b")
	r := New(WithFocus(&f))
	if c := r.ViewSize(10, 2, tree).Cursor; c == nil || c.Y != 1 {
		t.Fatalf("cursor = %+v, want on b", c)
	}
	r.ClickAt(0, 0)
	if c := r.ViewSize(10, 2, tree).Cursor; !f.Is("a") || c == nil || c.Y != 0 {
		t.Fatalf("after clicking a, focus %v and cursor %+v, want on a", f.Current(), c)
	}

	if c := New().ViewSize(10, 2, tree).Cursor; c == nil || c.Y != 1 {
		t.Fatalf("without a focus, cursor = %+v, want the last drawn, on b", c)
	}
}

// TestFocusCursorUnderEffects moves the focus between two cursors inside an
// effect that does not change. It checks that each cursor is shown or hidden
// as the effect does it, even though the frame's cells are reused.
func TestFocusCursorUnderEffects(t *testing.T) {
	t.Parallel()

	c := tea.NewCursor(0, 0)
	// The wipe shows the left half, where a is, and hides b.
	tree := Transition(0.5, Row(
		Fixed(5, Text("a").Cursor(c).ID("a").Focusable()),
		Fixed(5, Text("b").Cursor(c).ID("b").Focusable()),
	), fx.Wipe{From: fx.Left})
	var f Focus
	r := New(WithFocus(&f))
	for _, id := range []ID{"b", "a", "b", "a"} {
		f.Set(id)
		got := r.ViewSize(10, 1, tree).Cursor
		if id == "a" && (got == nil || got.X != 0) {
			t.Fatalf("focus on a: cursor %+v, want at 0,0", got)
		}
		if id == "b" && got != nil {
			t.Fatalf("focus on b, hidden by the wipe: cursor shown at %v", got.Position)
		}
	}
}

// TestFocusCoveredCursorGivesWay checks that when a layer covers the focused
// input's cursor, the cursor drawn by the layer is shown instead.
func TestFocusCoveredCursorGivesWay(t *testing.T) {
	t.Parallel()

	tree := Overlay(
		Text("> a").Cursor(tea.NewCursor(2, 0)).ID("a").Focusable(),
		Layer(Text("dialog > ").Cursor(tea.NewCursor(8, 0))).Anchor(Start, Start),
	)
	var f Focus
	f.Set("a")
	if got := New(WithFocus(&f)).ViewSize(10, 1, tree).Cursor; got == nil || got.X != 8 {
		t.Fatalf("cursor %+v, want the layer's, at 8,0", got)
	}
}

// TestFocusLeavingCursor checks that the cursor of an input that is
// animating out is not shown, because the input takes no input then.
func TestFocusLeavingCursor(t *testing.T) {
	t.Parallel()

	leaving, _ := leavingPresence()
	tree := Column(
		Present(leaving, Text("> a").Cursor(tea.NewCursor(2, 0)).ID("a").Focusable()),
		Text("ok").ID("ok").Focusable(),
	)
	for _, id := range []ID{"ok", "a"} {
		var f Focus
		f.Set(id)
		if got := New(WithFocus(&f)).ViewSize(10, 2, tree).Cursor; got != nil {
			t.Fatalf("focus on %s: cursor of the input animating out shown at %v", id, got.Position)
		}
	}
}

// TestFocusCursorPickedOnScreen checks that the cursor is picked by where
// effects and layers leave each one on screen. The focused cursor is shown
// when an effect moved it out from under a layer. Another visible cursor is
// shown when an effect hides the focused one.
func TestFocusCursorPickedOnScreen(t *testing.T) {
	t.Parallel()

	c := tea.NewCursor(0, 0)
	tests := []struct {
		name string
		tree Child
		want int // the cursor's column
	}{
		{
			// The slide is halfway in from the left, so a's cursor at 7 is
			// drawn at 2. That is clear of the layer, which covers 6 to 9
			// and has a cursor at 7.
			"moved out from under a layer",
			Overlay(
				Transition(0.5, Text("       a").Cursor(tea.NewCursor(7, 0)).ID("a").Focusable(), fx.Slide{From: fx.Left}),
				Layer(Text("[  ]").Cursor(tea.NewCursor(1, 0))).Anchor(End, Start),
			),
			2,
		},
		{
			// The wipe shows only the left half, which hides a at column 5.
			"hidden by an effect beside a free one",
			Column(
				Transition(0.5, Row(Fixed(5, Text("")), Fixed(5, Text("a").Cursor(c).ID("a").Focusable())), fx.Wipe{From: fx.Left}),
				Text("free").Cursor(tea.NewCursor(3, 0)),
			),
			3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var f Focus
			f.Set("a")
			if got := New(WithFocus(&f)).ViewSize(10, 2, tt.tree).Cursor; got == nil || got.X != tt.want {
				t.Fatalf("cursor = %+v, want at column %d", got, tt.want)
			}
		})
	}

	// Without a focus, only the cursor drawn last counts, so none is shown
	// while that one is covered.
	tree := Overlay(
		Column(Text("> a").Cursor(tea.NewCursor(2, 0)), Text("> b").Cursor(tea.NewCursor(2, 0))),
		Layer(Text("over b")).Anchor(Start, End),
	)
	if got := New().ViewSize(10, 2, tree).Cursor; got != nil {
		t.Fatalf("without a focus, a cursor drawn before a covered one is shown at %v", got.Position)
	}
}

func TestContextFocus(t *testing.T) {
	t.Parallel()

	type seen struct{ focused, ok bool }
	got := map[string]seen{}
	part := func(name string) Child {
		return LayoutFunc(func(ctx Context) Child {
			f, ok := ctx.Focus()
			got[name] = seen{f, ok}
			return Text(name)
		})
	}
	tree := Column(
		// A part of a node that takes the focus belongs to that node, like
		// the rows of a list. This holds even through a box between them
		// that has no ID.
		Box(lipgloss.NewStyle(), Column(Box(lipgloss.NewStyle(), part("in")).Focusable(), part("in2"))).ID("pane").Focusable(),
		// A part of a node that has an ID but can't take the focus belongs
		// to no focus.
		Box(lipgloss.NewStyle(), part("free")).ID("label"),
		// A part inside two nodes that can take the focus belongs to the
		// nearest one.
		Box(lipgloss.NewStyle(), Box(lipgloss.NewStyle(), part("inner")).ID("inner").Focusable()).ID("outer").Focusable(),
	)

	var f Focus
	r := New(WithFocus(&f))
	r.Render(20, 6, tree)
	want := map[string]seen{"in": {false, true}, "in2": {false, true}, "free": {false, false}, "inner": {false, true}}
	if !maps.Equal(got, want) {
		t.Fatalf("nothing focused: %v, want %v", got, want)
	}
	f.Set("pane")
	r.Render(20, 6, tree)
	if !got["in"].focused || !got["in2"].focused || got["inner"].focused {
		t.Fatalf("pane focused: %v", got)
	}
	f.Set("outer")
	r.Render(20, 6, tree)
	if got["inner"].focused || got["in"].focused {
		t.Fatalf("outer focused: %v", got)
	}
	f.Set("inner")
	r.Render(20, 6, tree)
	if !got["inner"].focused {
		t.Fatalf("inner focused: %v", got)
	}

	// Without a focus, Focus reports false for ok.
	Render(20, 6, tree)
	if got["in"].ok {
		t.Fatalf("without a focus: %v", got)
	}
}

func TestFrameVisible(t *testing.T) {
	// The scroll is on rows 1 to 3. The node in it is 4 rows high, after one
	// other row.
	scrolled := func(y int) Child {
		return Column(
			Text("top").ID("top"),
			Fixed(3, Scroll(Column(
				Text("-"),
				Text("a\nb\nc\nd").ID("node").Focusable(),
				Text("-\n-\n-\n-"),
			), y).ID("scroll")),
		)
	}
	covered := Overlay(Text("abc\ndef").ID("node"), Layer(Text("over")).Anchor(Start, Start))
	slid := func(at float64) Child {
		return Fixed(4, Transition(at, Text("abcd").ID("node"), fx.Slide{From: fx.Left}))
	}
	tests := []struct {
		name string
		tree Child
		id   ID
		want image.Rectangle // empty for a node that isn't on screen
	}{
		{"whole", scrolled(1), "top", image.Rect(0, 0, 10, 1)},
		{"cut at the bottom", scrolled(0), "node", image.Rect(0, 2, 10, 4)},
		{"cut at both ends", scrolled(2), "node", image.Rect(0, 1, 10, 4)},
		{"cut at the top", scrolled(4), "node", image.Rect(0, 1, 10, 2)},
		{"scrolled away", scrolled(5), "node", image.Rectangle{}},
		{"off the screen", Fixed(9, Column(Fixed(6, nil), Text("x").ID("node"))), "node", image.Rectangle{}},
		{"under a layer", covered, "node", image.Rect(0, 0, 10, 5)},
		{"unknown", scrolled(0), "nope", image.Rectangle{}},
		{"no ID", scrolled(0), "", image.Rectangle{}},
		{"slid halfway in", Row(slid(0.5)), "node", image.Rect(0, 0, 2, 5)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := New() // effects move nodes only when they're drawn
			r.Render(10, 5, tt.tree)
			f := r.Frame()
			got, ok := f.Visible(tt.id)
			if got != tt.want || ok == tt.want.Empty() {
				t.Errorf("Visible(%q) = %v, %v; want %v", tt.id, got, ok, tt.want)
			}
			if r, _ := f.Rect(tt.id); !got.In(r) {
				t.Errorf("%v is not inside the node, at %v", got, r)
			}
		})
	}
	// The node still has a place while it's out of sight, because it can be
	// focused.
	if _, ok := Solve(10, 5, scrolled(5)).Rect("node"); !ok {
		t.Error("the node scrolled away is not in the frame")
	}
	if _, ok := (*Frame)(nil).Visible("node"); ok {
		t.Error("a nil frame has a node on screen")
	}
}
