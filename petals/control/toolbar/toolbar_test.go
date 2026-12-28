// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
)

func TestMove(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(slices.Concat(merge(), []Item{Separator()}, ranges())...), 80, 12)
	var got []string
	for _, k := range []string{"", "right", "right", "right", "l", "h", "end", "home"} {
		if k != "" {
			r.keys(k)
		}
		got = append(got, r.at())
	}
	want := []string{"merge", "merge▾", "more", "day", "week", "day", "month", "merge"}
	if !slices.Equal(got, want) {
		t.Errorf("the focus went to %q, want %q", got, want)
	}
	r.want()
}

// At an end, an arrow is left to the nodes around the toolbar. So is the key
// that opens a menu, on an item without one.
func TestKeysPass(t *testing.T) {
	t.Parallel()

	var got []string
	m := New(ranges()...)
	m.Focus()
	ui := bloom.New()
	around := func(k string) key.Handler {
		return key.Do(key.New("around."+k, k, k), func() tea.Cmd { got = append(got, k); return nil })
	}
	draw := func() {
		ui.Render(60, 5, bloom.Column(m).Keys(around("left"), around("right"), around("down")))
	}
	draw()
	for _, k := range []string{"left", "right", "right", "right", "down"} {
		ui.Key(typed(k))
		draw()
	}
	if want := []string{"left", "right", "down"}; !slices.Equal(got, want) {
		t.Errorf("the nodes around got %q, want %q", got, want)
	}
}

func TestToggles(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(slices.Concat(format(), []Item{Separator()}, ranges())...), 120, 6)
	r.keys("enter", "right", "space")
	r.want("bold", "italic+")
	if got, want := lit(r.m), []string{"italic", "left", "week"}; !slices.Equal(got, want) {
		t.Errorf("on: %q, want %q", got, want)
	}

	// Only the group of the item pressed changes, and pressing the item that
	// is on leaves it on.
	r.keys("end", "enter", "enter")
	r.want("month+", "month+")
	if got, want := lit(r.m), []string{"italic", "left", "month"}; !slices.Equal(got, want) {
		t.Errorf("on: %q, want %q", got, want)
	}
}

func TestSetOn(t *testing.T) {
	t.Parallel()

	m := New(format()...).SetOn("center", true).SetOn("bold", false).SetOn("nope", true)
	if got, want := lit(m), []string{"center"}; !slices.Equal(got, want) {
		t.Errorf("on: %q, want %q", got, want)
	}
	if !m.On("center") || m.On("left") || m.On("nope") {
		t.Error("On differs from the items")
	}
	m.SetOn("center", false)
	if len(lit(m)) != 0 {
		t.Errorf("on: %q, want none", lit(m))
	}
}

func TestSplit(t *testing.T) {
	t.Parallel()

	// Down opens the menu from the main part, which enter presses.
	r := newRig(t, New(merge()...), 60, 12)
	r.keys("enter")
	r.want("merge")
	r.keys("down")
	if got := r.draw(); !strings.Contains(got, "Squash and merge") {
		t.Fatalf("the menu isn't open:\n%s", got)
	}
	r.keys("down", "enter")
	r.want("rebase")
	if r.at() != "merge" {
		t.Errorf("the focus is at %s, want merge", r.at())
	}

	// The ▾ opens the menu, and esc closes it.
	r.keys("right", "enter")
	if !r.m.Menu().IsOpen() {
		t.Error("the ▾ doesn't open the menu")
	}
	r.keys("esc")
	if r.m.Menu().IsOpen() {
		t.Error("esc doesn't close the menu")
	}
	r.want()

	// A check in an item's menu stays as it was left.
	r.keys("right", "enter", "down", "enter")
	r.want("draft+")
	if !r.m.Items()[1].Menu[1].On {
		t.Error("the item's menu doesn't keep its check")
	}
	r.keys("enter", "down", "enter")
	r.want("draft")
}

func TestFold(t *testing.T) {
	t.Parallel()

	// Items fold from the end, one by one, and a split item as a whole.
	m := New(append(merge(), Item{ID: "x", Label: "Delete"})...).Look(Solid)
	r := newRig(t, m, 60, 12)
	for _, tt := range []struct {
		w    int
		want string
	}{
		{29, " Merge │ ▾ │ More ▾ │ Delete"},
		{28, " Merge │ ▾ │ More ▾ │ »"},
		{24, " Merge │ ▾ │ More ▾ │ »"},
		{23, " Merge │ ▾ │ »"},
		{15, " Merge │ ▾ │ »"},
		{14, " »"},
		{3, " »"},
	} {
		if got := r.resize(tt.w).draw(); got != tt.want {
			t.Errorf("in %d cells it's %q, want %q", tt.w, got, tt.want)
		}
	}
}

