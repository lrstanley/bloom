// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"math"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"getsteep.dev/steep/reel"
)

func hidden() *MultiSelect[string] { return NewMultiSelect(parts()...).HidePicked(true) }

// listing returns the labels of the options in the menu, with the one under the
// cursor in brackets.
func (r *multiRig) listing() string {
	var out []string
	cur, _ := r.m.rows.Cursor()
	for j := range r.m.rows.Len() {
		row := r.m.rows.Row(j)
		s := row.Item.Text
		if s == "" {
			s = "-"
		}
		if row.Item.Key == cur.Item.Key {
			s = "[" + s + "]"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func (r *multiRig) lists(want string) *multiRig {
	r.t.Helper()
	if got := r.listing(); got != want {
		r.t.Fatalf("the menu lists %q, want %q\n%s", got, want, r.draw())
	}
	return r
}

// tagged checks which option's tag is selected, or none for "".
func (r *multiRig) tagged(want string) *multiRig {
	r.t.Helper()
	got := ""
	if r.m.sel >= 0 {
		got = r.m.opts[r.m.sel].Label
	}
	if got != want {
		r.t.Fatalf("the tag of %q is selected, want %q\n%s", got, want, r.draw())
	}
	return r
}

func TestHidePicked(t *testing.T) {
	t.Parallel()

	// A pick leaves the menu, and the cursor stays on the row, so that enter picks
	// one after another.
	r := newMultiRig(t, hidden(), 40, 16).keys("enter")
	r.lists("[api] web worker cron db cache billing").hasNot("[ ]").has("space pick")
	r.keys("down", "enter").want(1, "web").lists("api [worker] cron db cache billing")
	r.keys("space").want(1, "web worker").lists("api [cron] db cache billing")
	// At the end, the cursor goes to the option before.
	r.keys("end", "enter").want(1, "web worker billing").lists("api cron db [cache]")

	// An option taken away goes back to its place, and the cursor stays on its
	// option.
	r.keys("backspace").want(1, "web worker").lists("api cron db [cache] billing")
	r.keys("backspace", "backspace").want(2, "").lists("api web worker cron db [cache] billing")
	r.keys("backspace").want(0, "")

	// The program's changes move options too.
	r.m.SetValue([]string{"cron", "api"})
	r.want(0, "api cron").lists("web worker db [cache] billing")
	r.m.Clear()
	r.lists("api web worker cron db [cache] billing")

	// The menu opens on the first option left.
	r.keys("esc").m.SetValue([]string{"api"})
	r.keys("enter").lists("[web] worker cron db cache billing")

	// Without the mode, they're all back.
	r.m.HidePicked(false)
	r.lists("api [web] worker cron db cache billing").has("[x] api", "[ ] web")
	r.keys("enter").want(1, "api web").has("[x] web")
	r.m.HidePicked(true)
	r.want(0, "api web").hasNot("[x]")
}

func TestHidePickedGroups(t *testing.T) {
	t.Parallel()

	// A group's heading goes with the last of its options, and comes back with the
	// first.
	r := newMultiRig(t, NewMultiSelect(regions()...).HidePicked(true), 40, 20).keys("enter")
	r.lists("Europe [Dublin] Frankfurt Paris - Asia Pacific Mumbai Seoul")
	r.keys("enter", "enter").lists("Europe [Paris] - Asia Pacific Mumbai Seoul")
	r.keys("enter").lists("Asia Pacific [Mumbai] Seoul")
	r.keys("backspace").lists("Europe Paris - Asia Pacific [Mumbai] Seoul")
	// An option that can't be picked stays.
	r.keys("ctrl+a").lists("Asia Pacific [Seoul]")
	r.keys("enter").lists("Asia Pacific [Seoul]")
	r.keys("ctrl+a").want(6, "").lists("Europe Dublin Frankfurt Paris - Asia Pacific Mumbai [Seoul]")
}

func TestHidePickedTags(t *testing.T) {
	t.Parallel()

	opts := parts()
	opts[2].Disabled = true // worker can't be taken away
	m := NewMultiSelect(opts...).HidePicked(true).SetValue([]string{"api", "web", "worker", "cron"})
	r := newMultiRig(t, m, 60, 16)

	// The arrows go through the tags of the closed field, over the locked one.
	r.keys("right").tagged("")
	r.keys("left").tagged("cron").keys("left").tagged("web").keys("left").tagged("api")
	r.keys("left").tagged("api").keys("right").tagged("web")
	// Esc leaves the tag.
	r.keys("esc").tagged("").want(0, "api web worker cron")
	r.keys("left", "right").tagged("")

	// The next tag takes the place of one taken away. After the last, none does.
	r.keys("left", "left", "backspace").tagged("cron").want(1, "api worker cron")
	r.keys("enter").tagged("").want(1, "api worker")
	if r.m.IsOpen() {
		t.Fatal("enter on a tag opened the menu")
	}
	// Without a tag selected, backspace takes away the last that can be.
	r.keys("backspace").want(1, "worker").keys("backspace", "left").tagged("").want(0, "worker")

	// The same goes in the open menu while nothing is typed.
	r.keys("enter", "enter", "enter").want(2, "api web worker")
	r.keys("left").tagged("web").has("backspace remove").keys("space").tagged("").want(1, "api worker")
	r.has("space pick")
	// Any other key acts on the menu again.
	r.lists("web [cron] db cache billing")
	r.keys("left").tagged("api").keys("down").tagged("").lists("web cron [db] cache billing")
	r.keys("left").tagged("api").keys("c").tagged("").lists("[cron] cache")
	// With text in the search, they edit that.
	r.keys("left", "a", "backspace").tagged("").want(0, "api worker").lists("[cron] cache")

	// A program can take away the tag that's selected.
	r.keys("backspace", "delete", "esc", "left").tagged("api").m.SetValue([]string{"db"})
	r.tagged("").keys("left").tagged("db")

	// It isn't drawn as selected without focus.
	if !r.m.selected(4) {
		t.Error("the tag isn't drawn as selected")
	}
	r.m.Blur()
	if r.m.selected(4) {
		t.Error("the tag is drawn as selected in a field without focus")
	}

	// Check boxes leave the arrows to the nodes around the field.
	r = newMultiRig(t, NewMultiSelect(parts()...).SetValue([]string{"api"}), 40, 16)
	r.keys("left").tagged("").keys("enter", "left").tagged("").keys("backspace").want(0, "api")

	// A field that can't be changed has no tags to select.
	r = newMultiRig(t, hidden().SetValue([]string{"api"}).Status(feedback.Denied, "ask"), 40, 16)
	r.keys("left").tagged("").keys("backspace").want(0, "api")
}

func TestHidePickedLeavesTag(t *testing.T) {
	t.Parallel()

	// A pick, another focus and the check boxes all leave the tag that was selected.
	r := newMultiRig(t, hidden().SetValue([]string{"api"}), 40, 16).keys("enter", "left").tagged("api")
	r.run(r.m.rows.Activate())
	r.tagged("").want(1, "api web")
	r.keys("esc", "left").tagged("web").m.Blur()
	r.update(nil)
	r.m.Focus()
	r.tagged("").keys("enter", "left").tagged("web").m.HidePicked(false)
	r.tagged("").has("space toggle")
}

func TestHidePickedSearch(t *testing.T) {
	t.Parallel()

	// While others match, a pick leaves them.
	r := newMultiRig(t, hidden(), 40, 16).keys("enter", "w")
	r.lists("[web] worker").keys("enter").want(1, "web").lists("[worker]")
	// After the last match, all of the options are back, at the one after it.
	r.keys("enter").want(1, "web worker").lists("api [cron] db cache billing").has("filter…")
	// At the end of the options, that's the one before.
	r.keys("bil", "enter").want(1, "web worker billing").lists("api cron db [cache]")

	// The menu says why nothing is there.
	r.keys("we").lists("").has("Already picked")
	r.keys("x").has("No matches").hasNot("Already picked")
	r.keys("backspace", "backspace", "backspace").lists("[api] cron db cache")
	r.keys("ctrl+a").want(1, "api web worker cron db cache billing").has("All picked")

	// All and none act on the options that match.
	r = newMultiRig(t, hidden().SetValue([]string{"api"}), 40, 16).keys("enter", "w", "ctrl+a")
	r.want(1, "api web worker").lists("").has("Already picked", "ctrl+a none")
	r.keys("ctrl+a").want(1, "api").lists("[web] worker").has("ctrl+a all")

	// The program's matcher decides what matches among those picked too.
	r = newMultiRig(t, hidden().Matcher(collection.Contains).SetValue([]string{"api", "web"}), 40, 16)
	r.keys("enter", "ai").has("No matches")
}

func TestHidePickedMax(t *testing.T) {
	t.Parallel()

	r := newMultiRig(t, hidden().Max(2), 40, 16).keys("enter", "enter", "enter").want(2, "api web")
	r.has("2/2", "⊘ max 2").lists("[worker] cron db cache billing")
	r.keys("enter").want(0, "api web")
	r.keys("backspace").want(1, "api").hasNot("⊘")
	r.keys("esc", "backspace", "enter", "ctrl+a").want(2, "api web")

	// In order, picks go last and the menu doesn't number them.
	r = newMultiRig(t, hidden().Ordered(true), 40, 16).keys("w", "enter", "esc", "a", "enter")
	r.want(2, "web api").has("1 web", "2 api")
	r.keys("esc", "left", "left", "delete").tagged("api").want(1, "api").has("1 api")
}

func TestHidePickedWraps(t *testing.T) {
	t.Parallel()

	all := []string{"api", "web", "worker", "cron", "db", "cache", "billing"}
	for _, look := range []Look{Inset, Boxed, Underline, Inline} {
		m := hidden().Look(look).SetValue(all).Display(List)
		for w := 6; w < 90; w++ {
			// The height that the field asks for fits all of the tags.
			size := m.Measure(bloom.Size{W: w, H: math.MaxInt})
			out := screen(bloom.Render(size.W, size.H, m))
			for _, s := range all {
				if w >= 20 && strings.Count(out, s) != 1 {
					t.Fatalf("look %d in %d cells doesn't show %q:\n%s", look, w, s, out)
				}
			}
			lines := strings.Split(out, "\n")
			last := lines[len(lines)-1]
			if look == Boxed {
				last = strings.Trim(lines[len(lines)-2], "│ ")
			}
			if strings.TrimSpace(last) == "" {
				t.Fatalf("look %d in %d cells has an empty line at the end:\n%s", look, w, out)
			}
		}
	}

	// The width doesn't cut tags on one line, and isn't more than they need.
	m := hidden().SetValue(all)
	free := m.Measure(bloom.Size{W: math.MaxInt, H: math.MaxInt})
	if want := hidden().Measure(bloom.Size{W: 200, H: 50}).H; free.H != want {
		t.Errorf("the field is %v at its natural size, want %d lines", free, want)
	}
	if less := m.Measure(bloom.Size{W: free.W - 1, H: math.MaxInt}); less.H != free.H+1 {
		t.Errorf("one cell less than %v gives %v, want another line", free, less)
	}

	// The menu keeps its height as options leave it, even once they all have. It
	// grows for those that come back.
	menu := func(r *multiRig) int {
		_, body, _ := strings.Cut(r.draw(), "⌕")
		return strings.Count(body[:strings.LastIndex(body, "╯")], "\n")
	}
	r := newMultiRig(t, hidden().Look(Boxed), 60, 20).keys("enter")
	was := menu(r)
	if got := menu(r.keys("enter", "enter")); got != was {
		t.Errorf("the menu is %d lines after two picks, want %d\n%s", got, was, r.draw())
	}
	if got := menu(r.keys("ctrl+a")); got != was {
		t.Errorf("the menu is %d lines with all picked, want %d\n%s", got, was, r.draw())
	}
	if got := menu(r.keys("esc", "enter")); got >= was {
		t.Errorf("the menu opens with %d lines for no options, want fewer than %d\n%s", got, was, r.draw())
	}
	r.has("All picked")
	if got := menu(r.keys("backspace", "backspace", "backspace")); got != 2+3 {
		t.Errorf("the menu is %d lines with three options back, want 5\n%s", got, r.draw())
	}
}

func TestHidePickedMouse(t *testing.T) {
	t.Parallel()

	// A click on an option moves it to the field, and one on its mark back.
	h := driveMulti(t, hidden())
	h.Locate(reel.Contains("Choose…")).LeftClick()
	h.Wait("billing")
	h.Locate(reel.Contains("worker")).LeftClick()
	h.Wait("value worker | sent i |").Wait("[worker ×]").Wait("1 picked")
	h.Locate(reel.Contains("cron")).LeftClick()
	h.Wait("value worker,cron | sent ii |").Wait("[cron ×]")
	h.Locate(reel.Contains("worker ×")).Offset(7, 0).LeftClick()
	h.Wait("value cron | sent iii |").WaitNot("worker ×").Wait("worker")

	// So do the buttons.
	h.Locate(reel.Contains("ctrl+a all")).Offset(8, 0).LeftClick()
	h.Wait("value api,web,worker,cron,db,cache,billing | sent iiii |").Wait("All picked")
	h.Locate(reel.Contains("ctrl+a none")).Offset(8, 0).LeftClick()
	h.Wait("value  | sent iiiii |").Wait("Choose…")

	// The arrows select a tag, and the caret of the search hides meanwhile.
	h.Key("enter").Wait("value api | sent iiiiii |")
	h.Key("left").Wait("backspace remove")
	h.Key("backspace").Wait("value  | sent iiiiiii |").Wait("space pick")
	h.Key("esc").WaitNot("filter…").Wait("focus multi")
}
