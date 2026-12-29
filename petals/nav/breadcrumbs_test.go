// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

// places returns a function that lists names as siblings, with the last one
// disabled.
func places(names ...string) func() []Crumb[string] {
	return func() []Crumb[string] {
		out := make([]Crumb[string], len(names))
		for i, n := range names {
			out[i] = Crumb[string]{Value: n}
		}
		out[len(out)-1].Disabled, out[len(out)-1].Why = true, "needs admin"
		return out
	}
}

// trail returns the path the tests use. The environments and the services have
// siblings.
func trail() []Crumb[string] {
	return []Crumb[string]{
		{Value: "acme"},
		{Value: "payments"},
		{Value: "production", Siblings: places("staging", "production", "canary", "sandbox")},
		{Value: "gw", Label: "api-gateway", Siblings: places("ledger", "gw", "hooks")},
	}
}

// crumbRig draws breadcrumbs w cells wide at the top of a screen 60 wide, with
// a root that has the model's focus, as a program does.
type crumbRig struct {
	t     *testing.T
	ui    *bloom.Root
	focus bloom.Focus
	b     *Breadcrumbs[string]
	w     int
	got   []string // where the user went, as "level value"
	out   string
}

func newCrumbRig(t *testing.T, w int, crumbs ...Crumb[string]) *crumbRig {
	t.Helper()
	r := &crumbRig{t: t, b: NewBreadcrumbs(crumbs...), w: w}
	r.ui = bloom.New(bloom.WithFocus(&r.focus), bloom.WithClickDelay(false))
	r.b.FocusFrom(&r.focus)
	// No program runs here to draw the frames of a fade.
	st := menu.DefaultStyles(style.Default().Scope)
	st.Float.Open, st.Float.Close = style.Transition{}, style.Transition{}
	r.b.Menu().Styles(st)
	r.draw()
	return r
}

func (r *crumbRig) draw() {
	r.out = screen(r.ui.Render(60, 10, bloom.Column(
		bloom.Auto(bloom.Row(bloom.Fixed(r.w, r.b), bloom.Fill(nil))),
		bloom.Fill(nil),
	)))
}

// run runs cmd, and records where it goes.
func (r *crumbRig) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			r.run(c)
		}
	case CrumbMsg[string]:
		if msg.ID != r.b.ID() {
			r.t.Errorf("sent by %v, want %v", msg.ID, r.b.ID())
		}
		r.got = append(r.got, fmt.Sprint(msg.Index, " ", msg.Value))
	case redraw.Msg:
		r.draw()
		r.update(msg)
	}
}

func (r *crumbRig) update(msg tea.Msg) {
	cmd, _ := r.b.Update(msg, r.ui.Frame())
	r.run(cmd)
	r.draw()
}

// send gives msgs to the root, and reports whether the last key press was used.
func (r *crumbRig) send(msgs ...tea.Msg) bool {
	used := false
	for _, msg := range msgs {
		var cmd tea.Cmd
		if k, ok := msg.(tea.KeyPressMsg); ok {
			cmd, used = r.ui.Key(k)
		} else {
			cmd = r.ui.Update(msg)
		}
		r.run(cmd)
		r.draw()
	}
	return used
}

// click clicks the first s on screen, dx cells from its start.
func (r *crumbRig) click(s string, dx int) {
	r.t.Helper()
	for y, line := range strings.Split(r.out, "\n") {
		if before, _, ok := strings.Cut(line, s); ok {
			r.send(click(ansi.StringWidth(before)+dx, y)...)
			return
		}
	}
	r.t.Fatalf("%q isn't on screen:\n%s", s, r.out)
}

func (r *crumbRig) want(went ...string) {
	r.t.Helper()
	if !slices.Equal(r.got, went) {
		r.t.Fatalf("went to %q, want %q", r.got, went)
	}
	r.got = nil
}

func (r *crumbRig) wantRow(want string) {
	r.t.Helper()
	if got, _, _ := strings.Cut(r.out, "\n"); got != want {
		r.t.Fatalf("drew %q, want %q", got, want)
	}
}