func TestFolded(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(format()...).Look(Icons), 15, 14)
	if got, want := r.draw(), " B  I  U  │  »"; !strings.HasPrefix(got, want) {
		t.Fatalf("it's %q, want %q", got, want)
	}

	// The menu has the items that are folded, as they are.
	r.keys("end", "enter")
	got := r.draw()
	for _, s := range []string{"● ◧ Align left", "○ ◫ Center", "⌘ Insert"} {
		if !strings.Contains(got, s) {
			t.Errorf("the menu lacks %q:\n%s", s, got)
		}
	}
	if strings.Contains(got, "Bold") {
		t.Errorf("the menu has an item that fits:\n%s", got)
	}

	// Picking one presses it. An item's own menu is a submenu.
	r.keys("down", "enter")
	r.want("center+")
	if got, want := lit(r.m), []string{"bold", "center"}; !slices.Equal(got, want) {
		t.Errorf("on: %q, want %q", got, want)
	}
	r.keys("enter", "down", "down", "right", "enter")
	r.want("image")

	// Its key presses it, or opens the menu it's in if it has a menu itself.
	r.keys("home", "ctrl+k")
	if !r.m.Menu().IsOpen() {
		t.Error("the key of a folded item with a menu does nothing")
	}
	if r.at() != "bold" {
		t.Errorf("the key moved the focus to %s", r.at())
	}

	// The menu follows the width of the toolbar, and closes with the ».
	if got = r.resize(14).draw(); !strings.Contains(got, "Underline") {
		t.Errorf("the menu lacks an item that no longer fits:\n%s", got)
	}
	r.resize(60)
	if r.m.Menu().IsOpen() {
		t.Error("the menu is open without a »")
	}
}

// The focus is on the » while the item that has it is folded, and returns to
// the item with the room for it.
func TestFoldFocus(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(format()...).Look(Icons), 60, 4)
	r.keys("end")
	r.resize(15)
	if r.at() != "»" {
		t.Errorf("the focus is at %s, want »", r.at())
	}
	r.resize(60)
	if r.at() != "link" {
		t.Errorf("the focus is at %s, want link", r.at())
	}
	r.resize(15)
	r.keys("left")
	if r.at() != "underline" {
		t.Errorf("the focus is at %s, want underline", r.at())
	}
}

// The items' keys work wherever the focus is, and don't move it.
func TestItemKeys(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(format()...).Look(Icons), 60, 12)
	r.m.Blur()
	r.draw()
	r.keys("ctrl+t", "right", "enter")
	r.want("italic+")
	r.m.Focus()
	if r.at() != "bold" {
		t.Errorf("the focus is at %s, want bold", r.at())
	}
	r.keys("ctrl+k", "enter")
	r.want("image")
	r.resize(5)
	r.keys("ctrl+t")
	r.want("italic")

	for _, scope := range r.ui.Bindings() {
		for _, b := range scope.Bindings {
			if strings.HasPrefix(b.ID, "text.") && !b.Secondary {
				t.Errorf("short help repeats %s", b.ID)
			}
		}
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()

	items := []Item{
		{ID: "copy", Label: "Copy"},
		{ID: "paste", Label: "Paste", Icon: "P", Binding: key.New("edit.paste", "paste", "ctrl+v"), Status: feedback.ReadOnly, Why: "the page is locked"},
	}
	for _, l := range Looks() {
		r := newRig(t, New(items...).Look(l), 60, 8)
		// The focus still reaches it, for the reason.
		r.keys("right")
		if r.at() != "paste" {
			t.Errorf("%s: the focus is at %s, want paste", l, r.at())
		}
		if got := r.draw(); strings.Count(got, "Paste: the page is locked") != 1 {
			t.Errorf("%s: the reason doesn't show once:\n%s", l, got)
		}
		r.m.part(stop{i: 1}).Press()
		if got := r.draw(); strings.Count(got, "the page is locked") != 1 {
			t.Errorf("%s: once pressed, the reason doesn't show once:\n%s", l, got)
		}
		r.want()

		// Folded, its key opens the menu, which has the reason.
		r.resize(9)
		cmd, _ := r.ui.Key(typed("ctrl+v"))
		if cmd == nil || !r.m.Menu().IsOpen() {
			t.Errorf("%s: the key does nothing", l)
		}
	}
}

