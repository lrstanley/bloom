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
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

var tab = tea.KeyPressMsg{Code: tea.KeyTab}

// rowsID is a node beside the paginator that has the focus first, as a table does.
const rowsID bloom.ID = "rows"

// pageHarness draws a paginator under a node that can be focused, and gives both
// the root and the paginator every message, as a program does.
type pageHarness struct {
	t     *testing.T
	r     *bloom.Root
	focus bloom.Focus
	p     *Paginator
	moves []string
	w     int
	out   string
}

func newPageHarness(t *testing.T, p *Paginator, look PaginatorLook) *pageHarness {
	t.Helper()
	h := &pageHarness{t: t, p: p, w: 90}
	h.r = bloom.New(bloom.WithFocus(&h.focus), bloom.WithClickDelay(false))
	st := PaginatorStylesFor(depths()["nocolor"], look, style.Primary)
	// No program runs here to draw the frames of a fade.
	st.Size.Float.Open, st.Size.Float.Close = style.Transition{}, style.Transition{}
	p.FocusFrom(&h.focus).Styles(st).
		OnChange(func(m PageMsg) tea.Cmd {
			h.moves = append(h.moves, fmt.Sprintf("%d>%d/%d", m.From, m.Index, m.Size))
			return nil
		})
	h.focus.Set(rowsID)
	h.draw()
	return h
}

func (h *pageHarness) draw() {
	rows := bloom.Box(lipgloss.NewStyle(), bloom.Text("rows")).ID(rowsID).Focusable()
	h.out = screen(h.r.Render(h.w, 12, bloom.Column(bloom.Fixed(1, rows), h.p)))
}

func (h *pageHarness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		h.r.Update(msg)
		h.p.Update(msg, h.r.Frame())
		h.draw()
	}
}

// at returns where text is on screen.
func (h *pageHarness) at(text string) (x, y int) {
	h.t.Helper()
	for y, line := range strings.Split(h.out, "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			return ansi.StringWidth(before), y
		}
	}
	h.t.Fatalf("%q isn't on screen:\n%s", text, h.out)
	return 0, 0
}

func (h *pageHarness) click(text string) { h.t.Helper(); h.send(click(h.at(text))...) }

func (h *pageHarness) want(moves ...string) {
	h.t.Helper()
	if !slices.Equal(h.moves, moves) {
		h.t.Fatalf("moved %q, want %q", h.moves, moves)
	}
	h.moves = nil
}

func (h *pageHarness) focused(id bloom.ID) {
	h.t.Helper()
	if got := h.focus.Current(); got != id {
		h.t.Fatalf("the focus is on %q, want %q", got, id)
	}
}

func TestPageSlots(t *testing.T) {
	t.Parallel()

	for around := range 4 {
		for pages := 1; pages <= 30; pages++ {
			for at := range pages {
				slots := pageSlots(at, pages, around)
				name := fmt.Sprintf("page %d of %d, %d around: %v", at, pages, around, slots)
				if len(slots) != min(pages, 2*around+5) {
					t.Fatalf("%s: %d slots", name, len(slots))
				}
				if slots[0] != 0 || slots[len(slots)-1] != pages-1 {
					t.Fatalf("%s: the ends are missing", name)
				}
				for i := max(at-around, 0); i <= min(at+around, pages-1); i++ {
					if !slices.Contains(slots, i) {
						t.Fatalf("%s: no %d", name, i)
					}
				}
				for k := 1; k < len(slots); k++ {
					switch {
					case slots[k] == gapSlot:
						if slots[k+1]-slots[k-1] < 3 {
							t.Fatalf("%s: a gap in place of one page", name)
						}
					case slots[k-1] != gapSlot && slots[k] != slots[k-1]+1:
						t.Fatalf("%s: pages are missing without a gap", name)
					}
				}
			}
		}
	}
}

func TestPaginatorBounds(t *testing.T) {
	t.Parallel()

	p := NewPaginator(288).SetSize(25)
	check := func(at, pages, from, to int) {
		t.Helper()
		f, u := p.Bounds()
		if p.Index() != at || p.Pages() != pages || f != from || u != to {
			t.Fatalf("on page %d of %d, with %d to %d; want %d of %d, with %d to %d",
				p.Index(), p.Pages(), f, u, at, pages, from, to)
		}
	}
	check(0, 12, 0, 25)
	p.Select(11)
	check(11, 12, 275, 288)
	p.Select(12).Select(-1)
	check(11, 12, 275, 288)

	// Another size keeps the first item in sight.
	p.Select(4).SetSize(10)
	check(10, 29, 100, 110)
	p.SetSize(100)
	check(1, 3, 100, 200)
	p.SetSize(0)
	check(100, 288, 100, 101)

	// With fewer items, it's on the last page there is.
	p.SetSize(25).SetTotal(50)
	check(1, 2, 25, 50)
	p.SetTotal(0)
	check(0, 1, 0, 0)
	if p.Next() != nil || p.Prev() != nil || p.Go(5) != nil || p.Jump() != nil {
		t.Fatal("went somewhere without items")
	}
	if got := PageRange(0, 0, 0); got != "0 of 0" {
		t.Fatalf("range %q", got)
	}
	if got := screen(bloom.Render(60, 1, p.Range(PageRange))); got != "0 of 0    ‹ prev  1  next ›" {
		t.Fatalf("drew %q", got)
	}
}