var (
	enter     = tea.KeyPressMsg{Code: tea.KeyEnter}
	esc       = tea.KeyPressMsg{Code: tea.KeyEscape}
	backspace = tea.KeyPressMsg{Code: tea.KeyBackspace}
)

func TestBreadcrumbsClick(t *testing.T) {
	t.Parallel()

	r := newCrumbRig(t, 60, trail()...)
	r.wantRow(" acme › payments › production ▾ › api-gateway ▾")

	// A click on a crumb goes to it, on its padding too. The path stays until
	// the program changes it.
	r.click("payments", 2)
	r.click("payments", -1)
	r.want("1 payments", "1 payments")
	r.click("›", 0)
	r.want()
	if len(r.b.Crumbs()) != 4 {
		t.Fatal("the breadcrumbs changed the path themselves")
	}

	// One with siblings goes to itself with a click on its label, and lists
	// them with one on its arrow.
	r.click("production", 0)
	r.want("2 production")
	r.click("▾", 0)
	if !strings.Contains(r.out, "✓ production") {
		t.Fatalf("no check at the crumb itself:\n%s", r.out)
	}
	r.click("canary", 0)
	r.want("2 canary")
	if r.b.Menu().IsOpen() {
		t.Fatal("the menu stayed open after a pick")
	}

	// The current place isn't a link, so all of it opens the menu. Picking it
	// there again goes nowhere, and neither does a disabled one.
	r.click("api-gateway", 3)
	if !strings.Contains(r.out, "ledger") {
		t.Fatalf("no menu:\n%s", r.out)
	}
	r.click("✓ gw", 2)
	r.click("api-gateway", 3)
	r.click("hooks", 0)
	r.want()
	// Pressed again, it closes the menu. A click on another crumb closes it too.
	r.click("api-gateway", 3)
	if r.b.Menu().IsOpen() {
		t.Fatal("a second click left the menu open")
	}
	r.click("api-gateway", 3)
	r.click("payments", 0)
	r.want("1 payments")
	if r.b.Menu().IsOpen() {
		t.Fatal("going elsewhere left the menu open")
	}
}

func TestBreadcrumbsDisabled(t *testing.T) {
	t.Parallel()

	crumbs := trail()
	crumbs[1].Disabled, crumbs[2].Disabled = true, true
	r := newCrumbRig(t, 60, crumbs...)
	r.click("payments", 0)
	r.want()
	// With siblings, there's still a menu to open, from anywhere on the crumb.
	r.click("production", 0)
	r.click("staging", 0)
	r.want("2 staging")

	// Going up skips them.
	r.run(r.b.Up())
	r.want("0 acme")
}

func TestBreadcrumbsKeys(t *testing.T) {
	t.Parallel()

	r := newCrumbRig(t, 60, trail()...)
	if r.send(arrowLeft) || r.send(enter) {
		t.Fatal("used a key without the focus")
	}
	r.b.Focus()
	r.draw()

	// It starts on the last crumb, and at either end the arrows pass.
	if r.send(arrowRight) {
		t.Fatal("right at the last crumb was used")
	}
	r.send(arrowLeft, enter)
	r.want("2 production")
	r.send(home, enter)
	r.want("0 acme")
	if r.send(arrowLeft) {
		t.Fatal("left at the first crumb was used")
	}
	if r.send(arrowDown) {
		t.Fatal("down was used on a crumb without siblings")
	}

	// Down opens the menu, where the crumb itself is highlighted. Esc closes it
	// and leaves the focus.
	r.send(end, arrowLeft, arrowDown, arrowDown, enter)
	r.want("2 canary")
	r.send(arrowDown, esc, enter)
	r.want("2 production")
	// On the current place, enter opens it.
	r.send(end, enter, arrowUp, enter)
	r.want("3 ledger")

	r.send(backspace)
	r.want("2 production")
}