func TestTooltip(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(format()...).Look(Icons), 60, 8)
	tips := func() string { return strings.TrimSpace(strings.Join(strings.Split(r.draw(), "\n")[1:], "")) }
	if got := tips(); !strings.Contains(got, "Bold  ctrl+b") && !strings.Contains(got, "Bold  ^b") {
		t.Errorf("the tooltip is %q", got)
	}
	r.keys("end", "left")
	if got := tips(); !strings.Contains(got, "Center") {
		t.Errorf("the tooltip is %q", got)
	}
	r.m.Edit("center", func(it *Item) { it.Tip = "Center the paragraph" })
	if got := tips(); !strings.Contains(got, "Center the paragraph") {
		t.Errorf("the tooltip is %q", got)
	}
	// An item that shows its label has nothing more to say.
	r = newRig(t, New(ranges()...), 60, 8)
	if got := r.draw(); strings.Count(got, "Day") != 1 {
		t.Errorf("a label shows twice:\n%s", got)
	}
}

func TestEdit(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(merge()...), 60, 12)
	r.m.Edit("merge", func(it *Item) { it.ID, it.Label = "squash", "Squash" }).
		Edit("nope", func(*Item) { t.Error("edited an item that isn't there") })
	if got := r.draw(); !strings.Contains(got, "Squash") {
		t.Errorf("the item is as it was:\n%s", got)
	}
	r.keys("enter")
	r.want("squash")

	// The menu that is open follows, and closes once there is none.
	r.keys("down")
	r.m.Edit("squash", func(it *Item) { it.Menu[0].Label = "Merge commit" })
	if got := r.draw(); !strings.Contains(got, "Merge commit") {
		t.Errorf("the open menu is as it was:\n%s", got)
	}
	r.m.Edit("squash", func(it *Item) { it.Menu = nil })
	if r.m.Menu().IsOpen() {
		t.Error("the menu is open without items")
	}
	r.draw()
	if r.at() != "squash" {
		t.Errorf("the focus is at %s, want squash", r.at())
	}
}

// The focus of a ▾ that's gone is at the first item, for the keys too, also
// while there is a ».
func TestEditFocused(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(append(merge(), Item{ID: "x", Label: "Delete"})...).Look(Solid), 24, 6)
	r.keys("right")
	r.m.Edit("merge", func(it *Item) { it.Menu = nil })
	r.draw()
	r.keys("enter")
	r.want("merge")
}

// A separator that comes first doesn't take the focus.
func TestSeparatorFirst(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(append([]Item{Separator()}, format()...)...).Look(Icons), 15, 4)
	if r.at() != "bold" {
		t.Errorf("the focus is at %s, want bold", r.at())
	}
}

// A border without its own corners between items still has the lines between
// them beside the labels.
func TestPlainBorder(t *testing.T) {
	t.Parallel()

	st := DefaultStyles(style.Default().Scope)
	st.Border.MiddleTop, st.Border.MiddleBottom = "", ""
	r := newRig(t, New(ranges()...).Styles(st), 60, 4)
	if got := r.draw(); !strings.Contains(got, "│ Day │ Week │ Month │") {
		t.Errorf("the lines aren't beside the labels:\n%s", got)
	}
}

