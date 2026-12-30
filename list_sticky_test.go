// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// outlined is a list of items given as lines, each indented by a space for
// every item it is under. A "|" starts another line of the same item.
type outlined struct {
	text  []string
	above []int
}

func outlineOf(items ...string) outlined {
	o := outlined{}
	var open []int // the last item at each depth
	for i, s := range items {
		text := strings.TrimLeft(s, " ")
		depth := len(s) - len(text)
		o.text = append(o.text, strings.ReplaceAll(text, "|", "\n"))
		o.above = append(o.above, -1)
		if depth > 0 {
			o.above[i] = open[depth-1]
		}
		open = append(open[:depth], i)
	}
	return o
}

func (o outlined) list() ListNode {
	return List(len(o.text), func(i int) Child { return Text(o.text[i]) }).
		Sticky(func(i int) int { return o.above[i] }, nil).ID("list")
}

func TestListSticky(t *testing.T) {
	t.Parallel()

	groups := outlineOf("A", " a1", " a2", " a3", "B", " b1", " b2", " b3", " b4")
	tall := outlineOf("A|==", " a1", " a2", " a3", "B|==", " b1", " b2", " b3", " b4", " b5")
	tree := outlineOf("src", " app", "  x", "  y", " lib", "  z", "end", "e1", "e2", "e3", "e4", "e5")
	mixed := outlineOf("A", " a1|a1|a1", " a2", " a3", " a4", " a5")
	huge := outlineOf("A", " a1|2|3|4|5|6|7|8", " a2", " a3", " a4")

	tests := []struct {
		name string
		list ListNode
		h    int
		want string
		view ListView
	}{
		{"in its place", groups.list(), 4, "A a1 a2 a3", ListView{First: 0, Visible: 4, Count: 9}},
		{"kept at the top", groups.list().Offset(1), 4, "A a2 a3 B", ListView{First: 1, Visible: 4, Count: 9, Covered: 1}},
		{"until its last item", groups.list().Offset(3), 4, "A B b1 b2", ListView{First: 3, Visible: 4, Count: 9, Covered: 1}},
		{"then the next is in its place", groups.list().Offset(4), 4, "B b1 b2 b3", ListView{First: 4, Visible: 4, Count: 9}},
		{"at the end", groups.list().Offset(99), 4, "B b2 b3 b4", ListView{First: 5, Visible: 4, Count: 9, Covered: 1}},
		{"no room for it", groups.list().Offset(1), 1, "a1", ListView{First: 1, Visible: 1, Count: 9}},

		{"taller", tall.list().Offset(1), 6, "A == a3 B == b1", ListView{First: 1, Visible: 5, Count: 10, Covered: 2}},
		{"pushed up a row", tall.list().Offset(3), 6, "== B == b1 b2 b3", ListView{First: 3, Visible: 5, Count: 10, Covered: 1}},

		{"one inside another", tree.list().Offset(1), 6, "src app y lib z end", ListView{First: 1, Visible: 6, Count: 12, Covered: 2}},
		{"the inner one changes", tree.list().Offset(3), 6, "src lib z end e1 e2", ListView{First: 3, Visible: 6, Count: 12, Covered: 1}},
		{"only half the rows", tree.list().Offset(1), 3, "src x y", ListView{First: 1, Visible: 3, Count: 12, Covered: 1}},

		{"covers part of an item", mixed.list().Offset(1), 5, "A a1 a1 a2 a3", ListView{First: 1, Visible: 3, Count: 6, Covered: 1}},

		{"with gaps", groups.list().Gap(1).Offset(1), 5, "A  a2  a3", ListView{First: 1, Visible: 3, Count: 9, Covered: 1}},

		{"kept clear of it", groups.list().Offset(3).Keep(2), 4, "A a2 a3 B", ListView{First: 1, Visible: 4, Count: 9, Covered: 1}},
		{"kept at the start of a group", groups.list().Offset(3).Keep(1), 4, "A a1 a2 a3", ListView{First: 0, Visible: 4, Count: 9}},
		{"kept clear of it already", groups.list().Offset(2).Keep(3), 4, "A a3 B b1", ListView{First: 2, Visible: 4, Count: 9, Covered: 1}},
		{"kept heading", groups.list().Offset(6).Keep(4), 4, "B b1 b2 b3", ListView{First: 4, Visible: 4, Count: 9}},
		{"kept clear of two", tree.list().Offset(4).Keep(3), 6, "src app y lib z end", ListView{First: 1, Visible: 6, Count: 12, Covered: 2}},
		// From a1, a2 would be out of sight, so it can't start beneath A.
		{"after an item taller than the list", huge.list().Offset(2), 3, "A a2 a3", ListView{First: 2, Visible: 2, Count: 5}},
		{"kept after an item taller than the list", huge.list().Offset(2).Keep(2), 3, "A a2 a3", ListView{First: 2, Visible: 2, Count: 5}},
		{"kept item taller than the list", huge.list().Offset(3).Keep(1), 3, "A a1 2", ListView{First: 1, Visible: 1, Count: 5}},
	}
	for _, tt := range tests {
		lines := strings.Split(ansi.Strip(Render(4, tt.h, tt.list)), "\n")
		for i := range lines {
			lines[i] = strings.TrimSpace(lines[i])
		}
		if got := strings.Join(lines, " "); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
		if v, _ := Solve(4, tt.h, tt.list).List("list"); v != tt.view {
			t.Errorf("%s: view %+v, want %+v", tt.name, v, tt.view)
		}
	}
}