func TestBreadcrumbsAtRoot(t *testing.T) {
	t.Parallel()

	r := newCrumbRig(t, 60, Crumb[string]{Value: "acme"})
	r.b.Focus()
	r.draw()
	if r.send(backspace) {
		t.Fatal("backspace was used at the root")
	}
	r.send(enter, home, end)
	r.click("acme", 0)
	r.want()

	// Without crumbs there is nothing to draw, or to break.
	r.b.SetCrumbs()
	r.draw()
	r.send(enter, home, end, arrowLeft, arrowDown, backspace)
	r.run(tea.Batch(r.b.Up(), r.b.Go(0)))
	r.want()
	if r.out != "" {
		t.Fatalf("drew %q without crumbs", r.out)
	}
}

func TestBreadcrumbsFold(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		w    int
		want string
	}{
		{48, " acme › payments › production ▾ › api-gateway ▾"},
		{47, " acme › … › production ▾ › api-gateway ▾"},
		{41, " acme › … › production ▾ › api-gateway ▾"},
		{40, " acme › … › api-gateway ▾"},
		{26, " acme › … › api-gateway ▾"},
		{25, " … › api-gateway ▾"},
		{19, " … › api-gateway ▾"},
		{18, " … › api-gatew… ▾"},
		{10, " … › a… ▾"},
	} {
		r := newCrumbRig(t, tt.w, trail()...)
		r.wantRow(tt.want)
	}
	// Nothing is wider than the room it's given.
	for w := 1; w < 50; w++ {
		r := newCrumbRig(t, w, trail()...)
		if got := ansi.StringWidth(r.out); got > w {
			t.Errorf("%d cells wide, with room for %d: %q", got, w, r.out)
		}
	}
	r := newCrumbRig(t, 8, Crumb[string]{Value: "a-long-root"})
	r.wantRow(" a-lon…")
}

func TestBreadcrumbsFoldFirst(t *testing.T) {
	t.Parallel()

	// A root that's too long gives way before the crumbs near the end do.
	r := newCrumbRig(t, 24, Crumb[string]{Value: strings.Repeat("x", 30)}, Crumb[string]{Value: "a"}, Crumb[string]{Value: "b"})
	r.wantRow(" … › a › b")
}

func TestBreadcrumbsFoldedMenu(t *testing.T) {
	t.Parallel()

	r := newCrumbRig(t, 30, trail()...)
	r.wantRow(" acme › … › api-gateway ▾")
	r.click("…", 0)
	r.click("production", 0)
	r.want("2 production")

	// The arrows stop at the "…", and down opens it too.
	r.b.Focus()
	r.send(end, arrowLeft, arrowDown, enter)
	r.want("1 payments")

	// When more crumbs fit, the open menu has only those that still don't.
	r.send(enter)
	resize := func(w int) {
		r.w = w
		r.update(tea.WindowSizeMsg{Width: 60, Height: 10})
	}
	resize(42)
	if !r.b.Menu().IsOpen() || len(r.b.Menu().Items()) != 1 {
		t.Fatalf("open: %v, with items %v", r.b.Menu().IsOpen(), r.b.Menu().Items())
	}
	resize(60)
	if r.b.Menu().IsOpen() {
		t.Fatal("the menu stayed open without a …")
	}

	// The focus goes to the "…" when its crumb is folded, and back.
	r.send(end, arrowLeft)
	r.w = 30
	r.draw()
	if got := r.b.current(); got != folded {
		t.Fatalf("the focus is on %d, want the …", got)
	}
	r.w = 60
	r.draw()
	if got := r.b.current(); got != 2 {
		t.Fatalf("the focus is on %d, want 2", got)
	}
}

// TestBreadcrumbsFoldedMenuMoves checks that the open menu follows a resize
// that folds other crumbs, but as many.
func TestBreadcrumbsFoldedMenuMoves(t *testing.T) {
	t.Parallel()

	r := newCrumbRig(t, 30, Crumb[string]{Value: "organization"}, Crumb[string]{Value: "aa"},
		Crumb[string]{Value: "bb"}, Crumb[string]{Value: "cc"})
	r.w = 24
	r.draw()
	r.wantRow(" organization › … › cc")
	r.click("…", 0)
	r.w = 14
	r.update(tea.WindowSizeMsg{Width: 60, Height: 10})
	r.wantRow(" … › bb › cc")
	var got []string
	for _, it := range r.b.Menu().Items() {
		got = append(got, it.Label)
	}
	if want := []string{"organization", "aa"}; !slices.Equal(got, want) {
		t.Fatalf("the menu has %q, want %q", got, want)
	}
}