func TestPaginatorMsg(t *testing.T) {
	t.Parallel()

	p := NewPaginator(30).SetSize(10)
	cmd := p.Next()
	if cmd == nil {
		t.Fatal("no command")
	}
	if got, want := cmd(), (PageMsg{ID: p.ID(), From: 0, Index: 1, Size: 10}); got != want {
		t.Fatalf("sent %#v, want %#v", got, want)
	}
}

func TestPaginatorClick(t *testing.T) {
	t.Parallel()

	h := newPageHarness(t, NewPaginator(12).Select(6), PaginatorNumbers)
	h.click("prev")
	h.click("next")
	h.click(" 9 ")
	h.click(" 9 ") // the page it's on
	h.click("12")
	h.click("next") // there is none
	h.want("6>5/1", "5>6/1", "6>8/1", "8>11/1")
	h.focused(h.p.ID())

	h = newPageHarness(t, NewPaginator(5), PaginatorDots)
	x, y := h.at("○ ○")
	h.send(click(x+2, y)...)
	h.want("0>2/1")

	h = newPageHarness(t, NewPaginator(5), PaginatorCompact)
	h.click("›")
	h.want("0>1/1")
	h.click("2 / 5")
	if !h.p.Jumping() {
		t.Fatal("a click on the count didn't open the field")
	}
	h.want()
}

// The button for the next page stays under the pointer, and so does the one for the
// page before.
func TestPaginatorStill(t *testing.T) {
	t.Parallel()

	for _, look := range PaginatorLooks() {
		for _, total := range []int{3, 9, 12, 120} {
			if look == PaginatorDots && total > 12 {
				continue // each dot is as wide as the others
			}
			st := PaginatorStylesFor(depths()["nocolor"], look, style.Primary)
			st.Prev, st.Next = "‹", "›"
			p := NewPaginator(total*10).SetSize(10).Styles(st).Range(PageRange).Sizes(10, 200)
			at := func() (prev, next int) {
				out := screen(bloom.Render(120, 1, p))
				before, rest, _ := strings.Cut(out, "‹")
				between, _, _ := strings.Cut(rest, "›")
				return ansi.StringWidth(before), ansi.StringWidth(before + between)
			}
			prev, next := at()
			for i := range p.Pages() {
				p.Select(i)
				if x, y := at(); x != prev || y != next {
					t.Fatalf("%s: on page %d of %d, the buttons are at %d and %d, not %d and %d",
						look, i, total, x, y, prev, next)
				}
			}
		}
	}
}

func TestPaginatorKeys(t *testing.T) {
	t.Parallel()

	h := newPageHarness(t, NewPaginator(12), PaginatorNumbers)
	h.send(letter('n'), letter('n'), letter('p'))
	h.want("0>1/1", "1>2/1", "2>1/1")
	h.send(arrowRight, end)
	h.want() // without focus
	h.p.Focus()
	h.send(arrowRight, end, letter('n'), arrowRight, home, letter('p'), arrowLeft)
	h.want("1>2/1", "2>11/1", "11>0/1")

	h.p.KeyMap(DefaultPaginatorKeyMap().FocusedOnly())
	h.draw()
	h.send(letter('n'), letter('g'), letter('l'))
	h.want("0>1/1")
	if h.p.Jumping() {
		t.Fatal("g opened the field")
	}

	// Rebound keys.
	km, err := key.NewMap(map[string][]string{"paginator.next": {"x"}})
	if err != nil {
		t.Fatal(err)
	}
	h = newPageHarness(t, NewPaginator(12).Rebind(km), PaginatorNumbers)
	h.send(letter('n'), letter('x'))
	h.want("0>1/1")
}

func TestPaginatorWheel(t *testing.T) {
	t.Parallel()

	h := newPageHarness(t, NewPaginator(3), PaginatorDots)
	x, y := h.at("●")
	h.send(wheel(x, y, true))
	h.want() // scrolling past it
	h.p.Focus()
	h.send(wheel(x, y, true), wheel(x, y, true), wheel(x, y, true), wheel(x, y, false))
	h.want("0>1/1", "1>2/1", "2>1/1")
}

