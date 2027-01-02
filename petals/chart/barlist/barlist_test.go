// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist

import (
	"math"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func TestOrder(t *testing.T) {
	t.Parallel()
	items := []Item{
		{Text: "nan", Value: math.NaN()},
		{Text: "one", Value: 1},
		{Text: "inf", Value: math.Inf(1)},
		{Text: "minus", Value: -4},
		{Text: "five", Value: 5},
		{Text: "uno", Value: 1},
	}
	for order, want := range map[Order]string{
		Descending: "inf five one uno minus nan",
		Ascending:  "minus one uno five inf nan",
		Unsorted:   "nan one inf minus five uno",
	} {
		p := dark(40, 8, items...)
		p.m.Order(order)
		if got := p.texts(); got != want {
			t.Errorf("%s is %s, want %s", order, got, want)
		}
	}
}

func TestLengths(t *testing.T) {
	t.Parallel()
	items := []Item{
		{Text: "inf", Value: math.Inf(1)},
		{Text: "eight", Value: 8},
		{Text: "two", Value: 2},
		{Text: "zero"},
		{Text: "minus", Value: -8},
		{Text: "nan", Value: math.NaN()},
	}
	for most, want := range map[float64][]float64{
		0:  {1, 1, 0.25, 0, -1, 0},
		16: {1, 0.5, 0.125, 0, -0.5, 0},
		4:  {1, 1, 0.5, 0, -1, 0},
	} {
		m := New(items...).Max(most)
		for i, e := range m.entries {
			if e.to != want[i] {
				t.Errorf("with a max of %v, %s is %v long, want %v", most, e.Text, e.to, want[i])
			}
		}
	}
	up := sides{above: 1}
	for _, tt := range []struct {
		sides    sides
		long     float64
		w        int
		from, to int // in eighths
	}{
		{up, 0, 10, 0, 0},
		{up, 1e-9, 10, 0, 1},
		{up, 0.5, 10, 0, 40},
		{up, 0.55, 10, 0, 44},
		{up, 0.98, 10, 0, 78},
		{up, 1, 10, 0, 80},
		{sides{1, 1}, 1, 10, 40, 80},
		{sides{1, 1}, -0.5, 10, 20, 40},
		{sides{1, 1}, 0, 10, 40, 40},
		{sides{0.25, 1}, 1, 10, 16, 80},
		{sides{0.25, 1}, -0.25, 10, 0, 16},
		{sides{1e-3, 1}, 1, 10, 8, 80}, // however small, the other side has a cell
		{sides{1e-3, 1}, -1e-3, 10, 7, 8},
		{sides{below: 1}, -1, 10, 0, 80},
		{sides{}, 0, 10, 0, 0},
		{up, 1, 0, 0, 0},
	} {
		if from, to := tt.sides.span(tt.long, tt.w, eighths); from != tt.from || to != tt.to {
			t.Errorf("%v of %d cells with %v is from %d to %d, want %d and %d", tt.long, tt.w, tt.sides, from, to, tt.from, tt.to)
		}
	}
}

func TestNumber(t *testing.T) {
	t.Parallel()
	for v, want := range map[float64]string{
		0: "0", 18420: "18,420", -1234.5: "-1,234.5", 0.256: "0.26", 1e6: "1,000,000", -0.001: "0", math.Inf(1): "∞", math.Inf(-1): "-∞",
	} {
		if got := Number(v); got != want {
			t.Errorf("Number(%v) = %q, want %q", v, got, want)
		}
	}
}

// Whatever the room, no row is wider than it, and a value is there as a whole or not at all.
func TestWidths(t *testing.T) {
	t.Parallel()
	items := append(routes(), Item{Text: "日本語のとても長いラベル", Value: 9000}, Item{Text: "", Key: "none", Value: 4})
	for name, tm := range terminals() {
		for _, look := range Looks() {
			for w := 1; w <= 90; w++ {
				p := newPage(tm, w, 24, items...)
				p.m.Look(look)
				for y, l := range strings.Split(p.draw(), "\n") {
					if got := ansi.StringWidth(l); got > w {
						t.Fatalf("%s, %s, %d wide: line %d is %d wide", name, look, w, y, got)
					}
				}
				d := p.m.drawn.dims
				if got := strings.Contains(plain(p.draw()), "18,420"); got != (d.value > 0) {
					t.Errorf("%s, %s, %d wide: the value shows: %v, want %v\n%s", name, look, w, got, !got, plain(p.draw()))
				}
				if w > 60 && (d.rank == 0 || d.bar == 0 || d.value == 0) {
					t.Errorf("%s, %s, %d wide: something is left out: %+v", name, look, w, d)
				}
			}
		}
	}
}

func TestMove(t *testing.T) {
	t.Parallel()
	p := dark(60, 5, numbered(20)...)
	p.draw()
	for _, tt := range []struct{ keys, want string }{
		{"", "item 1"},
		{"up", "item 1"},
		{"down j", "item 3"},
		{"k", "item 2"},
		{"pgdown", "item 6"},
		{"end", "item 20"},
		{"home", "item 1"},
	} {
		p.key(strings.Fields(tt.keys)...)
		if got := p.cursor(); got != tt.want {
			t.Errorf("after %q it's on %q, want %q", tt.keys, got, tt.want)
		}
	}
	p.key("down", "enter")
	last := p.moved[len(p.moved)-1]
	if last.Rank != 2 || last.Value != 19 || last.ID != p.m.ID() {
		t.Errorf("it moved to %+v", last)
	}
	if len(p.activated) != 1 || p.activated[0].Text != "item 2" || p.activated[0].Rank != 2 {
		t.Errorf("it opened %+v", p.activated)
	}
	if p.m.SetCursor("nothing") || !p.m.SetCursor("item 9") || p.cursor() != "item 9" {
		t.Errorf("the cursor is on %q", p.cursor())
	}
}

// The ranks hold while the pointer is over the list, and a click opens what it's on.
func TestHold(t *testing.T) {
	t.Parallel()
	p := dark(60, 10, Item{Text: "a", Value: 30}, Item{Text: "b", Value: 20}, Item{Text: "c", Value: 10})
	p.beside = true
	p.draw()
	p.mouse(20, 1, moveTo)
	p.m.Set(Item{Text: "new", Value: 99}, Item{Text: "c", Value: 80}, Item{Text: "a", Value: 1}, Item{Text: "newer", Value: 100}, Item{Text: "b", Value: 40})
	if got, want := p.texts(), "a b c newer new"; got != want {
		t.Errorf("while the pointer is over it, it's %s, want %s", got, want)
	}
	if !strings.Contains(plain(p.draw()), "80") {
		t.Errorf("the values didn't change:\n%s", plain(p.draw()))
	}
	p.mouse(20, 1, down, up)
	if len(p.activated) != 1 || p.activated[0].Text != "b" || p.activated[0].Rank != 2 {
		t.Errorf("the click opened %+v", p.activated)
	}
	p.m.Set(Item{Text: "c", Value: 80}, Item{Text: "b", Value: 90}, Item{Text: "a", Value: 100})
	if got, want := p.texts(), "a b c"; got != want {
		t.Errorf("it's %s, want %s", got, want)
	}
	p.m.Set(Item{Text: "c", Value: 80}, Item{Text: "b", Value: 40}, Item{Text: "a", Value: 1})
	p.mouse(20, 0, moveTo)
	if got, want := p.texts(), "a b c"; got != want {
		t.Errorf("on another row, it's %s, want %s", got, want)
	}
	p.mouse(20, 9, moveTo)
	if got, want := p.texts(), "c b a"; got != want {
		t.Errorf("once the pointer left, it's %s, want %s", got, want)
	}
	if got := p.cursor(); got != "b" {
		t.Errorf("the cursor went to %q", got)
	}
	p.m.Set(Item{Text: "a", Value: 3}, Item{Text: "b", Value: 2})
	if got, want := p.texts(), "a b"; got != want {
		t.Errorf("it's %s, want %s", got, want)
	}

	// The pointer is also gone once the window isn't focused.
	p.mouse(20, 1, moveTo)
	p.m.Set(Item{Text: "a", Value: 1}, Item{Text: "b", Value: 2})
	p.ui.Update(tea.BlurMsg{})
	if got, want := p.texts(), "b a"; got != want {
		t.Errorf("in a window without focus, it's %s, want %s", got, want)
	}
}

func TestTop(t *testing.T) {
	t.Parallel()
	p := dark(60, 12, numbered(8)...)
	p.m.Top(3)
	if got := plain(p.draw()); !strings.Contains(got, "Show all 8 ▾") || strings.Contains(got, "item 4") {
		t.Errorf("it shows\n%s", got)
	}
	p.key("end")
	if got := p.cursor(); got != "none" {
		t.Errorf("it's on %q, want the row that shows all", got)
	}
	p.key("enter")
	if got := p.cursor(); got != "item 4" || !p.m.Expanded() {
		t.Errorf("once it shows all, it's on %q, want the first new one", got)
	}
	p.m.Blur()
	p.m.Set(numbered(8)...)
	if got := p.cursor(); got != "item 4" {
		t.Errorf("without focus, new values moved it to %q", got)
	}
	p.m.Focus()
	x, y := p.find(t, "Show fewer")
	p.mouse(x, y, down, up)
	if got := plain(p.draw()); p.m.Expanded() || strings.Contains(got, "item 4") {
		t.Errorf("it shows\n%s", got)
	}
	p.key("home", "a", "a")
	if got := p.cursor(); got != "item 1" {
		t.Errorf("it's on %q, want it to stay", got)
	}
	if len(p.expanded) != 4 || !p.expanded[0] || p.expanded[1] || !p.expanded[2] || p.expanded[3] {
		t.Errorf("it told %v", p.expanded)
	}
	if len(p.activated) != 0 {
		t.Errorf("it opened %v", p.activated)
	}
	p.m.Top(8)
	if got := plain(p.draw()); !p.m.Expanded() || strings.Contains(got, "Show") {
		t.Errorf("with nothing to show, it shows\n%s", got)
	}
	p.key("a")
	if len(p.expanded) != 4 {
		t.Error("with nothing to show, the key does something")
	}
}

// The pointer stays on a list that moves under it, and leaves one that another takes the place
// of.
func TestHoldElsewhere(t *testing.T) {
	t.Parallel()
	one, two := Item{Text: "a", Value: 2}, Item{Text: "b", Value: 1}
	a, b := New(one, two), New(one, two)
	ui := bloom.New()
	ui.Update(tea.WindowSizeMsg{Width: 40, Height: 6})
	draw := func(tree ...bloom.Child) {
		ui.View(bloom.Column(tree...))
		ui.Update(struct{}{}) // which finds what's under the pointer now
	}
	draw(bloom.Fill(a))
	ui.View(bloom.Column(bloom.Fill(a))).OnMouse(tea.MouseMotionMsg{X: 9, Y: 3})
	two.Value = 3
	a.Set(one, two)
	draw(bloom.Text("something new"), bloom.Fill(a))
	if got := a.entries[0].Text; got != "a" {
		t.Errorf("once it moved, %s is the first, want the ranks to hold", got)
	}
	draw(bloom.Text("something new"), bloom.Fill(b))
	if got := a.entries[0].Text; got != "b" || !b.over {
		t.Errorf("once another took its place, %s is the first, and the pointer is on the other: %v", got, b.over)
	}
}

// Nobody has seen the cursor of a list that was only looked at, so new values don't scroll to
// where its item went.
func TestUntouched(t *testing.T) {
	t.Parallel()
	p := dark(40, 5, numbered(30)...)
	p.m.Blur()
	first := func() string { return strings.Fields(plain(p.draw()))[2] }
	next := numbered(30)
	next[0].Value = 0
	p.draw()
	p.m.Set(next...)
	if got := first(); got != "2" {
		t.Errorf("the first one in sight is item %s, want 2", got)
	}
	// Someone who scrolled down stays there.
	p.mouse(9, 2, wheelDown, moveTo)
	was := first()
	p.mouse(9, 2, wheelDown)
	if first() == was {
		t.Fatal("it doesn't scroll")
	}
	was = first()
	p.m.over = false
	next[20].Value = 1000
	p.m.Set(next...)
	if got := first(); got == "21" || got == was {
		t.Errorf("the first one in sight is item %s, it was %s", got, was)
	}
}

func TestFocus(t *testing.T) {
	t.Parallel()
	m := New(numbered(5)...)
	p := &page{ui: bloom.New(), m: m, w: 40, h: 8}
	p.ui.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	lead := func() bool { return strings.Contains("\n"+ansi.Strip(p.draw()), "\n▎") }
	if m.Focused() || lead() {
		t.Errorf("it starts with a cursor:\n%s", plain(p.draw()))
	}
	p.key("down", "a")
	if got := p.cursor(); got != "item 1" {
		t.Errorf("without focus, a key moved it to %q", got)
	}
	p.mouse(9, 2, down, up)
	if got := p.cursor(); got != "item 3" || !m.Focused() {
		t.Errorf("after a click it's on %q, and focused: %v", got, m.Focused())
	}
	p.key("down")
	if got := p.cursor(); got != "item 4" {
		t.Errorf("a key moved it to %q", got)
	}
	m.Blur()
	if !lead() {
		t.Errorf("what was opened doesn't show:\n%s", plain(p.draw()))
	}
}

func TestGlide(t *testing.T) {
	t.Parallel()
	at := time.Unix(1e9, 0)
	p := dark(60, 6, Item{Text: "a", Value: 100}, Item{Text: "b", Value: 50})
	p.m.now = func() time.Time { return at }
	p.draw()
	if cmd := p.m.To(Item{Text: "a", Value: 100}, Item{Text: "b", Value: 100}, Item{Text: "c", Value: 100}); cmd == nil {
		t.Fatal("there are no frames")
	}
	length := func(text string) float64 {
		p.draw()
		for i := range p.m.entries {
			if e := &p.m.entries[i]; e.Text == text {
				return e.length(p.m.drawn.t)
			}
		}
		return -1
	}
	if a, b, c := length("a"), length("b"), length("c"); a != 1 || b != 0.5 || c != 0 {
		t.Errorf("they start at %v, %v and %v", a, b, c)
	}
	tr := p.m.styles.Get().Glide
	at = at.Add(tr.Duration / 3)
	was := length("b")
	if c := length("c"); was <= 0.5 || was >= 1 || c <= 0 || c >= 1 {
		t.Errorf("on the way, they're at %v and %v", was, c)
	}
	// Another one goes on from there.
	p.m.To(Item{Text: "b", Value: 10}, Item{Text: "c", Value: 100})
	if got := length("b"); got != was {
		t.Errorf("it jumped from %v to %v", was, got)
	}
	at = at.Add(tr.Duration)
	if b, c := length("b"), length("c"); b != 0.1 || c != 1 {
		t.Errorf("they end at %v and %v", b, c)
	}
	if cmd := p.m.To(Item{Text: "b", Value: 10}, Item{Text: "c", Value: 100}); cmd != nil {
		t.Error("there are frames for no change")
	}

	// Zero moves along too.
	p.m.To(Item{Text: "b", Value: -100}, Item{Text: "c", Value: 100})
	p.draw()
	if got := p.m.drawn.sides; got != (sides{above: 1}) {
		t.Errorf("zero jumped to %v", got)
	}
	at = at.Add(tr.Duration)
	p.draw()
	if got := p.m.drawn.sides; got != (sides{1, 1}) {
		t.Errorf("zero ends at %v", got)
	}

	th := style.New(style.Derive(style.Colors{}, style.DepthTrue), style.WithMotion(anim.Off))
	p.ui = bloom.New(bloom.WithTheme(th))
	p.draw()
	if cmd := p.m.To(Item{Text: "b", Value: 100}); cmd != nil || length("b") != 1 {
		t.Error("it moves with motion off")
	}
}

func TestTooltip(t *testing.T) {
	t.Parallel()
	ui := bloom.New(bloom.WithTooltips(bloom.Tooltips{Delay: -1, Truncated: bloom.TipSink, Explicit: bloom.TipSink}))
	const long = "/api/v2/users/{id}/sessions/latest"
	for w, want := range map[int]string{80: "", 40: long, 8: long + "  1,234"} {
		tree := bloom.Column(bloom.Fixed(1, bloom.TooltipSink()), bloom.Fixed(3, bloom.Row(bloom.Fixed(w, New(Item{Text: long, Value: 1234})))))
		ui.Update(tea.WindowSizeMsg{Width: 80, Height: 4})
		v := ui.View(tree)
		v.OnMouse(tea.MouseMotionMsg{X: 4, Y: 1})
		ui.View(tree)
		if got, _ := ui.Tooltip(); got != want {
			t.Errorf("%d wide, the tooltip says %q, want %q", w, got, want)
		}
		v.OnMouse(tea.MouseMotionMsg{X: 4, Y: 0})
	}
}

func TestKeys(t *testing.T) {
	t.Parallel()
	keys, err := key.NewMap(map[string][]string{"barlist.all": {"x"}, "collection.down": {"n"}})
	if err != nil {
		t.Fatal(err)
	}
	p := dark(60, 12, numbered(8)...)
	p.m.Top(3).Wrap(true).Rebind(keys)
	p.draw()
	p.key("a", "j")
	if p.m.Expanded() || p.cursor() != "item 1" {
		t.Error("the default keys still work")
	}
	p.key("x", "n", "up", "up")
	if got := p.cursor(); !p.m.Expanded() || got != "none" {
		t.Errorf("it's on %q, want the last row", got)
	}
	for k, want := range map[string]bool{"x": true, "n": true, "z": false} {
		if _, ok := p.m.HandleKey(tea.KeyPressMsg{Text: k, Code: rune(k[0])}, nil); ok != want {
			t.Errorf("HandleKey(%s) = %v, want %v", k, ok, want)
		}
	}
}

// In a room without a limit, it's as wide as it needs to be.
func TestNatural(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		m := New(routes()...).Look(look)
		w := 0
		for l := range strings.SplitSeq(plain(bloom.New().Render(200, 30, bloom.Row(bloom.Auto(m), bloom.Space()))), "\n") {
			w = max(w, ansi.StringWidth(l))
		}
		if w < 30 || w > 200 {
			t.Errorf("%s is %d wide", look, w)
		}
	}
}

func TestUnsafe(t *testing.T) {
	t.Parallel()
	p := dark(60, 3, Item{Text: "a\x1b[31mb\nc", Value: 1})
	if got := plain(p.draw()); !strings.Contains(got, "a␛[31mb␊c") {
		t.Errorf("it shows\n%s", got)
	}
}