func TestBreadcrumbsSetCrumbs(t *testing.T) {
	t.Parallel()

	r := newCrumbRig(t, 60, trail()...)
	r.b.Focus()
	r.send(home, end, arrowLeft, arrowDown)

	// The same path, as a program gives it in each View, changes nothing.
	r.b.SetCrumbs(trail()...)
	r.draw()
	if !r.b.Menu().IsOpen() || r.b.current() != 2 {
		t.Fatalf("open: %v, and the focus is on %d", r.b.Menu().IsOpen(), r.b.current())
	}
	// Another closes the menu, and puts the focus on its last crumb.
	r.b.SetCrumbs(trail()[:2]...)
	r.draw()
	if r.b.Menu().IsOpen() || r.b.current() != 0 {
		t.Fatalf("open: %v, and the focus is on %d", r.b.Menu().IsOpen(), r.b.current())
	}
}

func TestBreadcrumbsOnGo(t *testing.T) {
	t.Parallel()

	r := newCrumbRig(t, 60, trail()...)
	var got []CrumbMsg[string]
	r.b.OnGo(func(m CrumbMsg[string]) tea.Cmd { got = append(got, m); return nil })
	r.click("payments", 0)
	r.want() // no message
	if len(got) != 1 || got[0].Index != 1 || got[0].Value != "payments" {
		t.Fatalf("OnGo ran with %v", got)
	}
}

func TestBreadcrumbsHandleKey(t *testing.T) {
	t.Parallel()

	b := NewBreadcrumbs(trail()...)
	if _, used := b.HandleKey(enter, nil); used {
		t.Fatal("used a key without focus")
	}
	b.Focus()
	cmd, used := b.HandleKey(backspace, nil)
	if !used {
		t.Fatal("backspace wasn't used")
	}
	if msg, ok := cmd().(CrumbMsg[string]); !ok || msg.Value != "production" {
		t.Fatalf("sent %v", msg)
	}
	b.HandleKey(arrowDown, nil)
	if !b.Menu().IsOpen() {
		t.Fatal("down didn't open the menu")
	}
	b.HandleKey(esc, nil)
	if b.Menu().IsOpen() {
		t.Fatal("esc didn't reach the menu")
	}
}

// TestBreadcrumbsLooks draws breadcrumbs in each state, one under another: at
// rest, folded, and with a crumb hovered, focused, disabled, and open.
func TestBreadcrumbsLooks(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		for _, look := range BreadcrumbsLooks() {
			t.Run(depth+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				st := BreadcrumbsStylesFor(sc, look, style.Primary)
				state := func(change func(b *Breadcrumbs[string])) bloom.Child {
					b := NewBreadcrumbs(trail()...).Styles(st)
					b.Menu().Styles(menu.DefaultStyles(sc))
					change(b)
					return bloom.Fixed(1, b)
				}
				snapshot.RequireEqual(t, bloom.New().Render(52, 20, bloom.Column(
					state(func(*Breadcrumbs[string]) {}),
					state(func(b *Breadcrumbs[string]) { b.hover = crumbPart{i: 1} }),
					state(func(b *Breadcrumbs[string]) { b.hover = crumbPart{i: 2, down: true} }),
					state(func(b *Breadcrumbs[string]) { b.hover = crumbPart{i: 3} }),
					state(func(b *Breadcrumbs[string]) { b.cursor = 2; b.Focus() }),
					state(func(b *Breadcrumbs[string]) { b.Focus() }),
					state(func(b *Breadcrumbs[string]) { b.crumbs[1].Disabled = true }),
					bloom.Row(bloom.Fixed(30, state(func(*Breadcrumbs[string]) {}))),
					bloom.Row(bloom.Fixed(30, state(func(b *Breadcrumbs[string]) { b.cursor = folded; b.Focus() }))),
					bloom.Row(bloom.Fixed(18, state(func(*Breadcrumbs[string]) {}))),
					state(func(b *Breadcrumbs[string]) { b.toggle(2) }),
				)))
			})
		}
	}
}