func TestSetItems(t *testing.T) {
	t.Parallel()

	// The toolbar has its own copy, and so has the program.
	items := merge()
	r := newRig(t, New(items...), 60, 12)
	items[1].Menu[1].On = true
	r.m.Items()[1].Menu[1].On = true
	if r.m.Items()[1].Menu[1].On {
		t.Error("the items are shared with the program")
	}

	// The focus of an item that's gone is at the first one.
	r.keys("end")
	r.m.SetItems(ranges()[:1]...)
	r.draw()
	if r.at() != "day" {
		t.Errorf("the focus is at %s, want day", r.at())
	}

	// The » keeps the focus and its menu, whatever comes before it.
	r.resize(5)
	r.keys("end", "enter")
	r.m.SetItems(ranges()...)
	if got := r.draw(); r.at() != "»" || !strings.Contains(got, "Month") {
		t.Errorf("the focus is at %s:\n%s", r.at(), got)
	}

	// Without items, it draws nothing and uses no keys.
	r.keys("esc")
	r.m.SetItems()
	if got := r.draw(); got != "" {
		t.Errorf("without items it's %q", got)
	}
	r.keys("enter", "right", "end", "down")
	r.m.SetItems(Separator(), Item{ID: "a", Label: "A"}, Separator(), Separator(), Item{ID: "b", Label: "B"}, Separator())
	r.resize(40)
	if got, want := r.draw(), "╭───╮ ╭───╮\n│ A │ │ B │\n╰───╯ ╰───╯"; got != want {
		t.Errorf("it's\n%s\nwant\n%s", got, want)
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	var got []string
	items := ranges()
	items[1].Run = func() tea.Cmd { got = append(got, "own"); return nil }
	r := newRig(t, New(items...).OnPress(func(msg PressMsg) tea.Cmd { got = append(got, msg.Item.ID); return nil }), 60, 4)
	r.keys("enter", "right", "enter")
	if want := []string{"day", "own"}; !slices.Equal(got, want) {
		t.Errorf("ran %q, want %q", got, want)
	}
	r.want()
}

func TestFocusFrom(t *testing.T) {
	t.Parallel()

	var f bloom.Focus
	ui := bloom.New(bloom.WithFocus(&f))
	a, b := New(ranges()...).FocusFrom(&f), New(merge()...).FocusFrom(&f)
	draw := func() { ui.Render(60, 12, bloom.Column(a, b)) }
	draw()

	// Each toolbar is one stop for tab, which returns to where it was.
	tab := func() {
		ui.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		draw()
	}
	tab()
	if !a.Focused() || b.Focused() {
		t.Fatal("tab doesn't focus the first toolbar")
	}
	ui.Key(typed("right"))
	tab()
	if a.Focused() || !b.Focused() {
		t.Fatal("tab doesn't focus the second toolbar")
	}
	tab()
	if a.current() != (stop{i: 1}) {
		t.Errorf("the focus is at %v, want the second item", a.current())
	}
	a.Blur()
	if a.Focused() || !f.Current().IsZero() {
		t.Error("it's focused after Blur")
	}
	b.Focus()
	a.Blur()
	if !b.Focused() {
		t.Error("Blur takes the focus from another petal")
	}
}

func TestHandleKey(t *testing.T) {
	t.Parallel()

	// A program that routes keys itself gets the same from HandleKey.
	r := newRig(t, New(format()...).Look(Icons), 60, 12)
	use := func(k string) bool {
		cmd, used := r.m.HandleKey(typed(k), r.ui.Frame())
		r.run(cmd)
		r.draw()
		return used
	}
	use("right")
	use("enter")
	r.want("italic+")
	use("ctrl+k")
	use("down")
	use("enter")
	r.want("url")
	if use("x") {
		t.Error("it used a key it has no binding for")
	}
	r.m.Blur()
	if use("right") {
		t.Error("it used an arrow without the focus")
	}
	use("ctrl+b")
	if len(r.got) != 1 {
		t.Error("an item's key needs the focus")
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"toolbar.right": {"n"}, "text.bold": {"ctrl+x"}})
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t, New(format()...).Look(Icons).Rebind(km), 60, 12)
	if got := r.draw(); !strings.Contains(got, "x") {
		t.Errorf("the tooltip has the old key:\n%s", got)
	}
	r.keys("ctrl+b", "right", "ctrl+x", "n")
	r.want("bold")
	if r.at() != "italic" {
		t.Errorf("the focus is at %s, want italic", r.at())
	}
	// Items set later follow too.
	r.m.SetItems(format()...)
	r.draw()
	r.keys("ctrl+x")
	r.want("bold")
}

func TestLookNames(t *testing.T) {
	t.Parallel()

	var got []string
	for _, l := range append(Looks(), Look(9)) {
		got = append(got, l.String())
	}
	if want := []string{"outline", "solid", "icons", "look(9)"}; !slices.Equal(got, want) {
		t.Errorf("the looks are %q, want %q", got, want)
	}
}

// Each item is as wide as its button, whatever it shows, so none is cut or
// has space after it.
func TestWidth(t *testing.T) {
	t.Parallel()

	items := append(slices.Concat(merge(), format(), ranges()),
		Item{Label: "Lock", Status: feedback.Denied},
		Item{Label: "Maybe", Status: feedback.Unknown},
		Item{Icon: "🔒", Status: feedback.Pending},
	)
	for _, look := range Looks() {
		for _, boxed := range []bool{false, true} {
			sc := style.Default().Scope
			st := StylesFor(sc, look, style.Primary)
			if boxed {
				st.Off = control.BoxedButtonStylesFor(sc, style.Neutral, style.Ghost)
				st.Tool.Open, st.Tool.Close = "[", "]"
			}
			m := New(items...).Styles(st)
			stops := m.stops()
			for _, s := range append(stops, more) {
				want := bloom.Measure(0, 0, m.draw(face{at: s, st: &st})).W
				if got := m.width(&st, s); got != want {
					t.Errorf("%s, boxed %v: %v is %d cells wide, want %d", look, boxed, s, got, want)
				}
			}
		}
	}
}