func TestListStickyInvariants(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(1, 2))
	for round := range 20_000 {
		// Items at random depths and heights, each at most one deeper than the
		// item before it.
		n := 1 + rng.IntN(14)
		above, heights := make([]int, n), make([]int, n)
		var open []int
		for i := range n {
			depth := rng.IntN(len(open) + 1)
			above[i], heights[i] = -1, 1+rng.IntN(1+rng.IntN(4))
			if depth > 0 {
				above[i] = open[depth-1]
			}
			open = append(open[:depth], i)
		}
		h, gap, offset, keep := 1+rng.IntN(12), rng.IntN(2), rng.IntN(n+1), rng.IntN(n+1)-1
		list := List(n, func(i int) Child {
			return Text(strings.TrimSuffix(strings.Repeat("x\n", heights[i]), "\n")).ID(ID(strconv.Itoa(i)))
		}).Sticky(func(i int) int { return above[i] }, func(i int) Child {
			return Text(strings.TrimSuffix(strings.Repeat("x\n", heights[i]), "\n")).ID(ID(fmt.Sprint("head", i)))
		}).Offset(offset).Keep(keep).Gap(gap).ID("list")
		f := Solve(3, h, list)
		v, _ := f.List("list")
		at := fmt.Sprintf("round %d: above %v heights %v h %d gap %d offset %d keep %d view %+v",
			round, above, heights, h, gap, offset, keep, v)

		// The headings go down the list in order. No row of an item that is
		// in full view is beneath them.
		bottom, heads := 0, []int{}
		for i := range n {
			if r, ok := f.Rect(ID(fmt.Sprint("head", i))); ok {
				heads = append(heads, i)
				if r.Min.Y > bottom {
					t.Fatalf("%s: heading %d starts at %d, below %d", at, i, r.Min.Y, bottom)
				}
				bottom = r.Max.Y + gap
				if _, twice := f.Rect(ID(strconv.Itoa(i))); twice {
					t.Fatalf("%s: heading %d is in its usual place too", at, i)
				}
			}
		}
		if len(heads) > 0 && 2*bottom > h+gap {
			t.Fatalf("%s: headings cover %d rows", at, bottom)
		}
		inView := v.First + v.Covered
		if r, ok := f.Rect(ID(strconv.Itoa(inView))); ok && r.Min.Y < bottom {
			t.Fatalf("%s: item %d at %v is beneath the headings, which end at %d", at, inView, r, bottom)
		}
		// Each heading is under the one before it.
		for k := 1; k < len(heads); k++ {
			if above[heads[k]] != heads[k-1] {
				t.Fatalf("%s: headings %v", at, heads)
			}
		}
		// An item that starts beneath them is under them all.
		for i := v.First; i < n; i++ {
			r, ok := f.Rect(ID(strconv.Itoa(i)))
			if !ok || r.Min.Y >= bottom {
				continue
			}
			var up []int
			for p := above[i]; p >= 0; p = above[p] {
				up = append([]int{p}, up...)
			}
			if len(up) < len(heads) || !slices.Equal(up[:len(heads)], heads) {
				t.Fatalf("%s: item %d, under %v, is beneath headings %v", at, i, up, heads)
			}
		}
		// The kept item is whole and clear of the headings, or as much of it as
		// fits is.
		if keep >= 0 {
			r, ok := f.Rect(ID(strconv.Itoa(keep)))
			if !ok || r.Min.Y < bottom || r.Max.Y > h && r.Min.Y > bottom {
				t.Fatalf("%s: kept item at %v (%v), headings end at %d", at, r, ok, bottom)
			}
		}
		// Scrolled to the end, the last item is whole, or is the first below
		// the headings.
		if keep < 0 && offset >= n-1 && inView < n-1 {
			if r, ok := f.Rect(ID(strconv.Itoa(n - 1))); !ok || r.Max.Y > h {
				t.Fatalf("%s: the last item is cut off at the end: %v (%v)", at, r, ok)
			}
		}
		// Scrolling from where the list ended up leaves it there.
		if again, _ := Solve(3, h, list.Offset(v.First)).List("list"); again != v {
			t.Fatalf("%s: then %+v", at, again)
		}
	}
}