func TestPaginatorJump(t *testing.T) {
	t.Parallel()

	h := newPageHarness(t, NewPaginator(12), PaginatorNumbers)
	typed := func(keys ...tea.Msg) {
		t.Helper()
		h.send(letter('g'))
		h.focused(h.p.field.ID())
		h.at("Go to")
		h.at("of 12")
		h.send(keys...)
	}
	closed := func(at bloom.ID) {
		t.Helper()
		if h.p.Jumping() || strings.Contains(h.out, "Go to") {
			t.Fatalf("the field is still open:\n%s", h.out)
		}
		h.focused(at)
	}

	// Typing replaces the number, and drops what isn't a digit, such as the keys that
	// turn the page.
	typed(letter('n'), letter('7'), enter)
	h.want("0>6/1")
	closed(rowsID)

	typed(letter('9'), letter('9'), enter) // the nearest there is
	typed(letter('0'), enter)
	h.want("6>11/1", "11>0/1")
	typed(enter)
	typed(letter('4'), esc)
	typed(backspace, enter)
	h.want()
	closed(rowsID)

	// The focus leaves it.
	typed(letter('4'))
	x, y := h.at("rows")
	h.send(click(x, y)...)
	h.want()
	closed(rowsID)
	typed(letter('4'), tab)
	h.want()
	closed(rowsID)

	// With the mouse, from the "…". A click beside the field keeps it open.
	h.click("…")
	h.focused(h.p.field.ID())
	h.send(tea.PasteMsg{Content: "8"})
	h.click("of 12")
	h.focused(h.p.field.ID())
	h.click("⏎")
	h.want("0>7/1")
	closed(h.p.ID())

	h.p.Jumps(false)
	h.draw()
	h.click("…")
	h.send(letter('g'))
	h.want()
	closed(h.p.ID())
}

func TestPaginatorBlur(t *testing.T) {
	t.Parallel()

	h := newPageHarness(t, NewPaginator(12).Sizes(1, 2), PaginatorNumbers)
	h.send(letter('g'))
	h.p.Blur()
	if h.p.Jumping() {
		t.Fatal("the field is still open")
	}
	h.focused(rowsID)

	h.click("▾")
	h.p.Blur()
	if h.p.pick.IsOpen() {
		t.Fatal("the menu is still open")
	}
	h.focused("")

	// A dialog that opens over the field closes it, and then gives it the focus back.
	h.focus.Set(rowsID)
	h.send(letter('g'))
	h.focus.Push("dialog")
	h.send(nil)
	h.focus.Pop()
	h.send(nil)
	h.focused(rowsID)

	// Without a shared focus.
	p := NewPaginator(12)
	p.Focus()
	p.Jump()
	p.Blur()
	if p.Jumping() || p.field.Focused() {
		t.Fatal("the field kept the focus")
	}
}

func TestPaginatorSizes(t *testing.T) {
	t.Parallel()

	h := newPageHarness(t, NewPaginator(288).SetSize(25).Sizes(50, 10, 25, 100).Range(PageRange).Select(4), PaginatorCompact)
	h.at("Rows  25")
	h.at("101–125 of 288")
	h.click("▾")
	h.click(" 50")
	h.want("4>2/50")
	h.at("Rows  50")
	h.at("101–150 of 288")

	// Its keys are its own while it's open.
	h.focused(h.p.pick.ID())
	h.send(enter, home, letter('n'), enter)
	h.want("2>10/10")

	// The size there is now is an option, even if it's not one of the sizes.
	h.p.SetSize(33)
	if got := len(h.p.pick.Options()); got != 5 {
		t.Fatalf("%d options, want 5", got)
	}
	h.p.SetSize(10)
	if got := len(h.p.pick.Options()); got != 4 {
		t.Fatalf("%d options, want 4", got)
	}
	h.want()
}