func TestListStickyMouse(t *testing.T) {
	t.Parallel()

	o := outlineOf("A|==", " a1", " a2", " a3", "B|==", " b1", " b2", " b3", " b4", " b5")
	var clicked []int
	offset := 1
	tree := func() ListNode {
		list := List(len(o.text), func(i int) Child {
			return Text(o.text[i]).On(on.Click(func() tea.Cmd { clicked = append(clicked, i); return nil }))
		}).Sticky(func(i int) int { return o.above[i] }, nil)
		return list.Offset(offset).ID("list")
	}
	click := func(ys ...int) {
		clicked = nil
		for _, y := range ys {
			r := New() // apart, so that they don't make a double click
			r.Render(4, 6, tree())
			r.ClickAt(0, y)
		}
	}
	// A click on the heading is the heading's, not that of the item beneath.
	click(0, 1, 2)
	if !slices.Equal(clicked, []int{0, 0, 3}) {
		t.Fatalf("clicked %v", clicked)
	}
	// So is one on the row left of it once it's pushed up.
	offset = 3
	click(0, 1)
	if !slices.Equal(clicked, []int{0, 4}) {
		t.Fatalf("clicked %v once pushed up", clicked)
	}

	// The heading at the top isn't part of a selection of the rows.
	offset = 1
	r := New()
	selectDrag(r, 4, 6, func() Child { return tree().Selectable() }, 0, [2]int{0, 2}, [2]int{1, 5})
	wantSelection(t, r, "a3\nB\n==\nb1")
}

func TestListStickyIsLazy(t *testing.T) {
	t.Parallel()

	// A heading a million items up is found and drawn without what's between.
	builds, asked := 0, 0
	list := List(3_000_000, func(i int) Child { builds++; return Text(strconv.Itoa(i)) }).
		Sticky(func(i int) int {
			asked++
			if i%1_000_000 == 0 {
				return -1
			}
			return i - i%1_000_000
		}, nil).Offset(1_999_000).Keep(1_999_002)
	if got := strings.Fields(ansi.Strip(Render(8, 4, list))); !slices.Equal(got, []string{"1000000", "1999001", "1999002", "1999003"}) {
		t.Fatalf("got %v", got)
	}
	if builds > 10 || asked > 20 {
		t.Fatalf("built %d items, and asked what %d are under", builds, asked)
	}
}