// A program that has no focus of its own, and routes keys itself.
func TestPaginatorOwnFocus(t *testing.T) {
	t.Parallel()

	r := bloom.New(bloom.WithClickDelay(false))
	p := NewPaginator(120).SetSize(10).Sizes(10, 20)
	draw := func() string { return screen(r.Render(80, 6, p)) }
	press := func(ks ...tea.KeyPressMsg) (used bool) {
		for _, k := range ks {
			draw()
			_, used = p.HandleKey(k, r.Frame())
		}
		return used
	}
	draw()
	if press(arrowRight) || !press(letter('n')) || p.Index() != 1 {
		t.Fatalf("on page %d", p.Index())
	}
	p.Focus()
	if !press(arrowRight) || p.Index() != 2 {
		t.Fatalf("on page %d", p.Index())
	}
	press(letter('g'), letter('9'), enter)
	if p.Index() != 8 || p.Jumping() || !p.Focused() {
		t.Fatalf("on page %d", p.Index())
	}
	press(letter('g'), letter('3'))
	if !press(esc) || p.Index() != 8 || p.Jumping() {
		t.Fatalf("on page %d", p.Index())
	}

	// The select doesn't keep the keys after its menu closes.
	before, _, _ := strings.Cut(draw(), "▾")
	x := ansi.StringWidth(before)
	send := func(msgs ...tea.Msg) {
		for _, msg := range msgs {
			r.Update(msg)
			p.Update(msg, r.Frame())
			draw()
		}
	}
	send(click(x, 0)...)
	if !p.pick.IsOpen() {
		t.Fatal("the menu didn't open")
	}
	send(esc)
	if p.pick.IsOpen() || p.pick.Focused() {
		t.Fatal("the select kept the focus")
	}
}

func TestPaginatorDisabled(t *testing.T) {
	t.Parallel()

	h := newPageHarness(t, NewPaginator(12).Sizes(1, 2), PaginatorNumbers)
	h.p.Focus()
	h.p.Disabled(true)
	h.draw()
	h.click("next")
	h.click("…")
	h.click("▾")
	h.send(letter('n'), letter('g'), arrowRight)
	h.want()
	if h.p.Focused() || h.p.Jumping() || h.p.pick.IsOpen() {
		t.Fatal("a disabled paginator did something")
	}
	h.p.Go(3)
	h.want("0>3/1")
}

// Whatever the room, nothing is wider than it, and the current page shows.
func TestPaginatorFits(t *testing.T) {
	t.Parallel()

	for _, look := range PaginatorLooks() {
		for _, jumping := range []bool{false, true} {
			for w := 7; w <= 100; w++ {
				p := NewPaginator(288).SetSize(25).Sizes(10, 25).Range(PageRange).Look(look).Select(8)
				if jumping {
					p.Jump()
				}
				if got := bloom.Measure(w, 0, p); got.W > w || got.H != 1 {
					t.Fatalf("%s: %d×%d in %d cells", look, got.W, got.H, w)
				}
				out := screen(bloom.Render(w, 1, p))
				if !strings.Contains(out, "9") && !strings.Contains(out, "●") {
					t.Fatalf("%s: no current page in %d cells: %q", look, w, out)
				}
			}
		}
	}
	// Too many dots aren't laid out, even to measure them.
	many := NewPaginator(1 << 30).Look(PaginatorDots)
	if got := bloom.Measure(0, 0, many).W; got > 40 {
		t.Fatalf("%d cells wide", got)
	}
	if got := screen(bloom.Render(40, 1, many)); !strings.Contains(got, "1 / 1073741824") {
		t.Fatalf("drew %q", got)
	}
}

func TestPaginatorFocusShows(t *testing.T) {
	t.Parallel()

	for _, look := range PaginatorLooks() {
		st := PaginatorStylesFor(depths()["nocolor"], look, style.Primary)
		focused, blurred := NewPaginator(5).Styles(st), NewPaginator(5).Styles(st)
		focused.Focus()
		if bloom.Render(60, 1, focused) == bloom.Render(60, 1, blurred) {
			t.Errorf("%s: focused and blurred look the same", look)
		}
	}
}

func TestPaginatorNames(t *testing.T) {
	t.Parallel()

	for got, want := range map[string]string{
		PaginatorNumbers.String(): "numbers", PaginatorCompact.String(): "compact", PaginatorLook(9).String(): "look(9)",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestPaginatorLooks(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		for _, look := range PaginatorLooks() {
			for _, w := range []int{76, 34} {
				t.Run(fmt.Sprintf("%s-%s-%d", depth, look, w), func(t *testing.T) {
					t.Parallel()
					on := func(at int) *Paginator {
						return NewPaginator(288).SetSize(25).Styles(PaginatorStylesFor(sc, look, style.Primary)).Select(at)
					}
					focused := on(6)
					focused.Focus()
					focused.hovered = 5
					stepping := on(0)
					stepping.hovered = nextPart
					counting := on(11).Sizes(10, 25, 50).Range(PageRange)
					counting.hovered = countPart
					jumping := on(6)
					jumping.Jump()
					all := bloom.Column(focused, stepping, counting, jumping, on(6).Disabled(true)).Gap(1)
					snapshot.RequireEqual(t, bloom.New().Render(w, bloom.Measure(w, 0, all).H, all))
				})
			}
		}
	}
}
